package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ilpaka/hitalent/internal/repository"
)

// DepartmentTree - иерархический ответ на GET.
// Children через указатели, чтобы при сборке снизу вверх правки видел родитель.
type DepartmentTree struct {
	Department repository.Department
	Employees  []repository.Employee
	Children   []*DepartmentTree
}

type DeleteMode string

const (
	DeleteCascade  DeleteMode = "cascade"
	DeleteReassign DeleteMode = "reassign"
)

type DeleteOpts struct {
	Mode     DeleteMode
	TargetID *int64
}

const (
	DefaultGetDepth = 1
	MaxGetDepth     = 5
)

const (
	EmployeeSortByCreated  = "created_at"
	EmployeeSortByFullName = "full_name"
)

type DepartmentService struct {
	deptRepo repository.DepartmentRepository
	empRepo  repository.EmployeeRepository
	txMgr    Transactor
	logger   *slog.Logger
}

func NewDepartmentService(
	deptRepo repository.DepartmentRepository,
	empRepo repository.EmployeeRepository,
	txMgr Transactor,
	logger *slog.Logger,
) *DepartmentService {
	return &DepartmentService{
		deptRepo: deptRepo,
		empRepo:  empRepo,
		txMgr:    txMgr,
		logger:   logger,
	}
}

func (s *DepartmentService) Create(ctx context.Context, name string, parentID *int64) (*repository.Department, error) {
	name, err := validateName("name", name)
	if err != nil {
		return nil, err
	}

	if parentID != nil {
		if _, err := s.deptRepo.Get(ctx, *parentID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, fmt.Errorf("%w: parent department %d does not exist", repository.ErrInvalidInput, *parentID)
			}
			return nil, fmt.Errorf("service.Create: check parent: %w", err)
		}
	}

	d := &repository.Department{Name: name, ParentID: parentID}
	if err := s.deptRepo.Create(ctx, d); err != nil {
		return nil, fmt.Errorf("service.Create: %w", err)
	}
	return d, nil
}

func (s *DepartmentService) Get(
	ctx context.Context,
	id int64,
	depth int,
	includeEmployees bool,
	employeeSort string,
) (*DepartmentTree, error) {
	depth = clampDepth(depth)

	// в repo depth — это число уровней в выборке (включая корень).
	// в API depth — глубина вложенных детей под корнем, поэтому +1.
	nodes, err := s.deptRepo.GetSubtree(ctx, id, depth+1)
	if err != nil {
		return nil, fmt.Errorf("service.Get: %w", err)
	}
	if len(nodes) == 0 {
		return nil, repository.ErrNotFound
	}

	// employees грузим одним batch-запросом для всех узлов поддерева
	var employeesByDept map[int64][]repository.Employee
	if includeEmployees {
		ids := make([]int64, 0, len(nodes))
		for _, n := range nodes {
			ids = append(ids, n.ID)
		}
		emps, err := s.empRepo.ListByDepartmentIDs(ctx, ids, employeeSort)
		if err != nil {
			return nil, fmt.Errorf("service.Get: list employees: %w", err)
		}
		employeesByDept = make(map[int64][]repository.Employee, len(ids))
		for _, e := range emps {
			employeesByDept[e.DepartmentID] = append(employeesByDept[e.DepartmentID], e)
		}
	}

	return buildTree(nodes, employeesByDept, includeEmployees), nil
}

// GetByID — плоский Department без поддерева и сотрудников (для PATCH-ответа)
func (s *DepartmentService) GetByID(ctx context.Context, id int64) (*repository.Department, error) {
	d, err := s.deptRepo.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("service.GetByID: %w", err)
	}
	return d, nil
}

func clampDepth(d int) int {
	if d < 1 {
		return DefaultGetDepth
	}
	if d > MaxGetDepth {
		return MaxGetDepth
	}
	return d
}

// nodes отсортированы по depth ASC, поэтому родитель уже в byID к моменту встречи ребёнка
func buildTree(
	nodes []repository.SubtreeNode,
	emps map[int64][]repository.Employee,
	withEmployees bool,
) *DepartmentTree {
	byID := make(map[int64]*DepartmentTree, len(nodes))
	var root *DepartmentTree

	for _, n := range nodes {
		node := &DepartmentTree{
			Department: n.Department,
			Children:   []*DepartmentTree{}, // не nil чтоб в JSON был []
		}
		if withEmployees {
			if e, ok := emps[n.ID]; ok {
				node.Employees = e
			} else {
				node.Employees = []repository.Employee{}
			}
		}
		byID[n.ID] = node

		if n.Depth == 1 {
			root = node
			continue
		}
		if n.ParentID == nil {
			continue
		}
		parent, ok := byID[*n.ParentID]
		if !ok {
			continue
		}
		parent.Children = append(parent.Children, node)
	}

	return root
}

func (s *DepartmentService) Update(
	ctx context.Context,
	id int64,
	name *string,
	parentID *repository.Nullable[int64],
) error {
	if name != nil {
		trimmed, err := validateName("name", *name)
		if err != nil {
			return err
		}
		name = &trimmed
	}

	movingParent := parentID != nil && parentID.Set

	// только rename - без транзакции и cycle check
	if !movingParent {
		if name == nil {
			return nil
		}
		if err := s.deptRepo.Update(ctx, id, name, nil); err != nil {
			return fmt.Errorf("service.Update: %w", err)
		}
		return nil
	}

	return s.txMgr.RunInTx(ctx, func(ctx context.Context) error {
		ids := []int64{id}

		if parentID.Value != nil {
			if *parentID.Value == id {
				return fmt.Errorf("%w: cannot make department parent of itself", repository.ErrCycle)
			}
			ids = append(ids, *parentID.Value)
		}

		// FOR UPDATE на двух узлах. Без второго лока возможен race:
		// T1 двигает A под B, T2 двигает B под A - обе видят свой snapshot
		// как валидный и коммитят цикл.
		if _, err := s.deptRepo.GetForUpdate(ctx, ids); err != nil {
			return fmt.Errorf("service.Update: lock: %w", err)
		}

		// new parent = NULL → станет root, цикла быть не может
		if parentID.Value != nil {
			isDesc, err := s.deptRepo.IsDescendant(ctx, id, *parentID.Value)
			if err != nil {
				return fmt.Errorf("service.Update: cycle check: %w", err)
			}
			if isDesc {
				return fmt.Errorf("%w: new parent %d is in subtree of %d", repository.ErrCycle, *parentID.Value, id)
			}
		}

		if err := s.deptRepo.Update(ctx, id, name, parentID); err != nil {
			return fmt.Errorf("service.Update: %w", err)
		}
		return nil
	})
}

// reassign разрешён только для leaf-департаментов:
// при наличии детей с CASCADE мы потеряли бы их сотрудников.
func (s *DepartmentService) Delete(ctx context.Context, id int64, opts DeleteOpts) error {
	switch opts.Mode {
	case DeleteCascade:
		return s.deleteCascade(ctx, id)
	case DeleteReassign:
		if opts.TargetID == nil {
			return fmt.Errorf("%w: reassign mode requires reassign_to_department_id", repository.ErrInvalidInput)
		}
		return s.deleteReassign(ctx, id, *opts.TargetID)
	default:
		return fmt.Errorf("%w: unknown delete mode %q", repository.ErrInvalidInput, opts.Mode)
	}
}

func (s *DepartmentService) deleteCascade(ctx context.Context, id int64) error {
	return s.txMgr.RunInTx(ctx, func(ctx context.Context) error {
		// FOR UPDATE блокирует параллельные INSERT employees с этим dept_id
		if _, err := s.deptRepo.GetForUpdate(ctx, []int64{id}); err != nil {
			return fmt.Errorf("service.Delete cascade: lock: %w", err)
		}
		if err := s.deptRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("service.Delete cascade: %w", err)
		}
		return nil
	})
}

func (s *DepartmentService) deleteReassign(ctx context.Context, id, targetID int64) error {
	if targetID == id {
		return fmt.Errorf("%w: cannot reassign to self", repository.ErrInvalidInput)
	}

	return s.txMgr.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := s.deptRepo.GetForUpdate(ctx, []int64{id, targetID}); err != nil {
			return fmt.Errorf("service.Delete reassign: lock: %w", err)
		}

		// target в поддереве удаляемого: после DELETE id CASCADE снесёт и target
		// вместе со свежепереведёнными сотрудниками
		isDesc, err := s.deptRepo.IsDescendant(ctx, id, targetID)
		if err != nil {
			return fmt.Errorf("service.Delete reassign: subtree check: %w", err)
		}
		if isDesc {
			return fmt.Errorf("%w: reassign target %d is in subtree of %d", repository.ErrInvalidInput, targetID, id)
		}

		hasChildren, err := s.deptRepo.HasChildren(ctx, id)
		if err != nil {
			return fmt.Errorf("service.Delete reassign: has children: %w", err)
		}
		if hasChildren {
			return fmt.Errorf("%w: cannot reassign department %d: it has child departments", repository.ErrConflict, id)
		}

		if _, err := s.empRepo.ReassignEmployees(ctx, id, targetID); err != nil {
			return fmt.Errorf("service.Delete reassign: move employees: %w", err)
		}
		if err := s.deptRepo.Delete(ctx, id); err != nil {
			return fmt.Errorf("service.Delete reassign: delete: %w", err)
		}
		return nil
	})
}

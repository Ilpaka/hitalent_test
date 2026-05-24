package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ilpaka/hitalent/internal/repository"
)


type DepartmentTree struct {
	Department repository.Department
	Employees  []repository.Employee
	Children   []*DepartmentTree
}

// DeleteMode — режим DELETE /departments/{id}.
type DeleteMode string

const (
	DeleteCascade  DeleteMode = "cascade"
	DeleteReassign DeleteMode = "reassign"
)

// DeleteOpts — параметры удаления
type DeleteOpts struct {
	Mode     DeleteMode
	TargetID *int64 // обязателен при Mode == DeleteReassign
}

// Лимиты для GET depth
const (
	DefaultGetDepth = 1
	MaxGetDepth     = 5
)

// Опции сортировки employees в GET
const (
	EmployeeSortByCreated  = "created_at"
	EmployeeSortByFullName = "full_name"
)

type DepartmentService struct {
	deptRepo repository.DepartmentRepository
	empRepo  repository.EmployeeRepository
	txMgr    *repository.TxManager
	logger   *slog.Logger
}

func NewDepartmentService(
	deptRepo repository.DepartmentRepository,
	empRepo repository.EmployeeRepository,
	txMgr *repository.TxManager,
	logger *slog.Logger,
) *DepartmentService {
	return &DepartmentService{
		deptRepo: deptRepo,
		empRepo:  empRepo,
		txMgr:    txMgr,
		logger:   logger,
	}
}

// Create создаёт новое подразделение.
// Бизнес-правила:
// - name тримится, длина 1..200 рун
// - parentID (если задан) должен существовать
// - дубликат имени в пределах одного parent -> ErrConflict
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

// Get возвращает дерево подразделений до заданной глубины.
// - depth клампится в [1..MaxGetDepth]
// - если root не существует → ErrNotFound
// - includeEmployees=true -> одним пакетным запросом грузим всех сотрудников; 
// для всего subtree и распихиваем по узлам
func (s *DepartmentService) Get(
	ctx context.Context,
	id int64,
	depth int,
	includeEmployees bool,
	employeeSort string,
) (*DepartmentTree, error) {
	depth = clampDepth(depth)

	nodes, err := s.deptRepo.GetSubtree(ctx, id, depth)
	if err != nil {
		return nil, fmt.Errorf("service.Get: %w", err)
	}
	if len(nodes) == 0 {
		return nil, repository.ErrNotFound
	}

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

func clampDepth(d int) int {
	if d < 1 {
		return DefaultGetDepth
	}
	if d > MaxGetDepth {
		return MaxGetDepth
	}
	return d
}

// buildTree собирает дерево из плоского списка nodes, упорядоченного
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
			Children:   []*DepartmentTree{},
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

// Update меняет name и/или parent_id.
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

		// FOR UPDATE на обоих узлах (id asc — anti-deadlock).
		// GetForUpdate вернёт ErrNotFound если какого-то id не существует —
		if _, err := s.deptRepo.GetForUpdate(ctx, ids); err != nil {
			return fmt.Errorf("service.Update: lock: %w", err)
		}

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

// Delete удаляет подразделение в одном из двух режимов.
//
// cascade  — удаление вместе с поддеревом и всеми сотрудниками (ON DELETE CASCADE в БД).
// reassign — переводит сотрудников в target и удаляет подразделение.
//            Если у удаляемого есть дочерние — 409 (по нашему решению, ТЗ молчит).
//            Если target в subtree удаляемого — 400 (cascade-удалит target вместе с переведёнными).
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
		// FOR UPDATE на удаляемом — блокирует новые INSERT employees с этим dept_id
		// (FK acquires FOR KEY SHARE, conflicts with FOR UPDATE).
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
		// FOR UPDATE на обоих в порядке возрастания id — anti-deadlock.
		// GetForUpdate сам дедуплицирует ids и сортирует.
		if _, err := s.deptRepo.GetForUpdate(ctx, []int64{id, targetID}); err != nil {
			return fmt.Errorf("service.Delete reassign: lock: %w", err)
		}

		// target не должен находиться в subtree(id) —
		// иначе после reassign + DELETE id, target каскадно умрёт вместе
		// со всеми только что переведёнными сотрудниками.
		isDesc, err := s.deptRepo.IsDescendant(ctx, id, targetID)
		if err != nil {
			return fmt.Errorf("service.Delete reassign: subtree check: %w", err)
		}
		if isDesc {
			return fmt.Errorf("%w: reassign target %d is in subtree of %d", repository.ErrInvalidInput, targetID, id)
		}

		// По нашему решению (см. M3 spec): reassign разрешён только для leaf-департаментов.
		// Если есть дети — 409, пусть юзер сам разрулит cascade или переместит детей.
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

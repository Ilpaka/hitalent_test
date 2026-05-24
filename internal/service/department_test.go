package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ilpaka/hitalent/internal/repository"
)

// silentLogger - slog без вывода для тестов (чтоб не мусорить в test output)
func silentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newSvc(deptRepo *mockDeptRepo, empRepo *mockEmpRepo, tx *fakeTx) *DepartmentService {
	if deptRepo == nil {
		deptRepo = &mockDeptRepo{}
	}
	if empRepo == nil {
		empRepo = &mockEmpRepo{}
	}
	if tx == nil {
		tx = &fakeTx{}
	}
	return NewDepartmentService(deptRepo, empRepo, tx, silentLogger())
}

func ptrInt64(v int64) *int64 { return &v }


func TestDepartmentService_Create_HappyRoot(t *testing.T) {
	t.Parallel()
	var captured *repository.Department
	dr := &mockDeptRepo{
		CreateFn: func(_ context.Context, d *repository.Department) error {
			d.ID = 42
			d.CreatedAt = time.Now()
			captured = d
			return nil
		},
	}
	svc := newSvc(dr, nil, nil)

	got, err := svc.Create(context.Background(), "  Engineering  ", nil)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if got.ID != 42 || got.Name != "Engineering" {
		t.Fatalf("got %+v", got)
	}
	if captured.Name != "Engineering" { // trim сработал перед передачей в repo
		t.Fatalf("repo got non-trimmed name: %q", captured.Name)
	}
}

func TestDepartmentService_Create_WithParent_ParentExists(t *testing.T) {
	t.Parallel()
	parentID := int64(7)
	dr := &mockDeptRepo{
		GetFn: func(_ context.Context, id int64) (*repository.Department, error) {
			if id != parentID {
				t.Fatalf("Get called with %d, want %d", id, parentID)
			}
			return &repository.Department{ID: parentID, Name: "Parent"}, nil
		},
		CreateFn: func(_ context.Context, d *repository.Department) error {
			d.ID = 100
			return nil
		},
	}
	svc := newSvc(dr, nil, nil)

	_, err := svc.Create(context.Background(), "Child", &parentID)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	// должны быть оба вызова - сначала Get(parent), потом Create
	if len(dr.Calls) != 2 || dr.Calls[0] != "Get" || dr.Calls[1] != "Create" {
		t.Fatalf("call order: %v", dr.Calls)
	}
}

func TestDepartmentService_Create_WithParent_ParentMissing(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetFn: func(_ context.Context, id int64) (*repository.Department, error) {
			return nil, repository.ErrNotFound
		},
	}
	svc := newSvc(dr, nil, nil)

	_, err := svc.Create(context.Background(), "Child", ptrInt64(999))
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
	// Create НЕ должен быть вызван
	for _, c := range dr.Calls {
		if c == "Create" {
			t.Fatalf("Create unexpectedly called: %v", dr.Calls)
		}
	}
}

func TestDepartmentService_Create_EmptyName(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{}
	svc := newSvc(dr, nil, nil)

	_, err := svc.Create(context.Background(), "   ", nil)
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
	if len(dr.Calls) != 0 {
		t.Fatalf("repo touched: %v", dr.Calls)
	}
}

func TestDepartmentService_Create_RepoReturnsConflict(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		CreateFn: func(_ context.Context, d *repository.Department) error {
			return repository.ErrConflict
		},
	}
	svc := newSvc(dr, nil, nil)

	_, err := svc.Create(context.Background(), "Duplicate", nil)
	if !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}


func TestDepartmentService_Get_NotFound(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetSubtreeFn: func(_ context.Context, _ int64, _ int) ([]repository.SubtreeNode, error) {
			return nil, nil // пустой subtree
		},
	}
	svc := newSvc(dr, nil, nil)

	_, err := svc.Get(context.Background(), 1, 1, false, "")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDepartmentService_Get_TreeAssemblyWithoutEmployees(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetSubtreeFn: func(_ context.Context, _ int64, _ int) ([]repository.SubtreeNode, error) {
			return []repository.SubtreeNode{
				{Department: repository.Department{ID: 1, Name: "Root"}, Depth: 1},
				{Department: repository.Department{ID: 2, Name: "Child", ParentID: ptrInt64(1)}, Depth: 2},
				{Department: repository.Department{ID: 3, Name: "Grand", ParentID: ptrInt64(2)}, Depth: 3},
			}, nil
		},
	}
	er := &mockEmpRepo{}
	svc := newSvc(dr, er, nil)

	tree, err := svc.Get(context.Background(), 1, 5, false, "")
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if tree.Department.ID != 1 {
		t.Fatalf("root id %d", tree.Department.ID)
	}
	if len(tree.Children) != 1 || tree.Children[0].Department.ID != 2 {
		t.Fatalf("children %+v", tree.Children)
	}
	if len(tree.Children[0].Children) != 1 || tree.Children[0].Children[0].Department.ID != 3 {
		t.Fatalf("grandchildren %+v", tree.Children[0].Children)
	}
	if tree.Employees != nil {
		t.Fatalf("Employees should be nil when includeEmployees=false, got %+v", tree.Employees)
	}
	if len(er.Calls) != 0 {
		t.Fatalf("empRepo touched: %v", er.Calls)
	}
}

func TestDepartmentService_Get_TreeAssemblyWithEmployees(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetSubtreeFn: func(_ context.Context, _ int64, _ int) ([]repository.SubtreeNode, error) {
			return []repository.SubtreeNode{
				{Department: repository.Department{ID: 1, Name: "Root"}, Depth: 1},
				{Department: repository.Department{ID: 2, Name: "Child", ParentID: ptrInt64(1)}, Depth: 2},
			}, nil
		},
	}
	er := &mockEmpRepo{
		ListByDepartmentIDsFn: func(_ context.Context, ids []int64, _ string) ([]repository.Employee, error) {
			return []repository.Employee{
				{ID: 10, DepartmentID: 2, FullName: "Alice"},
			}, nil
		},
	}
	svc := newSvc(dr, er, nil)

	tree, err := svc.Get(context.Background(), 1, 5, true, "")
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if tree.Employees == nil || len(tree.Employees) != 0 {
		t.Fatalf("Root.Employees: want empty slice, got %+v", tree.Employees)
	}
	if len(tree.Children[0].Employees) != 1 || tree.Children[0].Employees[0].FullName != "Alice" {
		t.Fatalf("child employees: %+v", tree.Children[0].Employees)
	}
}

func TestDepartmentService_Get_DepthClamping(t *testing.T) {
	t.Parallel()
	// user-facing depth → ожидание в repo (которое получает clamp+1, т.к. repo считает уровни от корня включительно)
	for _, tc := range []struct {
		in       int
		wantRepo int
	}{
		{in: -10, wantRepo: 2}, {in: 0, wantRepo: 2}, {in: 1, wantRepo: 2},
		{in: 3, wantRepo: 4}, {in: 5, wantRepo: 6}, {in: 99, wantRepo: 6},
	} {
		tc := tc
		t.Run("depth_in_"+itoa(tc.in), func(t *testing.T) {
			t.Parallel()
			var capturedDepth int
			dr := &mockDeptRepo{
				GetSubtreeFn: func(_ context.Context, _ int64, d int) ([]repository.SubtreeNode, error) {
					capturedDepth = d
					return []repository.SubtreeNode{
						{Department: repository.Department{ID: 1}, Depth: 1},
					}, nil
				},
			}
			svc := newSvc(dr, nil, nil)
			_, err := svc.Get(context.Background(), 1, tc.in, false, "")
			if err != nil {
				t.Fatalf("unexpected: %v", err)
			}
			if capturedDepth != tc.wantRepo {
				t.Fatalf("depth %d → repo got %d, want %d", tc.in, capturedDepth, tc.wantRepo)
			}
		})
	}
}


func TestDepartmentService_Update_NoOp(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{}
	svc := newSvc(dr, nil, nil)

	err := svc.Update(context.Background(), 1, nil, nil)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if len(dr.Calls) != 0 {
		t.Fatalf("no-op should not touch repo: %v", dr.Calls)
	}
}

func TestDepartmentService_Update_RenameOnly_NoTransaction(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{}
	tx := &fakeTx{}
	svc := newSvc(dr, nil, tx)

	name := "Renamed"
	err := svc.Update(context.Background(), 1, &name, nil)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if tx.Calls != 0 {
		t.Fatalf("rename-only should not open transaction, got %d calls", tx.Calls)
	}
	if len(dr.Calls) != 1 || dr.Calls[0] != "Update" {
		t.Fatalf("expected only Update, got %v", dr.Calls)
	}
}

func TestDepartmentService_Update_RenameValidation(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{}
	svc := newSvc(dr, nil, nil)

	empty := "   "
	err := svc.Update(context.Background(), 1, &empty, nil)
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestDepartmentService_Update_MoveToSelf_ErrCycle(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{}
	tx := &fakeTx{}
	svc := newSvc(dr, nil, tx)

	id := int64(5)
	parentID := &repository.Nullable[int64]{Set: true, Value: &id}
	err := svc.Update(context.Background(), id, nil, parentID)
	if !errors.Is(err, repository.ErrCycle) {
		t.Fatalf("want ErrCycle, got %v", err)
	}
	if tx.Calls != 1 {
		t.Fatalf("should enter tx then bail on self-ref, got %d tx calls", tx.Calls)
	}
}

func TestDepartmentService_Update_MoveIntoOwnSubtree_ErrCycle(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}, {ID: ids[1]}}, nil
		},
		IsDescendantFn: func(_ context.Context, ancestor, candidate int64) (bool, error) {
			return true, nil // имитируем что new parent в subtree
		},
	}
	svc := newSvc(dr, nil, nil)

	parentID := &repository.Nullable[int64]{Set: true, Value: ptrInt64(99)}
	err := svc.Update(context.Background(), 1, nil, parentID)
	if !errors.Is(err, repository.ErrCycle) {
		t.Fatalf("want ErrCycle, got %v", err)
	}
	// Должны быть FOR UPDATE + IsDescendant, но НЕ Update
	for _, c := range dr.Calls {
		if c == "Update" {
			t.Fatalf("Update unexpectedly called: %v", dr.Calls)
		}
	}
}

func TestDepartmentService_Update_MoveToNull_NoCycleCheck(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			if len(ids) != 1 {
				t.Fatalf("expected single id lock for null-parent move, got %v", ids)
			}
			return []repository.Department{{ID: ids[0]}}, nil
		},
	}
	svc := newSvc(dr, nil, nil)

	parentID := &repository.Nullable[int64]{Set: true, Value: nil}
	err := svc.Update(context.Background(), 1, nil, parentID)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	for _, c := range dr.Calls {
		if c == "IsDescendant" {
			t.Fatalf("IsDescendant should not be called for null-parent move")
		}
	}
}

func TestDepartmentService_Update_MoveValid(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}, {ID: ids[1]}}, nil
		},
		IsDescendantFn: func(_ context.Context, _, _ int64) (bool, error) { return false, nil },
	}
	svc := newSvc(dr, nil, nil)

	parentID := &repository.Nullable[int64]{Set: true, Value: ptrInt64(99)}
	err := svc.Update(context.Background(), 1, nil, parentID)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	// порядок: GetForUpdate → IsDescendant → Update
	want := []string{"GetForUpdate", "IsDescendant", "Update"}
	if !equalSlices(dr.Calls, want) {
		t.Fatalf("call order: %v, want %v", dr.Calls, want)
	}
}


func TestDepartmentService_Delete_UnknownMode(t *testing.T) {
	t.Parallel()
	svc := newSvc(nil, nil, nil)
	err := svc.Delete(context.Background(), 1, DeleteOpts{Mode: "garbage"})
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestDepartmentService_Delete_Reassign_MissingTarget(t *testing.T) {
	t.Parallel()
	svc := newSvc(nil, nil, nil)
	err := svc.Delete(context.Background(), 1, DeleteOpts{Mode: DeleteReassign})
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestDepartmentService_Delete_Reassign_TargetSelf(t *testing.T) {
	t.Parallel()
	id := int64(5)
	svc := newSvc(nil, nil, nil)
	err := svc.Delete(context.Background(), id, DeleteOpts{Mode: DeleteReassign, TargetID: &id})
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestDepartmentService_Delete_Reassign_TargetInSubtree(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}, {ID: ids[1]}}, nil
		},
		IsDescendantFn: func(_ context.Context, _, _ int64) (bool, error) { return true, nil },
	}
	svc := newSvc(dr, nil, nil)

	err := svc.Delete(context.Background(), 1, DeleteOpts{Mode: DeleteReassign, TargetID: ptrInt64(2)})
	if !errors.Is(err, repository.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestDepartmentService_Delete_Reassign_HasChildren_ErrConflict(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}, {ID: ids[1]}}, nil
		},
		IsDescendantFn: func(_ context.Context, _, _ int64) (bool, error) { return false, nil },
		HasChildrenFn:  func(_ context.Context, _ int64) (bool, error) { return true, nil },
	}
	svc := newSvc(dr, nil, nil)

	err := svc.Delete(context.Background(), 1, DeleteOpts{Mode: DeleteReassign, TargetID: ptrInt64(2)})
	if !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}

func TestDepartmentService_Delete_Reassign_Happy(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}, {ID: ids[1]}}, nil
		},
		IsDescendantFn: func(_ context.Context, _, _ int64) (bool, error) { return false, nil },
		HasChildrenFn:  func(_ context.Context, _ int64) (bool, error) { return false, nil },
	}
	er := &mockEmpRepo{
		ReassignEmployeesFn: func(_ context.Context, from, to int64) (int64, error) {
			if from != 1 || to != 2 {
				t.Fatalf("reassign args: from=%d to=%d", from, to)
			}
			return 5, nil
		},
	}
	svc := newSvc(dr, er, nil)

	err := svc.Delete(context.Background(), 1, DeleteOpts{Mode: DeleteReassign, TargetID: ptrInt64(2)})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	want := []string{"GetForUpdate", "IsDescendant", "HasChildren", "Delete"}
	if !equalSlices(dr.Calls, want) {
		t.Fatalf("dept calls: %v want %v", dr.Calls, want)
	}
	if len(er.Calls) != 1 || er.Calls[0] != "ReassignEmployees" {
		t.Fatalf("emp calls: %v", er.Calls)
	}
}

func TestDepartmentService_Delete_Cascade_Happy(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}}, nil
		},
	}
	svc := newSvc(dr, nil, nil)

	err := svc.Delete(context.Background(), 1, DeleteOpts{Mode: DeleteCascade})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	want := []string{"GetForUpdate", "Delete"}
	if !equalSlices(dr.Calls, want) {
		t.Fatalf("calls: %v want %v", dr.Calls, want)
	}
}

func TestDepartmentService_Delete_Cascade_NotFound(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetForUpdateFn: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return nil, repository.ErrNotFound
		},
	}
	svc := newSvc(dr, nil, nil)

	err := svc.Delete(context.Background(), 999, DeleteOpts{Mode: DeleteCascade})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

// helpers

func itoa(n int) string {
	// для table-тестов чтоб не тащить strconv в тестовое имя
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	pos := len(b)
	for n > 0 {
		pos--
		b[pos] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}

func equalSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

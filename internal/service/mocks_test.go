package service

import (
	"context"

	"github.com/ilpaka/hitalent/internal/repository"
)

// если *Fn==nil метод возвращает zero-values; Calls - порядок вызовов
type mockDeptRepo struct {
	CreateFn       func(ctx context.Context, d *repository.Department) error
	GetFn          func(ctx context.Context, id int64) (*repository.Department, error)
	GetForUpdateFn func(ctx context.Context, ids []int64) ([]repository.Department, error)
	UpdateFn       func(ctx context.Context, id int64, name *string, parentID *repository.Nullable[int64]) error
	DeleteFn       func(ctx context.Context, id int64) error
	IsDescendantFn func(ctx context.Context, ancestorID, candidateID int64) (bool, error)
	HasChildrenFn  func(ctx context.Context, id int64) (bool, error)
	GetSubtreeFn   func(ctx context.Context, rootID int64, depth int) ([]repository.SubtreeNode, error)

	Calls []string // имена методов в порядке вызова
}

func (m *mockDeptRepo) Create(ctx context.Context, d *repository.Department) error {
	m.Calls = append(m.Calls, "Create")
	if m.CreateFn != nil {
		return m.CreateFn(ctx, d)
	}
	return nil
}

func (m *mockDeptRepo) Get(ctx context.Context, id int64) (*repository.Department, error) {
	m.Calls = append(m.Calls, "Get")
	if m.GetFn != nil {
		return m.GetFn(ctx, id)
	}
	return nil, nil
}

func (m *mockDeptRepo) GetForUpdate(ctx context.Context, ids []int64) ([]repository.Department, error) {
	m.Calls = append(m.Calls, "GetForUpdate")
	if m.GetForUpdateFn != nil {
		return m.GetForUpdateFn(ctx, ids)
	}
	return nil, nil
}

func (m *mockDeptRepo) Update(ctx context.Context, id int64, name *string, parentID *repository.Nullable[int64]) error {
	m.Calls = append(m.Calls, "Update")
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, id, name, parentID)
	}
	return nil
}

func (m *mockDeptRepo) Delete(ctx context.Context, id int64) error {
	m.Calls = append(m.Calls, "Delete")
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, id)
	}
	return nil
}

func (m *mockDeptRepo) IsDescendant(ctx context.Context, ancestorID, candidateID int64) (bool, error) {
	m.Calls = append(m.Calls, "IsDescendant")
	if m.IsDescendantFn != nil {
		return m.IsDescendantFn(ctx, ancestorID, candidateID)
	}
	return false, nil
}

func (m *mockDeptRepo) HasChildren(ctx context.Context, id int64) (bool, error) {
	m.Calls = append(m.Calls, "HasChildren")
	if m.HasChildrenFn != nil {
		return m.HasChildrenFn(ctx, id)
	}
	return false, nil
}

func (m *mockDeptRepo) GetSubtree(ctx context.Context, rootID int64, depth int) ([]repository.SubtreeNode, error) {
	m.Calls = append(m.Calls, "GetSubtree")
	if m.GetSubtreeFn != nil {
		return m.GetSubtreeFn(ctx, rootID, depth)
	}
	return nil, nil
}

type mockEmpRepo struct {
	CreateFn              func(ctx context.Context, e *repository.Employee) error
	ListByDepartmentFn    func(ctx context.Context, departmentID int64, sortBy string) ([]repository.Employee, error)
	ListByDepartmentIDsFn func(ctx context.Context, departmentIDs []int64, sortBy string) ([]repository.Employee, error)
	ReassignEmployeesFn   func(ctx context.Context, fromID, toID int64) (int64, error)

	Calls []string
}

func (m *mockEmpRepo) Create(ctx context.Context, e *repository.Employee) error {
	m.Calls = append(m.Calls, "Create")
	if m.CreateFn != nil {
		return m.CreateFn(ctx, e)
	}
	return nil
}

func (m *mockEmpRepo) ListByDepartment(ctx context.Context, departmentID int64, sortBy string) ([]repository.Employee, error) {
	m.Calls = append(m.Calls, "ListByDepartment")
	if m.ListByDepartmentFn != nil {
		return m.ListByDepartmentFn(ctx, departmentID, sortBy)
	}
	return nil, nil
}

func (m *mockEmpRepo) ListByDepartmentIDs(ctx context.Context, departmentIDs []int64, sortBy string) ([]repository.Employee, error) {
	m.Calls = append(m.Calls, "ListByDepartmentIDs")
	if m.ListByDepartmentIDsFn != nil {
		return m.ListByDepartmentIDsFn(ctx, departmentIDs, sortBy)
	}
	return nil, nil
}

func (m *mockEmpRepo) ReassignEmployees(ctx context.Context, fromID, toID int64) (int64, error) {
	m.Calls = append(m.Calls, "ReassignEmployees")
	if m.ReassignEmployeesFn != nil {
		return m.ReassignEmployeesFn(ctx, fromID, toID)
	}
	return 0, nil
}

// прокидываем fn(ctx) без реальной транзакции
type fakeTx struct {
	Calls int
}

func (f *fakeTx) RunInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	f.Calls++
	return fn(ctx)
}

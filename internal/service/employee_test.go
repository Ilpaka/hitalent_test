package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ilpaka/hitalent/internal/repository"
)

func newEmpSvc(dr *mockDeptRepo, er *mockEmpRepo) *EmployeeService {
	if dr == nil {
		dr = &mockDeptRepo{}
	}
	if er == nil {
		er = &mockEmpRepo{}
	}
	return NewEmployeeService(dr, er, silentLogger())
}

func TestEmployeeService_Create_Happy(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetFn: func(_ context.Context, id int64) (*repository.Department, error) {
			return &repository.Department{ID: id, Name: "Dept"}, nil
		},
	}
	var captured *repository.Employee
	er := &mockEmpRepo{
		CreateFn: func(_ context.Context, e *repository.Employee) error {
			e.ID = 77
			captured = e
			return nil
		},
	}
	svc := newEmpSvc(dr, er)

	hired := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	got, err := svc.Create(context.Background(), 1, "  Alice  ", "  Eng  ", &hired)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if got.ID != 77 {
		t.Fatalf("ID %d", got.ID)
	}
	if captured.FullName != "Alice" || captured.Position != "Eng" {
		t.Fatalf("trim failed: %+v", captured)
	}
	if captured.HiredAt == nil || !captured.HiredAt.Equal(hired) {
		t.Fatalf("hired_at: %v", captured.HiredAt)
	}
}

func TestEmployeeService_Create_DeptMissing(t *testing.T) {
	t.Parallel()
	dr := &mockDeptRepo{
		GetFn: func(_ context.Context, _ int64) (*repository.Department, error) {
			return nil, repository.ErrNotFound
		},
	}
	er := &mockEmpRepo{}
	svc := newEmpSvc(dr, er)

	_, err := svc.Create(context.Background(), 99999, "X", "Y", nil)
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if len(er.Calls) != 0 {
		t.Fatalf("emp repo touched: %v", er.Calls)
	}
}

func TestEmployeeService_Create_ValidationErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		fullName string
		position string
	}{
		{"empty full_name", "", "Engineer"},
		{"whitespace full_name", "   ", "Engineer"},
		{"empty position", "Alice", ""},
		{"whitespace position", "Alice", "  "},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dr := &mockDeptRepo{}
			er := &mockEmpRepo{}
			svc := newEmpSvc(dr, er)
			_, err := svc.Create(context.Background(), 1, tc.fullName, tc.position, nil)
			if !errors.Is(err, repository.ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			// До repo даже не должны дойти
			if len(dr.Calls) != 0 || len(er.Calls) != 0 {
				t.Fatalf("repos touched: dr=%v er=%v", dr.Calls, er.Calls)
			}
		})
	}
}

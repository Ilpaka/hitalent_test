package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ilpaka/hitalent/internal/repository"
	"github.com/ilpaka/hitalent/internal/service"
)

// здесь тесты гоняют handler+service+DTO в связке (БД мокается на уровне repo)

type tDeptRepo struct {
	create       func(ctx context.Context, d *repository.Department) error
	get          func(ctx context.Context, id int64) (*repository.Department, error)
	getForUpdate func(ctx context.Context, ids []int64) ([]repository.Department, error)
	update       func(ctx context.Context, id int64, name *string, parentID *repository.Nullable[int64]) error
	delete_      func(ctx context.Context, id int64) error
	isDescendant func(ctx context.Context, a, c int64) (bool, error)
	hasChildren  func(ctx context.Context, id int64) (bool, error)
	getSubtree   func(ctx context.Context, rootID int64, depth int) ([]repository.SubtreeNode, error)
}

func (m *tDeptRepo) Create(ctx context.Context, d *repository.Department) error {
	if m.create != nil {
		return m.create(ctx, d)
	}
	return nil
}
func (m *tDeptRepo) Get(ctx context.Context, id int64) (*repository.Department, error) {
	if m.get != nil {
		return m.get(ctx, id)
	}
	return nil, nil
}
func (m *tDeptRepo) GetForUpdate(ctx context.Context, ids []int64) ([]repository.Department, error) {
	if m.getForUpdate != nil {
		return m.getForUpdate(ctx, ids)
	}
	return nil, nil
}
func (m *tDeptRepo) Update(ctx context.Context, id int64, name *string, parentID *repository.Nullable[int64]) error {
	if m.update != nil {
		return m.update(ctx, id, name, parentID)
	}
	return nil
}
func (m *tDeptRepo) Delete(ctx context.Context, id int64) error {
	if m.delete_ != nil {
		return m.delete_(ctx, id)
	}
	return nil
}
func (m *tDeptRepo) IsDescendant(ctx context.Context, a, c int64) (bool, error) {
	if m.isDescendant != nil {
		return m.isDescendant(ctx, a, c)
	}
	return false, nil
}
func (m *tDeptRepo) HasChildren(ctx context.Context, id int64) (bool, error) {
	if m.hasChildren != nil {
		return m.hasChildren(ctx, id)
	}
	return false, nil
}
func (m *tDeptRepo) GetSubtree(ctx context.Context, rootID int64, depth int) ([]repository.SubtreeNode, error) {
	if m.getSubtree != nil {
		return m.getSubtree(ctx, rootID, depth)
	}
	return nil, nil
}

type tEmpRepo struct {
	create              func(ctx context.Context, e *repository.Employee) error
	listByDepartment    func(ctx context.Context, id int64, sortBy string) ([]repository.Employee, error)
	listByDepartmentIDs func(ctx context.Context, ids []int64, sortBy string) ([]repository.Employee, error)
	reassignEmployees   func(ctx context.Context, from, to int64) (int64, error)
}

func (m *tEmpRepo) Create(ctx context.Context, e *repository.Employee) error {
	if m.create != nil {
		return m.create(ctx, e)
	}
	return nil
}
func (m *tEmpRepo) ListByDepartment(ctx context.Context, id int64, sortBy string) ([]repository.Employee, error) {
	if m.listByDepartment != nil {
		return m.listByDepartment(ctx, id, sortBy)
	}
	return nil, nil
}
func (m *tEmpRepo) ListByDepartmentIDs(ctx context.Context, ids []int64, sortBy string) ([]repository.Employee, error) {
	if m.listByDepartmentIDs != nil {
		return m.listByDepartmentIDs(ctx, ids, sortBy)
	}
	return nil, nil
}
func (m *tEmpRepo) ReassignEmployees(ctx context.Context, from, to int64) (int64, error) {
	if m.reassignEmployees != nil {
		return m.reassignEmployees(ctx, from, to)
	}
	return 0, nil
}

type tTx struct{}

func (tTx) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}


func testServer(dr *tDeptRepo, er *tEmpRepo) http.Handler {
	if dr == nil {
		dr = &tDeptRepo{}
	}
	if er == nil {
		er = &tEmpRepo{}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	deptSvc := service.NewDepartmentService(dr, er, tTx{}, logger)
	empSvc := service.NewEmployeeService(dr, er, logger)
	return NewRouter(Deps{
		DeptSvc:    deptSvc,
		EmployeSvc: empSvc,
		Logger:     logger,
	})
}

func doRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func ptr[T any](v T) *T { return &v }


func TestHandler_CreateDepartment_Happy(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		create: func(_ context.Context, d *repository.Department) error {
			d.ID = 100
			d.CreatedAt = time.Now()
			return nil
		},
	}
	h := testServer(dr, nil)

	rec := doRequest(t, h, "POST", "/departments/", `{"name":"  Eng  "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got DepartmentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != 100 || got.Name != "Eng" {
		t.Fatalf("got %+v", got)
	}
}

func TestHandler_CreateDepartment_BadJSON(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "POST", "/departments/", `{bad}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CreateDepartment_UnknownField(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "POST", "/departments/", `{"name":"x","secret":"y"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}


func TestHandler_GetDepartment_Tree(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		getSubtree: func(_ context.Context, _ int64, _ int) ([]repository.SubtreeNode, error) {
			return []repository.SubtreeNode{
				{Department: repository.Department{ID: 1, Name: "Root"}, Depth: 1},
				{Department: repository.Department{ID: 2, Name: "Child", ParentID: ptr[int64](1)}, Depth: 2},
			}, nil
		},
	}
	er := &tEmpRepo{
		listByDepartmentIDs: func(_ context.Context, _ []int64, _ string) ([]repository.Employee, error) {
			return []repository.Employee{{ID: 10, DepartmentID: 2, FullName: "A", Position: "B"}}, nil
		},
	}
	h := testServer(dr, er)

	rec := doRequest(t, h, "GET", "/departments/1?depth=3&include_employees=true", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var tree DepartmentTreeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tree); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if tree.Department.ID != 1 || len(tree.Children) != 1 {
		t.Fatalf("tree wrong: %+v", tree)
	}
	if len(tree.Children[0].Employees) != 1 {
		t.Fatalf("emps: %+v", tree.Children[0].Employees)
	}
	// employees=null/[] на root: include=true и emps пуст
	if tree.Employees == nil {
		t.Fatalf("root employees should be [] (non-nil), got nil")
	}
}

func TestHandler_GetDepartment_BadID(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "GET", "/departments/abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestHandler_GetDepartment_NotFound(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		getSubtree: func(_ context.Context, _ int64, _ int) ([]repository.SubtreeNode, error) {
			return nil, nil
		},
	}
	h := testServer(dr, nil)
	rec := doRequest(t, h, "GET", "/departments/999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}


func TestHandler_PatchDepartment_Rename(t *testing.T) {
	t.Parallel()
	var capturedName string
	dr := &tDeptRepo{
		update: func(_ context.Context, _ int64, name *string, _ *repository.Nullable[int64]) error {
			if name != nil {
				capturedName = *name
			}
			return nil
		},
		get: func(_ context.Context, id int64) (*repository.Department, error) {
			return &repository.Department{ID: id, Name: "Renamed"}, nil
		},
	}
	h := testServer(dr, nil)

	rec := doRequest(t, h, "PATCH", "/departments/1", `{"name":"Renamed"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if capturedName != "Renamed" {
		t.Fatalf("name not passed to repo: %q", capturedName)
	}
	var got DepartmentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Name != "Renamed" {
		t.Fatalf("got %+v", got)
	}
}

func TestHandler_PatchDepartment_NullParent(t *testing.T) {
	t.Parallel()
	var capturedParent *repository.Nullable[int64]
	dr := &tDeptRepo{
		getForUpdate: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}}, nil
		},
		update: func(_ context.Context, _ int64, _ *string, pid *repository.Nullable[int64]) error {
			capturedParent = pid
			return nil
		},
		get: func(_ context.Context, id int64) (*repository.Department, error) {
			return &repository.Department{ID: id, Name: "X"}, nil
		},
	}
	h := testServer(dr, nil)

	rec := doRequest(t, h, "PATCH", "/departments/1", `{"parent_id":null}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if capturedParent == nil || !capturedParent.Set || capturedParent.Value != nil {
		t.Fatalf("Nullable not propagated: %+v", capturedParent)
	}
}

func TestHandler_PatchDepartment_Cycle(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		getForUpdate: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}, {ID: ids[1]}}, nil
		},
		isDescendant: func(_ context.Context, _, _ int64) (bool, error) { return true, nil },
	}
	h := testServer(dr, nil)

	rec := doRequest(t, h, "PATCH", "/departments/1", `{"parent_id":5}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}


func TestHandler_DeleteDepartment_NoMode(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "DELETE", "/departments/1", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestHandler_DeleteDepartment_ReassignNoTarget(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "DELETE", "/departments/1?mode=reassign", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_DeleteDepartment_CascadeHappy(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		getForUpdate: func(_ context.Context, ids []int64) ([]repository.Department, error) {
			return []repository.Department{{ID: ids[0]}}, nil
		},
	}
	h := testServer(dr, nil)
	rec := doRequest(t, h, "DELETE", "/departments/1?mode=cascade", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}


func TestRouter_UnknownRoute_404(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "GET", "/unknown", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRouter_WrongMethod_405(t *testing.T) {
	t.Parallel()
	h := testServer(nil, nil)
	rec := doRequest(t, h, "PUT", "/departments/1", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", rec.Code)
	}
}


func TestHandler_CreateEmployee_Happy(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		get: func(_ context.Context, _ int64) (*repository.Department, error) {
			return &repository.Department{ID: 1, Name: "Dept"}, nil
		},
	}
	er := &tEmpRepo{
		create: func(_ context.Context, e *repository.Employee) error {
			e.ID = 200
			e.CreatedAt = time.Now()
			return nil
		},
	}
	h := testServer(dr, er)

	rec := doRequest(t, h, "POST", "/departments/1/employees/",
		`{"full_name":"Alice","position":"Eng","hired_at":"2024-01-15"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got EmployeeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != 200 || got.FullName != "Alice" {
		t.Fatalf("got %+v", got)
	}
	if got.HiredAt == nil {
		t.Fatal("HiredAt is nil")
	}
	if time.Time(*got.HiredAt).Format("2006-01-02") != "2024-01-15" {
		t.Fatalf("HiredAt: %v", *got.HiredAt)
	}
}

func TestHandler_CreateEmployee_DeptMissing(t *testing.T) {
	t.Parallel()
	dr := &tDeptRepo{
		get: func(_ context.Context, _ int64) (*repository.Department, error) {
			return nil, repository.ErrNotFound
		},
	}
	h := testServer(dr, nil)
	rec := doRequest(t, h, "POST", "/departments/99/employees/",
		`{"full_name":"X","position":"Y"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}

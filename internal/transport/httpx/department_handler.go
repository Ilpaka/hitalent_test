package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/ilpaka/hitalent/internal/repository"
	"github.com/ilpaka/hitalent/internal/service"
)

type DepartmentHandler struct {
	svc *service.DepartmentService
}

func NewDepartmentHandler(svc *service.DepartmentService) *DepartmentHandler {
	return &DepartmentHandler{svc: svc}
}

// POST /departments/
func (h *DepartmentHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req DepartmentCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, err.Error())
		return
	}

	d, err := h.svc.Create(r.Context(), req.Name, req.ParentID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, departmentToResponse(*d))
}

// GET /departments/{id}
// Query params:
//
//	depth=int            (default 1, clamped 1..5)
//	include_employees=bool (default true)
//	employee_sort=created_at|full_name (default created_at)
func (h *DepartmentHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}

	q := r.URL.Query()
	depth := 1
	if v := q.Get("depth"); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil {
			badRequest(w, "invalid depth: must be integer")
			return
		}
		depth = d
	}

	includeEmployees := true
	if v := q.Get("include_employees"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			badRequest(w, "invalid include_employees: must be boolean")
			return
		}
		includeEmployees = b
	}

	sortBy := q.Get("employee_sort")
	if sortBy != "" && sortBy != service.EmployeeSortByCreated && sortBy != service.EmployeeSortByFullName {
		badRequest(w, "invalid employee_sort: must be 'created_at' or 'full_name'")
		return
	}

	tree, err := h.svc.Get(r.Context(), id, depth, includeEmployees, sortBy)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, treeToResponse(tree))
}

// PATCH /departments/{id}
func (h *DepartmentHandler) Patch(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}

	var req DepartmentPatchRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, err.Error())
		return
	}

	// ParentID — value, не pointer. Передаём адрес чтобы service видел Set.
	if err := h.svc.Update(r.Context(), id, req.Name, &req.ParentID); err != nil {
		writeError(w, r, err)
		return
	}
	writeNoContent(w)
}

// DELETE /departments/{id}
// Query params:
//
//	mode=cascade|reassign                 (required)
//	reassign_to_department_id=int         (required when mode=reassign)
func (h *DepartmentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}

	q := r.URL.Query()
	mode := q.Get("mode")
	if mode == "" {
		badRequest(w, "mode is required: 'cascade' or 'reassign'")
		return
	}

	opts := service.DeleteOpts{Mode: service.DeleteMode(mode)}

	if mode == string(service.DeleteReassign) {
		raw := q.Get("reassign_to_department_id")
		if raw == "" {
			badRequest(w, "reassign_to_department_id is required for mode=reassign")
			return
		}
		target, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || target <= 0 {
			badRequest(w, "invalid reassign_to_department_id")
			return
		}
		opts.TargetID = &target
	}

	if err := h.svc.Delete(r.Context(), id, opts); err != nil {
		writeError(w, r, err)
		return
	}
	writeNoContent(w)
}

// ----------------------------------------------------------------------------
// helpers
// ----------------------------------------------------------------------------

func parseIDParam(r *http.Request, key string) (int64, error) {
	raw := r.PathValue(key)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: %s must be a positive integer", repository.ErrInvalidInput, key)
	}
	return id, nil
}

// decodeJSON — строгий декодер: DisallowUnknownFields + ровно один JSON-объект.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON body: " + err.Error())
	}
	// Защита от мусора после JSON-объекта (например {"a":1}{"b":2}).
	if dec.More() {
		return errors.New("invalid JSON body: extra data after object")
	}
	return nil
}

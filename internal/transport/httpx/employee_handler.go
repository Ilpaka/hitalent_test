package httpx

import (
	"net/http"
	"time"

	"github.com/ilpaka/hitalent/internal/service"
)

type EmployeeHandler struct {
	svc *service.EmployeeService
}

func NewEmployeeHandler(svc *service.EmployeeService) *EmployeeHandler {
	return &EmployeeHandler{svc: svc}
}

// POST /departments/{id}/employees/
func (h *EmployeeHandler) Create(w http.ResponseWriter, r *http.Request) {
	deptID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}

	var req EmployeeCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, err.Error())
		return
	}

	var hired *time.Time
	if req.HiredAt != nil {
		t := time.Time(*req.HiredAt)
		hired = &t
	}

	emp, err := h.svc.Create(r.Context(), deptID, req.FullName, req.Position, hired)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, employeeToResponse(*emp))
}

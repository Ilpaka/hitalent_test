package httpx

import (
	"errors"
	"strings"
	"time"

	"github.com/ilpaka/hitalent/internal/repository"
	"github.com/ilpaka/hitalent/internal/service"
)

// Date - формат YYYY-MM-DD без времени (под колонку hired_at DATE)
type Date time.Time

const dateLayout = "2006-01-02"

func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Time(d).Format(dateLayout) + `"`), nil
}

func (d *Date) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "null" {
		return nil
	}
	if s == "" {
		return errors.New("empty string is not a valid date, use null or omit the field")
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return err
	}
	*d = Date(t)
	return nil
}

type DepartmentCreateRequest struct {
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
}

type DepartmentPatchRequest struct {
	Name     *string                    `json:"name,omitempty"`
	ParentID repository.Nullable[int64] `json:"parent_id"`
}

type EmployeeCreateRequest struct {
	FullName string `json:"full_name"`
	Position string `json:"position"`
	HiredAt  *Date  `json:"hired_at,omitempty"`
}

type DepartmentResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	ParentID  *int64    `json:"parent_id"`
	CreatedAt time.Time `json:"created_at"`
}

func departmentToResponse(d repository.Department) DepartmentResponse {
	return DepartmentResponse{
		ID:        d.ID,
		Name:      d.Name,
		ParentID:  d.ParentID,
		CreatedAt: d.CreatedAt,
	}
}

type EmployeeResponse struct {
	ID           int64     `json:"id"`
	DepartmentID int64     `json:"department_id"`
	FullName     string    `json:"full_name"`
	Position     string    `json:"position"`
	HiredAt      *Date     `json:"hired_at"`
	CreatedAt    time.Time `json:"created_at"`
}

func employeeToResponse(e repository.Employee) EmployeeResponse {
	var hired *Date
	if e.HiredAt != nil {
		d := Date(*e.HiredAt)
		hired = &d
	}
	return EmployeeResponse{
		ID:           e.ID,
		DepartmentID: e.DepartmentID,
		FullName:     e.FullName,
		Position:     e.Position,
		HiredAt:      hired,
		CreatedAt:    e.CreatedAt,
	}
}

// employees: null если include_employees=false, [] если запрашивали но пусто
type DepartmentTreeResponse struct {
	Department DepartmentResponse       `json:"department"`
	Employees  []EmployeeResponse       `json:"employees"`
	Children   []DepartmentTreeResponse `json:"children"`
}

func treeToResponse(t *service.DepartmentTree) DepartmentTreeResponse {
	resp := DepartmentTreeResponse{
		Department: departmentToResponse(t.Department),
		Children:   make([]DepartmentTreeResponse, 0, len(t.Children)),
	}
	if t.Employees != nil {
		resp.Employees = make([]EmployeeResponse, 0, len(t.Employees))
		for _, e := range t.Employees {
			resp.Employees = append(resp.Employees, employeeToResponse(e))
		}
	}
	for _, c := range t.Children {
		resp.Children = append(resp.Children, treeToResponse(c))
	}
	return resp
}

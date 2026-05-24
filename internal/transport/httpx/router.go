package httpx

import (
	"log/slog"
	"net/http"

	"github.com/ilpaka/hitalent/internal/service"
	"gorm.io/gorm"
)

const MaxBodyBytes = 1 << 20 // 1 MiB

type Deps struct {
	DB         *gorm.DB
	DeptSvc    *service.DepartmentService
	EmployeSvc *service.EmployeeService
	Logger     *slog.Logger
}

func NewRouter(d Deps) http.Handler {
	deptH := NewDepartmentHandler(d.DeptSvc)
	empH := NewEmployeeHandler(d.EmployeSvc)
	healthH := NewHealthHandler(d.DB)

	mux := http.NewServeMux()

	// {$} = конец пути. Без него "POST /departments/" становится subtree-паттерном
	// и матчит также "POST /departments/anything"
	mux.HandleFunc("POST /departments/{$}", deptH.Create)
	mux.HandleFunc("GET /departments/{id}", deptH.Get)
	mux.HandleFunc("PATCH /departments/{id}", deptH.Patch)
	mux.HandleFunc("DELETE /departments/{id}", deptH.Delete)
	mux.HandleFunc("POST /departments/{id}/employees/{$}", empH.Create)
	mux.HandleFunc("GET /healthz", healthH.Handle)

	// recover снаружи всех чтобы ловить panic и из middleware тоже
	var h http.Handler = mux
	h = bodyLimitMiddleware(MaxBodyBytes)(h)
	h = loggerMiddleware(d.Logger)(h)
	h = recoverMiddleware(d.Logger)(h)
	return h
}

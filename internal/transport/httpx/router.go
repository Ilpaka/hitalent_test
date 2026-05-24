package httpx

import (
	"log/slog"
	"net/http"

	"github.com/ilpaka/hitalent/internal/service"
	"gorm.io/gorm"
)

// MaxBodyBytes — лимит на тело POST/PATCH-запросов.
// 1 MiB более чем достаточно для любого осмысленного DTO в этом API.
const MaxBodyBytes = 1 << 20

// Deps — внешние зависимости для NewRouter.
type Deps struct {
	DB         *gorm.DB
	DeptSvc    *service.DepartmentService
	EmployeSvc *service.EmployeeService
	Logger     *slog.Logger
}

// NewRouter собирает все маршруты + middleware chain и возвращает http.Handler.
//
// Цепочка middleware (от внешнего к внутреннему):
//
//	recover → logger → bodyLimit → mux
//
// recover снаружи всех, чтобы ловить panic из middleware тоже.
func NewRouter(d Deps) http.Handler {
	deptH := NewDepartmentHandler(d.DeptSvc)
	empH := NewEmployeeHandler(d.EmployeSvc)
	healthH := NewHealthHandler(d.DB)

	mux := http.NewServeMux()

	// {$} — anchor конца пути, иначе "POST /departments/" станет subtree-паттерном
	// и будет ловить также "POST /departments/anything".
	mux.HandleFunc("POST /departments/{$}", deptH.Create)
	mux.HandleFunc("GET /departments/{id}", deptH.Get)
	mux.HandleFunc("PATCH /departments/{id}", deptH.Patch)
	mux.HandleFunc("DELETE /departments/{id}", deptH.Delete)
	mux.HandleFunc("POST /departments/{id}/employees/{$}", empH.Create)
	mux.HandleFunc("GET /healthz", healthH.Handle)

	var h http.Handler = mux
	h = bodyLimitMiddleware(MaxBodyBytes)(h)
	h = loggerMiddleware(d.Logger)(h)
	h = recoverMiddleware(d.Logger)(h)
	return h
}

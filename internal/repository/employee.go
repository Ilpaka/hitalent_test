package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Employee — модель таблицы employees.
// HiredAt — опциональное поле (по ТЗ), поэтому указатель.
type Employee struct {
	ID           int64      `gorm:"primaryKey;column:id"`
	DepartmentID int64      `gorm:"column:department_id"`
	FullName     string     `gorm:"column:full_name"`
	Position     string     `gorm:"column:position"`
	HiredAt      *time.Time `gorm:"column:hired_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;autoCreateTime"`
}

func (Employee) TableName() string {
	return "employees"
}

type EmployeeRepository interface {
	Create(ctx context.Context, e *Employee) error
	ListByDepartment(ctx context.Context, departmentID int64, sortBy string) ([]Employee, error)
	ListByDepartmentIDs(ctx context.Context, departmentIDs []int64, sortBy string) ([]Employee, error)
	ReassignEmployees(ctx context.Context, fromID, toID int64) (int64, error)
}

type employeeRepo struct {
	db *gorm.DB
}

func NewEmployeeRepository(db *gorm.DB) EmployeeRepository {
	return &employeeRepo{db: db}
}

// employeeOrder — whitelist допустимых ORDER BY.
// sortBy приходит от пользователя, в SQL передавать его напрямую = SQL injection.
// Стабильность: тай-брейкер по id ASC чтобы порядок был детерминированным
// при одинаковых created_at / full_name.
func employeeOrder(sortBy string) string {
	switch sortBy {
	case "full_name":
		return "full_name ASC, id ASC"
	default:
		return "created_at ASC, id ASC"
	}
}

func (r *employeeRepo) Create(ctx context.Context, e *Employee) error {
	if err := dbFromCtx(ctx, r.db).Create(e).Error; err != nil {
		if mapped := mapPgError(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("repository.Create: %w", err)
	}
	return nil
}

func (r *employeeRepo) ListByDepartment(ctx context.Context, departmentID int64, sortBy string) ([]Employee, error) {
	var res []Employee
	if err := dbFromCtx(ctx, r.db).
		Where("department_id = ?", departmentID).
		Order(employeeOrder(sortBy)).
		Find(&res).Error; err != nil {
		return nil, fmt.Errorf("repository.ListByDepartment: %w", err)
	}
	return res, nil
}

func (r *employeeRepo) ListByDepartmentIDs(ctx context.Context, departmentIDs []int64, sortBy string) ([]Employee, error) {
	if len(departmentIDs) == 0 {
		return []Employee{}, nil
	}

	var res []Employee
	if err := dbFromCtx(ctx, r.db).
		Where("department_id IN ?", departmentIDs).
		Order(employeeOrder(sortBy)).
		Find(&res).Error; err != nil {
		return nil, fmt.Errorf("repository.ListByDepartmentIDs: %w", err)
	}
	return res, nil
}

func (r *employeeRepo) ReassignEmployees(ctx context.Context, fromID, toID int64) (int64, error) {
	q := dbFromCtx(ctx, r.db).
		Model(&Employee{}).
		Where("department_id = ?", fromID).
		Update("department_id", toID)
	if q.Error != nil {
		return 0, fmt.Errorf("repository.ReassignEmployees: %w", q.Error)
	}
	return q.RowsAffected, nil
}

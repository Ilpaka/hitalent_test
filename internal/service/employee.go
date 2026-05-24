package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ilpaka/hitalent/internal/repository"
)

type EmployeeService struct {
	deptRepo repository.DepartmentRepository
	empRepo  repository.EmployeeRepository
	logger   *slog.Logger
}

func NewEmployeeService(
	deptRepo repository.DepartmentRepository,
	empRepo repository.EmployeeRepository,
	logger *slog.Logger,
) *EmployeeService {
	return &EmployeeService{
		deptRepo: deptRepo,
		empRepo:  empRepo,
		logger:   logger,
	}
}

// ТЗ требует 404 если департамент не найден, поэтому делаем явный Get
// вместо маппинга FK violation (тот стал бы 400)
func (s *EmployeeService) Create(
	ctx context.Context,
	departmentID int64,
	fullName, position string,
	hiredAt *time.Time,
) (*repository.Employee, error) {
	fullName, err := validateName("full_name", fullName)
	if err != nil {
		return nil, err
	}
	position, err = validateName("position", position)
	if err != nil {
		return nil, err
	}

	if _, err := s.deptRepo.Get(ctx, departmentID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, repository.ErrNotFound
		}
		return nil, fmt.Errorf("service.Create: check dept: %w", err)
	}

	e := &repository.Employee{
		DepartmentID: departmentID,
		FullName:     fullName,
		Position:     position,
		HiredAt:      hiredAt,
	}
	if err := s.empRepo.Create(ctx, e); err != nil {
		return nil, fmt.Errorf("service.Create: %w", err)
	}
	return e, nil
}

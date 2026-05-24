package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Department struct {
	ID        int64 `gorm:"primaryKey"`
	Name      string
	ParentID  *int64
	CreatedAt time.Time
}

func (Department) TableName() string { return "departments" }

type DepartmentRepository interface {
	Create(ctx context.Context, d *Department) error
	Get(ctx context.Context, id int64) (*Department, error)
	GetForUpdate(ctx context.Context, ids []int64) ([]Department, error)
	Update(ctx context.Context, id int64, name *string, parentID *Nullable[int64]) error
	Delete(ctx context.Context, id int64) error
	IsDescendant(ctx context.Context, ancestorID, candidateID int64) (bool, error)
	HasChildren(ctx context.Context, id int64) (bool, error)
	GetSubtree(ctx context.Context, rootID int64, depth int) ([]SubtreeNode, error)
}

// строка из recursive CTE: department + уровень в поддереве
type SubtreeNode struct {
	Department
	Depth int
}

type departmentRepo struct {
	db *gorm.DB
}

func NewDepartmentRepository(db *gorm.DB) DepartmentRepository {
	return &departmentRepo{db: db}
}

func (r *departmentRepo) Create(ctx context.Context, d *Department) error {
	if err := dbFromCtx(ctx, r.db).Create(d).Error; err != nil {
		if mapped := mapPgError(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("repository.Create: %w", err)
	}
	return nil
}

func (r *departmentRepo) Get(ctx context.Context, id int64) (*Department, error) {
	var d Department
	err := dbFromCtx(ctx, r.db).First(&d, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		if mapped := mapPgError(err); mapped != nil {
			return nil, mapped
		}
		return nil, fmt.Errorf("repository.Get: %w", err)
	}
	return &d, nil
}

// SELECT ... FOR UPDATE. Order по id чтобы не словить deadlock на пересекающихся локах
func (r *departmentRepo) GetForUpdate(ctx context.Context, ids []int64) ([]Department, error) {
	var res []Department
	q := dbFromCtx(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).
		Order("id ASC").
		Find(&res)
	if q.Error != nil {
		return nil, fmt.Errorf("repository.GetForUpdate: %w", q.Error)
	}
	if len(res) != len(ids) {
		return nil, ErrNotFound
	}
	return res, nil
}

func (r *departmentRepo) Update(ctx context.Context, id int64, name *string, parentID *Nullable[int64]) error {
	// map а не struct: со struct GORM игнорит zero-values, а нам нужно уметь
	// явно ставить parent_id = NULL
	updates := map[string]any{}
	if name != nil {
		updates["name"] = *name
	}
	if parentID != nil && parentID.Set {
		if parentID.Value == nil {
			updates["parent_id"] = nil
		} else {
			updates["parent_id"] = *parentID.Value
		}
	}
	if len(updates) == 0 {
		return nil
	}

	q := dbFromCtx(ctx, r.db).Model(&Department{}).Where("id = ?", id).Updates(updates)
	if q.Error != nil {
		if mapped := mapPgError(q.Error); mapped != nil {
			return mapped
		}
		return fmt.Errorf("repository.Update: %w", q.Error)
	}
	if q.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *departmentRepo) Delete(ctx context.Context, id int64) error {
	q := dbFromCtx(ctx, r.db).Delete(&Department{}, id)
	if q.Error != nil {
		return fmt.Errorf("repository.Delete: %w", q.Error)
	}
	if q.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// true если candidateID лежит в поддереве ancestorID (корень считается своим же потомком)
func (r *departmentRepo) IsDescendant(ctx context.Context, ancestorID, candidateID int64) (bool, error) {
	const q = `
WITH RECURSIVE subtree AS (
	SELECT id FROM departments WHERE id = ?
	UNION ALL
	SELECT d.id FROM departments d
	JOIN subtree s ON d.parent_id = s.id
)
SELECT EXISTS (SELECT 1 FROM subtree WHERE id = ?)`
	var exists bool
	if err := dbFromCtx(ctx, r.db).Raw(q, ancestorID, candidateID).Scan(&exists).Error; err != nil {
		return false, fmt.Errorf("repository.IsDescendant: %w", err)
	}
	return exists, nil
}

func (r *departmentRepo) HasChildren(ctx context.Context, id int64) (bool, error) {
	var dummy int
	q := dbFromCtx(ctx, r.db).
		Model(&Department{}).
		Select("1").
		Where("parent_id = ?", id).
		Limit(1).
		Scan(&dummy)
	if q.Error != nil {
		return false, fmt.Errorf("repository.HasChildren: %w", q.Error)
	}
	return q.RowsAffected > 0, nil
}

// плоский список узлов до depth (depth=1 - только корень), сборку дерева делает service
func (r *departmentRepo) GetSubtree(ctx context.Context, rootID int64, depth int) ([]SubtreeNode, error) {
	const q = `
WITH RECURSIVE subtree AS (
	SELECT id, name, parent_id, created_at, 1 AS depth
	FROM departments WHERE id = ?
	UNION ALL
	SELECT d.id, d.name, d.parent_id, d.created_at, s.depth + 1
	FROM departments d
	JOIN subtree s ON d.parent_id = s.id
	WHERE s.depth < ?
)
SELECT id, name, parent_id, created_at, depth FROM subtree ORDER BY depth, id`
	var nodes []SubtreeNode
	if err := dbFromCtx(ctx, r.db).Raw(q, rootID, depth).Scan(&nodes).Error; err != nil {
		return nil, fmt.Errorf("repository.GetSubtree: %w", err)
	}
	return nodes, nil
}

package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Department — модель таблицы departments.
// NOT NULL constraints живут в БД (см. миграцию).
// ParentID — указатель, потому что для root это NULL.
type Department struct {
	ID        int64     `gorm:"primaryKey;column:id"`
	Name      string    `gorm:"column:name"`
	ParentID  *int64    `gorm:"column:parent_id"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (Department) TableName() string {
	return "departments"
}

// SubtreeNode — строка результата recursive CTE: department + его глубина в поддереве.
// Depth=1 для корня запроса.
type SubtreeNode struct {
	Department
	Depth int `gorm:"column:depth"`
}

// Nullable[T] — обёртка для PATCH-полей, которые могут быть:
//   - не указаны вообще       (Set: false)
//   - явно равны null         (Set: true,  Value: nil)
//   - явно равны значению     (Set: true,  Value: non-nil)
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// DepartmentRepository — контракт для работы с departments.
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
	if err := dbFromCtx(ctx, r.db).First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("repository.Get: %w", err)
	}
	return &d, nil
}

// GetForUpdate — SELECT ... FOR UPDATE на указанные id'шники.
//
// Дедуплицирует ids, чтобы [1,1,2] не ловило ложный ErrNotFound.
// Сортирует по id ASC — anti-deadlock при блокировке нескольких строк
// в параллельных транзакциях (см. план Шага 2.3).
func (r *departmentRepo) GetForUpdate(ctx context.Context, ids []int64) ([]Department, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	unique := dedupeIDs(ids)

	var res []Department
	q := dbFromCtx(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", unique).
		Order("id ASC").
		Find(&res)
	if q.Error != nil {
		return nil, fmt.Errorf("repository.GetForUpdate: %w", q.Error)
	}
	if len(res) != len(unique) {
		return nil, ErrNotFound
	}
	return res, nil
}

func dedupeIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// Update обновляет name и/или parent_id.
//
//   - name == nil — не трогаем name
//   - parentID == nil — не трогаем parent_id
//   - parentID != nil && parentID.Set && parentID.Value == nil — SET parent_id = NULL
//   - parentID != nil && parentID.Set && parentID.Value != nil — SET parent_id = *Value
//
// Используем map (а не структуру), потому что GORM .Updates(struct) игнорирует
// zero-values, а для нас "SET ... = NULL" — валидная операция.
func (r *departmentRepo) Update(ctx context.Context, id int64, name *string, parentID *Nullable[int64]) error {
	updates := map[string]any{}
	if name != nil {
		updates["name"] = *name
	}
	if parentID != nil && parentID.Set {
		// defensive: разыменовываем явно, чтобы не полагаться на корректную
		// обработку типизированного nil-указателя в map[string]any
		if parentID.Value == nil {
			updates["parent_id"] = nil
		} else {
			updates["parent_id"] = *parentID.Value
		}
	}
	if len(updates) == 0 {
		return nil
	}

	q := dbFromCtx(ctx, r.db).
		Model(&Department{}).
		Where("id = ?", id).
		Updates(updates)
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

// IsDescendant возвращает true если candidateID находится в поддереве ancestorID.
//
// Корень субдерева — сам ancestorID, поэтому IsDescendant(x, x) → true
// (нужно для cycle-check: переместить ноду саму под себя = цикл).
func (r *departmentRepo) IsDescendant(ctx context.Context, ancestorID, candidateID int64) (bool, error) {
	const sql = `
WITH RECURSIVE subtree AS (
    SELECT id FROM departments WHERE id = ?
    UNION ALL
    SELECT d.id
    FROM departments d
    JOIN subtree s ON d.parent_id = s.id
)
SELECT EXISTS (SELECT 1 FROM subtree WHERE id = ?)`

	var exists bool
	if err := dbFromCtx(ctx, r.db).Raw(sql, ancestorID, candidateID).Scan(&exists).Error; err != nil {
		return false, fmt.Errorf("repository.IsDescendant: %w", err)
	}
	return exists, nil
}

// HasChildren — есть ли у department хотя бы один дочерний.
// Через EXISTS, чтобы Postgres остановился на первой найденной строке.
func (r *departmentRepo) HasChildren(ctx context.Context, id int64) (bool, error) {
	var exists bool
	if err := dbFromCtx(ctx, r.db).
		Raw("SELECT EXISTS(SELECT 1 FROM departments WHERE parent_id = ?)", id).
		Scan(&exists).Error; err != nil {
		return false, fmt.Errorf("repository.HasChildren: %w", err)
	}
	return exists, nil
}

// GetSubtree возвращает плоский список department'ов в поддереве rootID,
// ограниченный глубиной (depth=1 — только корень).
//
// Порядок — ORDER BY depth, id — детерминированный, для предсказуемой
// сборки дерева в service и для тестов.
func (r *departmentRepo) GetSubtree(ctx context.Context, rootID int64, depth int) ([]SubtreeNode, error) {
	const sql = `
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
	if err := dbFromCtx(ctx, r.db).Raw(sql, rootID, depth).Scan(&nodes).Error; err != nil {
		return nil, fmt.Errorf("repository.GetSubtree: %w", err)
	}
	return nodes, nil
}

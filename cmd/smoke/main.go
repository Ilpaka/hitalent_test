// Command smoke runs a manual end-to-end exercise of the repository layer
// against a live PostgreSQL. Used during M2 development to verify queries,
// transactions and error mapping. Delete after unit tests are in place (M5).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/ilpaka/hitalent/internal/config"
	"github.com/ilpaka/hitalent/internal/repository"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("smoke FAILED: %v", err)
	}
	fmt.Println("\n🎉 all smoke checks passed")
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	db, err := gorm.Open(postgres.Open(cfg.DBDsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Warn),
	})
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}

	ctx := context.Background()

	// Чистим таблицы перед прогоном — smoke предполагает чистое состояние.
	if err := db.WithContext(ctx).Exec(
		"TRUNCATE TABLE employees, departments RESTART IDENTITY CASCADE",
	).Error; err != nil {
		return fmt.Errorf("truncate: %w", err)
	}

	deptRepo := repository.NewDepartmentRepository(db)
	empRepo := repository.NewEmployeeRepository(db)
	txMgr := repository.NewTxManager(db)

	// 1. Create department (root)
	root := &repository.Department{Name: "Company"}
	if err := deptRepo.Create(ctx, root); err != nil {
		return fmt.Errorf("create root: %w", err)
	}
	if root.ID == 0 || root.CreatedAt.IsZero() {
		return fmt.Errorf("create root: ID/CreatedAt not populated (id=%d, created=%v)", root.ID, root.CreatedAt)
	}
	check("create root", fmt.Sprintf("id=%d", root.ID))

	// 2. Create child + grandchild
	child := &repository.Department{Name: "Engineering", ParentID: &root.ID}
	if err := deptRepo.Create(ctx, child); err != nil {
		return fmt.Errorf("create child: %w", err)
	}
	gchild := &repository.Department{Name: "Backend", ParentID: &child.ID}
	if err := deptRepo.Create(ctx, gchild); err != nil {
		return fmt.Errorf("create gchild: %w", err)
	}
	check("create child/gchild", fmt.Sprintf("child=%d gchild=%d", child.ID, gchild.ID))

	// 3. Duplicate root name → ErrConflict
	dup := &repository.Department{Name: "Company"}
	err = deptRepo.Create(ctx, dup)
	if !errors.Is(err, repository.ErrConflict) {
		return fmt.Errorf("dup name: want ErrConflict, got %v", err)
	}
	check("dup root name → ErrConflict", err.Error())

	// 4. Get found / not found
	got, err := deptRepo.Get(ctx, root.ID)
	if err != nil || got.ID != root.ID {
		return fmt.Errorf("get root: %w", err)
	}
	_, err = deptRepo.Get(ctx, 99999)
	if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("get missing: want ErrNotFound, got %v", err)
	}
	check("Get found / not found", "OK")

	// 5. Employee create + hired_at
	hired := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	emp := &repository.Employee{
		DepartmentID: child.ID,
		FullName:     "John Doe",
		Position:     "Engineer",
		HiredAt:      &hired,
	}
	if err := empRepo.Create(ctx, emp); err != nil {
		return fmt.Errorf("create employee: %w", err)
	}
	check("create employee", fmt.Sprintf("id=%d hired=%s", emp.ID, emp.HiredAt.Format("2006-01-02")))

	// FK violation
	bad := &repository.Employee{DepartmentID: 99999, FullName: "ghost", Position: "x"}
	if err := empRepo.Create(ctx, bad); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("FK violation: want ErrInvalidInput, got %v", err)
	}
	check("FK violation → ErrInvalidInput", "OK")

	// 6. IsDescendant
	if ok, err := deptRepo.IsDescendant(ctx, root.ID, gchild.ID); err != nil || !ok {
		return fmt.Errorf("IsDescendant(root, gchild): want true, got %v err=%v", ok, err)
	}
	if ok, err := deptRepo.IsDescendant(ctx, gchild.ID, root.ID); err != nil || ok {
		return fmt.Errorf("IsDescendant(gchild, root): want false, got %v err=%v", ok, err)
	}
	if ok, err := deptRepo.IsDescendant(ctx, root.ID, root.ID); err != nil || !ok {
		return fmt.Errorf("IsDescendant(root, root): want true (self), got %v err=%v", ok, err)
	}
	check("IsDescendant directions", "OK")

	// 7. HasChildren
	if ok, err := deptRepo.HasChildren(ctx, root.ID); err != nil || !ok {
		return fmt.Errorf("HasChildren(root): want true, got %v err=%v", ok, err)
	}
	if ok, err := deptRepo.HasChildren(ctx, gchild.ID); err != nil || ok {
		return fmt.Errorf("HasChildren(gchild): want false, got %v err=%v", ok, err)
	}
	check("HasChildren root/gchild", "OK")

	// 8. GetSubtree
	nodes, err := deptRepo.GetSubtree(ctx, root.ID, 3)
	if err != nil {
		return fmt.Errorf("GetSubtree depth=3: %w", err)
	}
	if len(nodes) != 3 {
		return fmt.Errorf("GetSubtree depth=3: want 3 nodes, got %d", len(nodes))
	}
	for _, n := range nodes {
		if n.ID == 0 || n.Name == "" {
			return fmt.Errorf("GetSubtree: SubtreeNode embedded fields not populated: %+v", n)
		}
	}
	check("GetSubtree depth=3", fmt.Sprintf("%d nodes (depths %d,%d,%d)", len(nodes), nodes[0].Depth, nodes[1].Depth, nodes[2].Depth))

	nodes, err = deptRepo.GetSubtree(ctx, root.ID, 1)
	if err != nil || len(nodes) != 1 || nodes[0].ID != root.ID {
		return fmt.Errorf("GetSubtree depth=1: want only root, got %d nodes", len(nodes))
	}
	check("GetSubtree depth=1", "only root")

	// 9. RunInTx + reassign
	target := &repository.Department{Name: "Sales", ParentID: &root.ID}
	if err := deptRepo.Create(ctx, target); err != nil {
		return fmt.Errorf("create target: %w", err)
	}

	err = txMgr.RunInTx(ctx, func(ctx context.Context) error {
		locked, err := deptRepo.GetForUpdate(ctx, []int64{child.ID, target.ID})
		if err != nil {
			return err
		}
		if len(locked) != 2 {
			return fmt.Errorf("locked %d depts, want 2", len(locked))
		}
		n, err := empRepo.ReassignEmployees(ctx, child.ID, target.ID)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("reassigned %d emps, want 1", n)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("tx reassign: %w", err)
	}
	emps, err := empRepo.ListByDepartment(ctx, target.ID, "created_at")
	if err != nil || len(emps) != 1 || emps[0].ID != emp.ID {
		return fmt.Errorf("verify reassign: %d emps in target, err=%v", len(emps), err)
	}
	check("RunInTx reassign", "1 emp moved to target")

	// 10. GetForUpdate с дубликатами
	if _, err := deptRepo.GetForUpdate(ctx, []int64{root.ID, root.ID}); err != nil {
		return fmt.Errorf("GetForUpdate dup ids: should dedupe, got %v", err)
	}
	check("GetForUpdate dedupe", "OK")

	// 11. Update: set parent_id = NULL (через Nullable)
	makeRoot := &repository.Nullable[int64]{Set: true, Value: nil}
	if err := deptRepo.Update(ctx, target.ID, nil, makeRoot); err != nil {
		// Sales c parent=root уже существует с уникальным именем,
		// но как root его сделать можно (нет конфликта с другими root'ами).
		return fmt.Errorf("update parent_id=NULL: %w", err)
	}
	gotTarget, err := deptRepo.Get(ctx, target.ID)
	if err != nil || gotTarget.ParentID != nil {
		return fmt.Errorf("after Update: want parent_id=nil, got %v (err=%v)", gotTarget.ParentID, err)
	}
	check("Update parent_id=NULL", "OK")

	// 12. Update: rename
	newName := "Sales-Renamed"
	if err := deptRepo.Update(ctx, target.ID, &newName, nil); err != nil {
		return fmt.Errorf("update name: %w", err)
	}
	gotTarget, _ = deptRepo.Get(ctx, target.ID)
	if gotTarget.Name != newName {
		return fmt.Errorf("after rename: want %q, got %q", newName, gotTarget.Name)
	}
	check("Update name", "OK")

	// 13. Update on missing id → ErrNotFound
	if err := deptRepo.Update(ctx, 99999, &newName, nil); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("Update missing: want ErrNotFound, got %v", err)
	}
	check("Update missing → ErrNotFound", "OK")

	// 14. Delete cascade: удаляем root, дети должны дропнуться вместе с employees
	if err := deptRepo.Delete(ctx, root.ID); err != nil {
		return fmt.Errorf("delete root: %w", err)
	}
	if _, err := deptRepo.Get(ctx, root.ID); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("after delete root: want ErrNotFound, got %v", err)
	}
	if _, err := deptRepo.Get(ctx, child.ID); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("after delete root: child should cascade away, got %v", err)
	}
	check("DELETE cascade", "root + children gone")

	return nil
}

func check(name, detail string) {
	fmt.Printf("  ✓ %-40s %s\n", name, detail)
}

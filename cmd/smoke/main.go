package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"

	"github.com/ilpaka/hitalent/internal/config"
	"github.com/ilpaka/hitalent/internal/repository"
	"github.com/ilpaka/hitalent/internal/service"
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
		Logger: gormlogger.Default.LogMode(gormlogger.Error),
	})
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}

	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))

	if err := truncate(ctx, db); err != nil {
		return err
	}

	deptRepo := repository.NewDepartmentRepository(db)
	empRepo := repository.NewEmployeeRepository(db)
	txMgr := repository.NewTxManager(db)

	fmt.Println("== REPOSITORY LAYER ==")
	if err := smokeRepo(ctx, deptRepo, empRepo, txMgr); err != nil {
		return fmt.Errorf("repo smoke: %w", err)
	}

	if err := truncate(ctx, db); err != nil {
		return err
	}

	deptSvc := service.NewDepartmentService(deptRepo, empRepo, txMgr, logger)
	empSvc := service.NewEmployeeService(deptRepo, empRepo, logger)

	fmt.Println("\n== SERVICE LAYER ==")
	if err := smokeService(ctx, deptSvc, empSvc); err != nil {
		return fmt.Errorf("service smoke: %w", err)
	}

	return nil
}

func truncate(ctx context.Context, db *gorm.DB) error {
	if err := db.WithContext(ctx).Exec(
		"TRUNCATE TABLE employees, departments RESTART IDENTITY CASCADE",
	).Error; err != nil {
		return fmt.Errorf("truncate: %w", err)
	}
	return nil
}

// ----------------------------------------------------------------------------
// REPOSITORY
// ----------------------------------------------------------------------------

func smokeRepo(
	ctx context.Context,
	deptRepo repository.DepartmentRepository,
	empRepo repository.EmployeeRepository,
	txMgr *repository.TxManager,
) error {
	root := &repository.Department{Name: "Company"}
	must(deptRepo.Create(ctx, root))
	check("create root", fmt.Sprintf("id=%d", root.ID))

	child := &repository.Department{Name: "Engineering", ParentID: &root.ID}
	must(deptRepo.Create(ctx, child))
	gchild := &repository.Department{Name: "Backend", ParentID: &child.ID}
	must(deptRepo.Create(ctx, gchild))
	check("create child/gchild", fmt.Sprintf("child=%d gchild=%d", child.ID, gchild.ID))

	dup := &repository.Department{Name: "Company"}
	if err := deptRepo.Create(ctx, dup); !errors.Is(err, repository.ErrConflict) {
		return fmt.Errorf("dup: want ErrConflict, got %v", err)
	}
	check("dup root → ErrConflict", "OK")

	if _, err := deptRepo.Get(ctx, 99999); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("get missing: want ErrNotFound, got %v", err)
	}
	check("Get missing", "ErrNotFound")

	hired := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	emp := &repository.Employee{DepartmentID: child.ID, FullName: "John", Position: "Eng", HiredAt: &hired}
	must(empRepo.Create(ctx, emp))
	check("create employee", fmt.Sprintf("id=%d", emp.ID))

	bad := &repository.Employee{DepartmentID: 99999, FullName: "ghost", Position: "x"}
	if err := empRepo.Create(ctx, bad); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("FK: want ErrInvalidInput, got %v", err)
	}
	check("FK violation → ErrInvalidInput", "OK")

	mustTrue(deptRepo.IsDescendant(ctx, root.ID, gchild.ID))
	mustFalse(deptRepo.IsDescendant(ctx, gchild.ID, root.ID))
	mustTrue(deptRepo.IsDescendant(ctx, root.ID, root.ID))
	check("IsDescendant", "OK")

	mustTrue(deptRepo.HasChildren(ctx, root.ID))
	mustFalse(deptRepo.HasChildren(ctx, gchild.ID))
	check("HasChildren", "OK")

	nodes, err := deptRepo.GetSubtree(ctx, root.ID, 3)
	must(err)
	if len(nodes) != 3 {
		return fmt.Errorf("subtree depth=3: %d nodes", len(nodes))
	}
	check("GetSubtree depth=3", fmt.Sprintf("%d nodes", len(nodes)))

	target := &repository.Department{Name: "Sales", ParentID: &root.ID}
	must(deptRepo.Create(ctx, target))

	must(txMgr.RunInTx(ctx, func(ctx context.Context) error {
		if _, err := deptRepo.GetForUpdate(ctx, []int64{child.ID, target.ID}); err != nil {
			return err
		}
		_, err := empRepo.ReassignEmployees(ctx, child.ID, target.ID)
		return err
	}))
	emps, _ := empRepo.ListByDepartment(ctx, target.ID, "created_at")
	if len(emps) != 1 {
		return fmt.Errorf("reassign: %d emps in target", len(emps))
	}
	check("RunInTx reassign", "1 emp moved")

	return nil
}

// ----------------------------------------------------------------------------
// SERVICE
// ----------------------------------------------------------------------------

func smokeService(ctx context.Context, deptSvc *service.DepartmentService, empSvc *service.EmployeeService) error {
	// 1. Create
	root, err := deptSvc.Create(ctx, "  Company  ", nil) // проверка trim
	must(err)
	if root.Name != "Company" {
		return fmt.Errorf("trim failed: %q", root.Name)
	}
	check("Create + trim", fmt.Sprintf("id=%d name=%q", root.ID, root.Name))

	eng, err := deptSvc.Create(ctx, "Engineering", &root.ID)
	must(err)
	backend, err := deptSvc.Create(ctx, "Backend", &eng.ID)
	must(err)
	frontend, err := deptSvc.Create(ctx, "Frontend", &eng.ID)
	must(err)

	// 2. Validation
	if _, err := deptSvc.Create(ctx, "   ", nil); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("empty after trim: want ErrInvalidInput, got %v", err)
	}
	check("Create empty name → ErrInvalidInput", "OK")

	bigName := repeat("я", 201)
	if _, err := deptSvc.Create(ctx, bigName, nil); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("too long name: want ErrInvalidInput, got %v", err)
	}
	check("Create 201 rune name → ErrInvalidInput", "OK")

	// 3. Create with nonexistent parent
	badParent := int64(99999)
	if _, err := deptSvc.Create(ctx, "Orphan", &badParent); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("bad parent: want ErrInvalidInput, got %v", err)
	}
	check("Create with bad parent → ErrInvalidInput", "OK")

	// 4. Employees
	hired := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	emp, err := empSvc.Create(ctx, backend.ID, "  Alice  ", "  Engineer  ", &hired)
	must(err)
	if emp.FullName != "Alice" || emp.Position != "Engineer" {
		return fmt.Errorf("emp trim failed: %+v", emp)
	}
	check("Employee Create + trim", fmt.Sprintf("id=%d", emp.ID))

	if _, err := empSvc.Create(ctx, 99999, "X", "Y", nil); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("emp in missing dept: want ErrNotFound, got %v", err)
	}
	check("Employee in missing dept → ErrNotFound", "OK")

	// 5. Get tree
	tree, err := deptSvc.Get(ctx, root.ID, 3, true, service.EmployeeSortByCreated)
	must(err)
	if tree.Department.ID != root.ID {
		return fmt.Errorf("tree root mismatch")
	}
	if len(tree.Children) != 1 {
		return fmt.Errorf("expected 1 child (Engineering), got %d", len(tree.Children))
	}
	engNode := tree.Children[0]
	if len(engNode.Children) != 2 {
		return fmt.Errorf("Engineering should have 2 children, got %d", len(engNode.Children))
	}
	// Найдём Backend и убедимся что у него Alice
	var backendNode *service.DepartmentTree
	for _, c := range engNode.Children {
		if c.Department.ID == backend.ID {
			backendNode = c
		}
	}
	if backendNode == nil || len(backendNode.Employees) != 1 || backendNode.Employees[0].FullName != "Alice" {
		return fmt.Errorf("backend.Employees not loaded: %+v", backendNode)
	}
	check("Get tree depth=3 with employees", "root+eng+backend+frontend, Alice loaded")

	// depth=1 → только root
	tree1, err := deptSvc.Get(ctx, root.ID, 1, false, "")
	must(err)
	if len(tree1.Children) != 0 {
		return fmt.Errorf("depth=1: should have no children")
	}
	if tree1.Employees != nil {
		return fmt.Errorf("withEmployees=false: should be nil")
	}
	check("Get depth=1 without employees", "OK")

	// depth clamp (10 → 5)
	if _, err := deptSvc.Get(ctx, root.ID, 100, false, ""); err != nil {
		return fmt.Errorf("depth clamp: %v", err)
	}
	check("Get depth=100 (clamped)", "OK")

	if _, err := deptSvc.Get(ctx, 99999, 1, false, ""); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("get missing: want ErrNotFound, got %v", err)
	}
	check("Get missing → ErrNotFound", "OK")

	// 6. Update — переименование
	rename := "Engineering-Renamed"
	must(deptSvc.Update(ctx, eng.ID, &rename, nil))
	gotEng, _ := deptSvc.Get(ctx, eng.ID, 1, false, "")
	if gotEng.Department.Name != rename {
		return fmt.Errorf("rename failed: %q", gotEng.Department.Name)
	}
	check("Update rename", rename)

	// 7. Update — self-reference → ErrCycle
	selfRef := &repository.Nullable[int64]{Set: true, Value: &eng.ID}
	if err := deptSvc.Update(ctx, eng.ID, nil, selfRef); !errors.Is(err, repository.ErrCycle) {
		return fmt.Errorf("self-ref: want ErrCycle, got %v", err)
	}
	check("Update self-ref → ErrCycle", "OK")

	// 8. Update — переместить eng под backend (cycle) → ErrCycle
	moveToBackend := &repository.Nullable[int64]{Set: true, Value: &backend.ID}
	if err := deptSvc.Update(ctx, eng.ID, nil, moveToBackend); !errors.Is(err, repository.ErrCycle) {
		return fmt.Errorf("cycle move: want ErrCycle, got %v", err)
	}
	check("Update eng → backend (cycle) → ErrCycle", "OK")

	// 9. Update — переместить frontend под root (валидно)
	moveToRoot := &repository.Nullable[int64]{Set: true, Value: &root.ID}
	must(deptSvc.Update(ctx, frontend.ID, nil, moveToRoot))
	gotFrontend, _ := deptSvc.Get(ctx, frontend.ID, 1, false, "")
	if gotFrontend.Department.ParentID == nil || *gotFrontend.Department.ParentID != root.ID {
		return fmt.Errorf("move frontend: parent_id wrong: %v", gotFrontend.Department.ParentID)
	}
	check("Update frontend → root (valid move)", "OK")

	// 10. Update — сделать frontend root'ом
	makeRoot := &repository.Nullable[int64]{Set: true, Value: nil}
	// Frontend имя уникально среди root'ов? Да, у нас только Company root.
	must(deptSvc.Update(ctx, frontend.ID, nil, makeRoot))
	gotFrontend, _ = deptSvc.Get(ctx, frontend.ID, 1, false, "")
	if gotFrontend.Department.ParentID != nil {
		return fmt.Errorf("make root: parent_id should be nil, got %v", *gotFrontend.Department.ParentID)
	}
	check("Update frontend → root (NULL parent)", "OK")

	// 11. Delete reassign — leaf department (backend)
	// Сначала почистим backend.children — у нас их нет, ОК.
	// reassign Alice to eng (root уже не вариант — у root тот же employees? нет, alice в backend)
	// target: eng (Engineering-Renamed)
	must(deptSvc.Delete(ctx, backend.ID, service.DeleteOpts{
		Mode:     service.DeleteReassign,
		TargetID: &eng.ID,
	}))
	emps, err := empSvc.Create(ctx, eng.ID, "Bob", "Lead", nil) // smoke create
	must(err)
	_ = emps
	tree, err = deptSvc.Get(ctx, eng.ID, 1, true, "")
	must(err)
	// Alice + Bob теперь у eng
	if len(tree.Employees) != 2 {
		return fmt.Errorf("after reassign: expected 2 emps in eng, got %d", len(tree.Employees))
	}
	check("Delete reassign (leaf)", "Alice moved to Engineering, +Bob")

	// 12. Delete reassign — у department есть дети → ErrConflict
	// eng сейчас имеет... только сотрудников, без children (frontend ушёл root'ом, backend удалён).
	// Создадим snerd для проверки.
	snerd, _ := deptSvc.Create(ctx, "Snerd", &eng.ID)
	if err := deptSvc.Delete(ctx, eng.ID, service.DeleteOpts{
		Mode:     service.DeleteReassign,
		TargetID: &root.ID,
	}); !errors.Is(err, repository.ErrConflict) {
		return fmt.Errorf("reassign with children: want ErrConflict, got %v", err)
	}
	check("Delete reassign with children → ErrConflict", "OK")

	// 13. Delete reassign — target в subtree → ErrInvalidInput
	if err := deptSvc.Delete(ctx, eng.ID, service.DeleteOpts{
		Mode:     service.DeleteReassign,
		TargetID: &snerd.ID,
	}); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("reassign target in subtree: want ErrInvalidInput, got %v", err)
	}
	check("Delete reassign target in subtree → ErrInvalidInput", "OK")

	// 14. Delete reassign — target == id → ErrInvalidInput
	if err := deptSvc.Delete(ctx, eng.ID, service.DeleteOpts{
		Mode:     service.DeleteReassign,
		TargetID: &eng.ID,
	}); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("reassign to self: want ErrInvalidInput, got %v", err)
	}
	check("Delete reassign target=self → ErrInvalidInput", "OK")

	// 15. Delete reassign — missing target_id → ErrInvalidInput
	if err := deptSvc.Delete(ctx, eng.ID, service.DeleteOpts{
		Mode: service.DeleteReassign,
	}); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("reassign without target: want ErrInvalidInput, got %v", err)
	}
	check("Delete reassign no target → ErrInvalidInput", "OK")

	// 16. Delete cascade — всё поддерево
	must(deptSvc.Delete(ctx, eng.ID, service.DeleteOpts{Mode: service.DeleteCascade}))
	if _, err := deptSvc.Get(ctx, eng.ID, 1, false, ""); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("after cascade: want ErrNotFound, got %v", err)
	}
	if _, err := deptSvc.Get(ctx, snerd.ID, 1, false, ""); !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("after cascade: snerd should be gone")
	}
	check("Delete cascade", "eng + snerd gone")

	// 17. Delete unknown mode → ErrInvalidInput
	if err := deptSvc.Delete(ctx, root.ID, service.DeleteOpts{Mode: "garbage"}); !errors.Is(err, repository.ErrInvalidInput) {
		return fmt.Errorf("bad mode: want ErrInvalidInput, got %v", err)
	}
	check("Delete unknown mode → ErrInvalidInput", "OK")

	return nil
}

// ----------------------------------------------------------------------------
// helpers
// ----------------------------------------------------------------------------

func check(name, detail string) {
	fmt.Printf("  ✓ %-50s %s\n", name, detail)
}

func must(err error) {
	if err != nil {
		log.Fatalf("unexpected: %v", err)
	}
}

func mustTrue(ok bool, err error) {
	must(err)
	if !ok {
		log.Fatalf("expected true, got false")
	}
}

func mustFalse(ok bool, err error) {
	must(err)
	if ok {
		log.Fatalf("expected false, got true")
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}

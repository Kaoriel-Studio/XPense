package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"xpense/internal/models"
)

func TestBudgetsSnapshotAndRemove(t *testing.T) {
	ctx := context.Background()
	core := newStore(t)
	if _, err := core.UpdateSettings(ctx, map[string]string{"currency": "KZT"}); err != nil {
		t.Fatal(err)
	}
	b := NewBudgets(core, filepath.Join(t.TempDir(), "budgets"))
	t.Cleanup(func() { _ = b.Close() })
	fam, err := b.Get(ctx, FamilyKey(7))
	if err != nil {
		t.Fatal(err)
	}
	if st, err := fam.GetSettings(ctx); err != nil || st["currency"] != "KZT" {
		t.Fatalf("new budget did not inherit currency: %v %v", st, err)
	}
	if _, err := fam.CreateIncome(ctx, models.IncomeInput{Title: "общий", Amount: 100, Date: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	backups := t.TempDir()
	for i := 0; i < snapshotsKept+2; i++ {
		if err := b.Snapshot(ctx, backups); err != nil {
			t.Fatal(err)
		}
	}
	dirs, _ := filepath.Glob(filepath.Join(backups, "pre-update-*"))
	if len(dirs) != snapshotsKept {
		t.Fatalf("kept %d snapshots", len(dirs))
	}
	for _, f := range []string{"xpense.db", "budgets/family-7.db"} {
		if _, err := os.Stat(filepath.Join(dirs[len(dirs)-1], f)); err != nil {
			t.Fatalf("snapshot misses %s", f)
		}
	}
	if err := b.Remove(FamilyKey(7)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b.path(FamilyKey(7))); !os.IsNotExist(err) {
		t.Fatal("family budget file left behind")
	}
	if err := b.Remove(""); err == nil {
		t.Fatal("core database removable")
	}
}

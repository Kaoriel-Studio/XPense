package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type Budgets struct {
	Core *Store
	dir  string
	mu   sync.Mutex
	open map[string]*Store
}

func NewBudgets(core *Store, dir string) *Budgets {
	return &Budgets{Core: core, dir: dir, open: map[string]*Store{}}
}

func PersonalKey(u User) string {
	if u.IsAdmin {
		return ""
	}
	return fmt.Sprintf("user-%d", u.ID)
}

func FamilyKey(id int64) string { return fmt.Sprintf("family-%d", id) }

func (b *Budgets) path(key string) string { return filepath.Join(b.dir, key+".db") }

func (b *Budgets) Get(ctx context.Context, key string) (*Store, error) {
	if key == "" {
		return b.Core, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if s, ok := b.open[key]; ok {
		return s, nil
	}
	_, statErr := os.Stat(b.path(key))
	s, err := Open(ctx, b.path(key))
	if err != nil {
		return nil, err
	}
	if errors.Is(statErr, fs.ErrNotExist) {
		if err := b.inheritSettings(ctx, s); err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	b.open[key] = s
	return s, nil
}

func (b *Budgets) Remove(key string) error {
	if key == "" {
		return errors.New("refusing to remove the core database")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if s, ok := b.open[key]; ok {
		delete(b.open, key)
		if err := s.Close(); err != nil {
			return err
		}
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(b.path(key) + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (b *Budgets) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	errs := make([]error, 0, len(b.open))
	for key, s := range b.open {
		errs = append(errs, s.Close())
		delete(b.open, key)
	}
	return errors.Join(errs...)
}

const snapshotsKept = 5

func (b *Budgets) Snapshot(ctx context.Context, dir string) error {
	dest := filepath.Join(dir, "pre-update-"+time.Now().UTC().Format("20060102-150405.000"))
	if err := os.MkdirAll(filepath.Join(dest, "budgets"), 0o700); err != nil {
		return err
	}
	if err := b.Core.vacuumInto(ctx, filepath.Join(dest, "xpense.db")); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(b.dir, "*.db"))
	if err != nil {
		return err
	}
	for _, f := range files {
		key := filepath.Base(f[:len(f)-len(".db")])
		s, err := b.Get(ctx, key)
		if err != nil {
			return err
		}
		if err := s.vacuumInto(ctx, filepath.Join(dest, "budgets", key+".db")); err != nil {
			return err
		}
	}
	old, err := filepath.Glob(filepath.Join(dir, "pre-update-*"))
	if err != nil {
		return err
	}
	slices.Sort(old)
	for _, p := range old[:max(0, len(old)-snapshotsKept)] {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) vacuumInto(ctx context.Context, path string) error {
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	return nil
}

func (s *Store) Archive(ctx context.Context, dir, key string) error {
	dest := filepath.Join(dir, "deleted")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	return s.vacuumInto(ctx, filepath.Join(dest, key+"-"+time.Now().UTC().Format("20060102-150405")+".db"))
}

func (b *Budgets) inheritSettings(ctx context.Context, s *Store) error {
	core, err := b.Core.GetSettings(ctx)
	if err != nil {
		return err
	}
	if c := core["currency"]; c != "" {
		_, err = s.UpdateSettings(ctx, map[string]string{"currency": c})
	}
	return err
}

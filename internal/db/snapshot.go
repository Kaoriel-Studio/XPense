package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const snapshotsKept = 5

func (s *Store) Snapshot(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "pre-update-"+time.Now().UTC().Format("20060102-150405.000")+".db")
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	old, err := filepath.Glob(filepath.Join(dir, "pre-update-*.db"))
	if err != nil {
		return err
	}
	slices.Sort(old)
	for _, p := range old[:max(0, len(old)-snapshotsKept)] {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

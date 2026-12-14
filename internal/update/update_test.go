package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newDir(t *testing.T, status string) Updater {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"in", "out"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if status != "" {
		if err := os.WriteFile(filepath.Join(dir, "out", "status"), []byte(status), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Updater{Dir: dir}
}

func TestStatusDisabledWithoutUpdater(t *testing.T) {
	for _, u := range []Updater{{}, newDir(t, "")} {
		st, err := u.Status()
		if err != nil || st.Enabled {
			t.Fatalf("got %+v, %v", st, err)
		}
	}
}

func TestStatusParsesUpdaterFile(t *testing.T) {
	u := newDir(t, "state=idle\nmessage=ok\nupdated_at=2026-01-02T03:04:05Z\ncurrent=aaa\nlatest=bbb\nlatest_subject=fix: a=b\nbehind=2\nchange=one\nchange=two\n")
	st, err := u.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Enabled || st.Current.SHA != "aaa" || st.Latest.Subject != "fix: a=b" || st.Behind != 2 || len(st.Changes) != 2 {
		t.Fatalf("got %+v", st)
	}
}

func TestStaleUpdateIsReportedFailed(t *testing.T) {
	st, err := newDir(t, "state=updating\nupdated_at=2000-01-01T00:00:00Z\n").Status()
	if err != nil || st.State != StateFailed {
		t.Fatalf("got %+v, %v", st, err)
	}
}

func TestRequestIsSingle(t *testing.T) {
	u := newDir(t, "state=idle\n")
	if err := u.Request(ActionApply); err != nil {
		t.Fatal(err)
	}
	if err := u.Request(ActionCheck); !errors.Is(err, ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}
	got, err := os.ReadFile(u.requestPath())
	if err != nil || string(got) != "apply\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	st, err := u.Status()
	if err != nil || !st.Pending {
		t.Fatalf("got %+v, %v", st, err)
	}
}

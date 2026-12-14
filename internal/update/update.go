package update

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ActionCheck = "check"
	ActionApply = "apply"

	StateIdle     = "idle"
	StateChecking = "checking"
	StateUpdating = "updating"
	StateFailed   = "failed"

	stuckAfter = 45 * time.Minute
)

var ErrBusy = errors.New("update already requested")

type Version struct {
	SHA     string `json:"sha"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

type Status struct {
	Enabled   bool     `json:"enabled"`
	Pending   bool     `json:"pending"`
	State     string   `json:"state"`
	Message   string   `json:"message"`
	CheckedAt string   `json:"checked_at"`
	Current   Version  `json:"current"`
	Latest    Version  `json:"latest"`
	Behind    int      `json:"behind"`
	Changes   []string `json:"changes"`
}

type Updater struct {
	Dir string
}

func (u Updater) requestPath() string { return filepath.Join(u.Dir, "in", "request") }

func (u Updater) Status() (Status, error) {
	st := Status{State: StateIdle, Changes: []string{}}
	if u.Dir == "" {
		return st, nil
	}
	f, err := os.Open(filepath.Join(u.Dir, "out", "status"))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	defer f.Close()

	st.Enabled = true
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, val, _ := strings.Cut(sc.Text(), "=")
		switch key {
		case "state":
			st.State = val
		case "message":
			st.Message = val
		case "updated_at":
			st.CheckedAt = val
		case "current":
			st.Current.SHA = val
		case "current_date":
			st.Current.Date = val
		case "current_subject":
			st.Current.Subject = val
		case "latest":
			st.Latest.SHA = val
		case "latest_date":
			st.Latest.Date = val
		case "latest_subject":
			st.Latest.Subject = val
		case "behind":
			st.Behind, _ = strconv.Atoi(val)
		case "change":
			st.Changes = append(st.Changes, val)
		}
	}
	if err := sc.Err(); err != nil {
		return st, err
	}
	if st.State == StateUpdating || st.State == StateChecking {
		at, err := time.Parse(time.RFC3339, st.CheckedAt)
		if err == nil && time.Since(at) > stuckAfter {
			st.State = StateFailed
			st.Message = "Обновление прервалось. Посмотрите журнал службы xpense-updater на сервере."
		}
	}
	if _, err := os.Lstat(u.requestPath()); err == nil {
		st.Pending = true
	}
	return st, nil
}

func (u Updater) Request(action string) error {
	tmp, err := os.CreateTemp(filepath.Join(u.Dir, "in"), ".request-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(action + "\n")
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), u.requestPath()); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrBusy
		}
		return err
	}
	return nil
}

package db

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"xpense/internal/models"
)

var backupTables = []string{
	"categories",
	"settings",
	"incomes",
	"savings_goals",
	"allocations",
	"savings_transactions",
	"allocation_templates",
	"allocation_template_items",
	"game_ledger",
	"game_inventory",
	"game_equipped",
	"ai_chats",
	"ai_messages",
}

var privateTables = []string{"invites", "family_members", "families", "sessions", "users"}

func (s *Store) Export(ctx context.Context, w io.Writer) error {
	dir, err := os.MkdirTemp("", "xpense-export-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "export.db")
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}
	cp, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	for _, t := range privateTables {
		if _, err := cp.ExecContext(ctx, `DELETE FROM `+t); err != nil {
			cp.Close()
			return err
		}
	}
	_, err = cp.ExecContext(ctx, `UPDATE ai_config SET api_key = ''`)
	if err == nil {
		_, err = cp.ExecContext(ctx, `VACUUM`)
	}
	cp.Close()
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

var sqliteMagic = []byte("SQLite format 3\x00")

func (s *Store) Import(ctx context.Context, r io.Reader) error {
	dir, err := os.MkdirTemp("", "xpense-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "import.db")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	head, err := readHead(path, len(sqliteMagic))
	if err != nil || n < 512 || !bytes.Equal(head, sqliteMagic) {
		return models.Invalid("это не файл базы XPense (нужен .db из «Выгрузить базу»)")
	}

	src, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	var check string
	err = src.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&check)
	var version int
	if err == nil && check == "ok" {
		err = src.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version)
	}
	src.Close()
	if err != nil || check != "ok" {
		return models.Invalid("файл повреждён или это не база XPense")
	}
	if version > len(migrations) {
		return models.Invalid("база из более новой версии XPense — обновите сервер")
	}
	up, err := Open(ctx, path)
	if err != nil {
		return models.Invalid("не удалось обновить схему загруженной базы: %v", err)
	}
	_, err = up.DB.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	if cerr := up.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}

	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS src`, "file:"+path); err != nil {
		return fmt.Errorf("attach: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `DETACH DATABASE src`) }()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	for i := len(backupTables) - 1; i >= 0; i-- {
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+backupTables[i]); err != nil {
			return err
		}
	}
	for _, t := range backupTables {
		cols, err := tableColumns(ctx, tx, t)
		if err != nil {
			return err
		}
		list := strings.Join(cols, ", ")
		if _, err := tx.ExecContext(ctx, `INSERT INTO main.`+t+` (`+list+`) SELECT `+list+` FROM src.`+t); err != nil {
			return fmt.Errorf("copy %s: %w", t, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE main.ai_config SET
		allow_private = CASE WHEN COALESCE((SELECT base_url FROM src.ai_config WHERE id = 1 AND base_url <> ''), base_url) = base_url THEN allow_private ELSE 0 END,
		base_url = COALESCE((SELECT base_url FROM src.ai_config WHERE id = 1 AND base_url <> ''), base_url),
		model = COALESCE((SELECT model FROM src.ai_config WHERE id = 1 AND model <> ''), model),
		system_prompt = COALESCE((SELECT system_prompt FROM src.ai_config WHERE id = 1 AND system_prompt <> ''), system_prompt)
		WHERE id = 1`); err != nil {
		return err
	}
	return tx.Commit()
}

func tableColumns(ctx context.Context, q querier, table string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name FROM pragma_table_info(?, 'main')`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		cols = append(cols, `"`+c+`"`)
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("table %s has no columns", table)
	}
	return cols, rows.Err()
}

func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, n)
	_, err = io.ReadFull(f, head)
	return head, err
}

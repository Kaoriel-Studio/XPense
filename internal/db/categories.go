package db

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"xpense/internal/models"
)

func isUniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func (s *Store) ListCategories(ctx context.Context) ([]models.Category, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, icon, color, created_at FROM categories ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Category{}
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon, &c.Color, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCategory(ctx context.Context, id int64) (models.Category, error) {
	var c models.Category
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, icon, color, created_at FROM categories WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Icon, &c.Color, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, models.ErrNotFound
	}
	return c, err
}

func (s *Store) CreateCategory(ctx context.Context, in models.CategoryInput) (models.Category, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO categories (name, icon, color) VALUES (?, ?, ?)`, in.Name, in.Icon, in.Color)
	if isUniqueErr(err) {
		return models.Category{}, models.Conflict("категория «%s» уже существует", in.Name)
	}
	if err != nil {
		return models.Category{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetCategory(ctx, id)
}

func (s *Store) UpdateCategory(ctx context.Context, id int64, in models.CategoryInput) (models.Category, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE categories SET name = ?, icon = ?, color = ? WHERE id = ?`, in.Name, in.Icon, in.Color, id)
	if isUniqueErr(err) {
		return models.Category{}, models.Conflict("категория «%s» уже существует", in.Name)
	}
	if err != nil {
		return models.Category{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Category{}, models.ErrNotFound
	}
	return s.GetCategory(ctx, id)
}

func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.ErrNotFound
	}
	return nil
}

func exists(ctx context.Context, q querier, table string, id int64) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id = ?`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

var allowedSettings = map[string]func(string) bool{
	"currency": func(v string) bool {
		if len(v) != 3 {
			return false
		}
		for _, r := range v {
			if r < 'A' || r > 'Z' {
				return false
			}
		}
		return true
	},
	"xp_unit": func(v string) bool {
		if v == "" {
			return true
		}
		n, err := strconv.ParseInt(v, 10, 64)
		return err == nil && n >= 1 && n <= 1_000_000 && strconv.FormatInt(n, 10) == v
	},
}

func (s *Store) GetSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) UpdateSettings(ctx context.Context, in map[string]string) (map[string]string, error) {
	for k, v := range in {
		check, ok := allowedSettings[k]
		if !ok {
			return nil, models.Invalid("неизвестная настройка %q", k)
		}
		if !check(v) {
			return nil, models.Invalid("недопустимое значение для %q", k)
		}
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		for k, v := range in {
			if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetSettings(ctx)
}

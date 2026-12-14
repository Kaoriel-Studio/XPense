package db

import (
	"context"
	"database/sql"

	"xpense/internal/models"
)

func (s *Store) ListTemplates(ctx context.Context) ([]models.Template, error) {
	out := []models.Template{}
	index := map[int64]int{}
	err := eachRow(ctx, s.DB, `SELECT id, name, created_at FROM allocation_templates ORDER BY name COLLATE NOCASE`, func(rows *sql.Rows) error {
		var t models.Template
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt); err != nil {
			return err
		}
		t.Items = []models.TemplateItem{}
		index[t.ID] = len(out)
		out = append(out, t)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = eachRow(ctx, s.DB, `SELECT id, template_id, kind, title, amount, category_id, savings_goal_id, group_name, fill_rest
		FROM allocation_template_items ORDER BY template_id, position, id`, func(rows *sql.Rows) error {
		var it models.TemplateItem
		var tid int64
		var cat, goal sql.NullInt64
		if err := rows.Scan(&it.ID, &tid, &it.Kind, &it.Title, &it.Amount, &cat, &goal, &it.GroupName, &it.FillRest); err != nil {
			return err
		}
		it.CategoryID, it.SavingsGoalID = nullInt(cat), nullInt(goal)
		if i, ok := index[tid]; ok {
			out[i].Items = append(out[i].Items, it)
			out[i].Total += it.Amount
		}
		return nil
	})
	return out, err
}

func (s *Store) GetTemplate(ctx context.Context, id int64) (models.Template, error) {
	all, err := s.ListTemplates(ctx)
	if err != nil {
		return models.Template{}, err
	}
	for _, t := range all {
		if t.ID == id {
			return t, nil
		}
	}
	return models.Template{}, models.ErrNotFound
}

func writeTemplateItems(ctx context.Context, tx *sql.Tx, templateID int64, items []models.TemplateItemInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM allocation_template_items WHERE template_id = ?`, templateID); err != nil {
		return err
	}
	for pos, it := range items {
		if it.CategoryID != nil {
			if ok, err := exists(ctx, tx, "categories", *it.CategoryID); err != nil {
				return err
			} else if !ok {
				return models.Invalid("пункт %d: категория не существует", pos+1)
			}
		}
		if it.SavingsGoalID != nil {
			if ok, err := exists(ctx, tx, "savings_goals", *it.SavingsGoalID); err != nil {
				return err
			} else if !ok {
				return models.Invalid("пункт %d: цель накоплений не существует", pos+1)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO allocation_template_items
			(template_id, position, kind, title, amount, category_id, savings_goal_id, group_name, fill_rest) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			templateID, pos, it.Kind, it.Title, it.Amount, it.CategoryID, it.SavingsGoalID, it.GroupName, it.FillRest); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateTemplate(ctx context.Context, in models.TemplateInput) (models.Template, error) {
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO allocation_templates (name) VALUES (?)`, in.Name)
		if isUniqueErr(err) {
			return models.Conflict("шаблон «%s» уже существует", in.Name)
		}
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return writeTemplateItems(ctx, tx, id, in.Items)
	})
	if err != nil {
		return models.Template{}, err
	}
	return s.GetTemplate(ctx, id)
}

func (s *Store) UpdateTemplate(ctx context.Context, id int64, in models.TemplateInput) (models.Template, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE allocation_templates SET name = ? WHERE id = ?`, in.Name, id)
		if isUniqueErr(err) {
			return models.Conflict("шаблон «%s» уже существует", in.Name)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return models.ErrNotFound
		}
		return writeTemplateItems(ctx, tx, id, in.Items)
	})
	if err != nil {
		return models.Template{}, err
	}
	return s.GetTemplate(ctx, id)
}

func (s *Store) DeleteTemplate(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM allocation_templates WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (s *Store) ApplyTemplate(ctx context.Context, templateID, incomeID int64) ([]models.Allocation, error) {
	t, err := s.GetTemplate(ctx, templateID)
	if err != nil {
		return nil, err
	}
	inc, err := s.GetIncome(ctx, incomeID)
	if err != nil {
		return nil, err
	}
	var fixed int64
	for _, it := range t.Items {
		if !it.FillRest {
			fixed += it.Amount
		}
	}
	var items []models.AllocationInput
	for _, it := range t.Items {
		amount := it.Amount
		if it.FillRest {
			amount = inc.Remaining - fixed
		}
		if amount <= 0 {
			continue
		}
		in := models.AllocationInput{Kind: it.Kind, Title: it.Title, Amount: amount, CategoryID: it.CategoryID, SavingsGoalID: it.SavingsGoalID, GroupName: it.GroupName}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		items = append(items, in)
	}
	if len(items) == 0 {
		return nil, models.Invalid("в шаблоне нет строк с суммой")
	}
	return s.CreateAllocations(ctx, incomeID, items)
}

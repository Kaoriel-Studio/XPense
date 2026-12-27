package db

import (
	"context"
	"database/sql"
	"fmt"
)

var migrations = []string{
	`
CREATE TABLE categories (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
	icon       TEXT NOT NULL DEFAULT 'coins',
	color      TEXT NOT NULL DEFAULT '#94a3b8',
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE incomes (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	title      TEXT NOT NULL,
	amount     INTEGER NOT NULL CHECK (amount > 0),
	date       TEXT NOT NULL,
	note       TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_incomes_date ON incomes(date);

CREATE TABLE savings_goals (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	icon       TEXT NOT NULL DEFAULT 'archive',
	color      TEXT NOT NULL DEFAULT '#818cf8',
	target     INTEGER NOT NULL DEFAULT 0 CHECK (target >= 0),
	note       TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE allocations (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	income_id       INTEGER NOT NULL REFERENCES incomes(id) ON DELETE CASCADE,
	kind            TEXT NOT NULL CHECK (kind IN ('expense','savings')),
	title           TEXT NOT NULL,
	amount          INTEGER NOT NULL CHECK (amount > 0),
	category_id     INTEGER REFERENCES categories(id) ON DELETE SET NULL,
	savings_goal_id INTEGER REFERENCES savings_goals(id) ON DELETE SET NULL,
	note            TEXT NOT NULL DEFAULT '',
	created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_allocations_income ON allocations(income_id);
CREATE INDEX idx_allocations_category ON allocations(category_id);

CREATE TABLE savings_transactions (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	goal_id       INTEGER NOT NULL REFERENCES savings_goals(id) ON DELETE CASCADE,
	kind          TEXT NOT NULL CHECK (kind IN ('deposit','withdrawal')),
	amount        INTEGER NOT NULL CHECK (amount > 0),
	date          TEXT NOT NULL,
	note          TEXT NOT NULL DEFAULT '',
	allocation_id INTEGER UNIQUE REFERENCES allocations(id) ON DELETE CASCADE,
	created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_savings_tx_goal ON savings_transactions(goal_id);
CREATE INDEX idx_savings_tx_date ON savings_transactions(date);

CREATE TABLE allocation_templates (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE allocation_template_items (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	template_id     INTEGER NOT NULL REFERENCES allocation_templates(id) ON DELETE CASCADE,
	position        INTEGER NOT NULL DEFAULT 0,
	kind            TEXT NOT NULL CHECK (kind IN ('expense','savings')),
	title           TEXT NOT NULL DEFAULT '',
	amount          INTEGER NOT NULL DEFAULT 0 CHECK (amount >= 0),
	category_id     INTEGER REFERENCES categories(id) ON DELETE SET NULL,
	savings_goal_id INTEGER REFERENCES savings_goals(id) ON DELETE CASCADE
);
CREATE INDEX idx_template_items_template ON allocation_template_items(template_id);

CREATE TABLE settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

INSERT INTO categories (name, icon, color) VALUES
	('Housing',      'home',          '#f59e0b'),
	('Bills',        'zap',           '#facc15'),
	('Loans',        'credit-card',   '#f97316'),
	('Family',       'heart',         '#f472b6'),
	('Groceries',    'potion',        '#4ade80'),
	('Transport',    'car',           '#38bdf8'),
	('Lifestyle',    'gamepad',       '#c084fc'),
	('Dining',       'mug',           '#fb7185'),
	('Health',       'shield',        '#2dd4bf'),
	('Shopping',     'shopping-cart', '#a78bfa'),
	('Other',        'coins',         '#94a3b8');

INSERT INTO settings (key, value) VALUES ('currency', 'USD');
`,
	`
UPDATE OR IGNORE categories SET name = 'Жильё'           WHERE name = 'Housing';
UPDATE OR IGNORE categories SET name = 'Счета'           WHERE name = 'Bills';
UPDATE OR IGNORE categories SET name = 'Кредиты'         WHERE name = 'Loans';
UPDATE OR IGNORE categories SET name = 'Семья'           WHERE name = 'Family';
UPDATE OR IGNORE categories SET name = 'Продукты'        WHERE name = 'Groceries';
UPDATE OR IGNORE categories SET name = 'Транспорт'       WHERE name = 'Transport';
UPDATE OR IGNORE categories SET name = 'Развлечения'     WHERE name = 'Lifestyle';
UPDATE OR IGNORE categories SET name = 'Кафе и рестораны' WHERE name = 'Dining';
UPDATE OR IGNORE categories SET name = 'Здоровье'        WHERE name = 'Health';
UPDATE OR IGNORE categories SET name = 'Покупки'         WHERE name = 'Shopping';
UPDATE OR IGNORE categories SET name = 'Прочее'          WHERE name = 'Other';
UPDATE allocations SET title = 'В накопления: ' || substr(title, 13) WHERE title LIKE 'To Savings: %';
UPDATE savings_transactions SET note = 'В накопления: ' || substr(note, 13) WHERE note LIKE 'To Savings: %';
`,
	`
ALTER TABLE allocations ADD COLUMN paid INTEGER NOT NULL DEFAULT 1 CHECK (paid IN (0, 1));
ALTER TABLE allocations ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
ALTER TABLE allocation_template_items ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
INSERT OR IGNORE INTO categories (name, icon, color) VALUES
	('Подарки',  'gift',     '#fb7185'),
	('Питомцы',  'dog',      '#a3e635'),
	('Подписки', 'sparkles', '#60a5fa');
`,
	`
ALTER TABLE savings_goals ADD COLUMN kind TEXT NOT NULL DEFAULT 'long' CHECK (kind IN ('long', 'short'));
ALTER TABLE savings_goals ADD COLUMN due_date TEXT NOT NULL DEFAULT '';
ALTER TABLE savings_goals ADD COLUMN archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1));
`,
	`
CREATE TABLE users (
	id          INTEGER PRIMARY KEY,
	phone       TEXT NOT NULL UNIQUE,
	totp_secret TEXT NOT NULL,
	last_step   INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE TABLE sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
ALTER TABLE allocation_template_items ADD COLUMN fill_rest INTEGER NOT NULL DEFAULT 0 CHECK (fill_rest IN (0, 1));

CREATE TABLE game_ledger (
	id         INTEGER PRIMARY KEY,
	amount     INTEGER NOT NULL,
	reason     TEXT NOT NULL,
	ref_key    TEXT UNIQUE,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE TABLE game_inventory (
	item_id     TEXT PRIMARY KEY,
	count       INTEGER NOT NULL DEFAULT 1 CHECK (count > 0),
	acquired_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE TABLE game_equipped (
	slot    TEXT PRIMARY KEY,
	item_id TEXT NOT NULL
);

CREATE TABLE ai_config (
	id            INTEGER PRIMARY KEY CHECK (id = 1),
	base_url      TEXT NOT NULL DEFAULT '',
	api_key       TEXT NOT NULL DEFAULT '',
	model         TEXT NOT NULL DEFAULT '',
	system_prompt TEXT NOT NULL DEFAULT ''
);
INSERT INTO ai_config (id) VALUES (1);
CREATE TABLE ai_messages (
	id           INTEGER PRIMARY KEY,
	role         TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
	content      TEXT NOT NULL DEFAULT '',
	tool_calls   TEXT NOT NULL DEFAULT '',
	tool_call_id TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
`,
	`
ALTER TABLE users ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1));
UPDATE users SET is_admin = 1 WHERE id = (SELECT MIN(id) FROM users);
CREATE TABLE families (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE TABLE family_members (
	user_id   INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	family_id INTEGER NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	role      TEXT NOT NULL CHECK (role IN ('owner', 'member')),
	joined_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_family_members_family ON family_members(family_id);
CREATE TABLE invites (
	token_hash TEXT PRIMARY KEY,
	kind       TEXT NOT NULL CHECK (kind IN ('register', 'family', 'reset')),
	family_id  INTEGER REFERENCES families(id) ON DELETE CASCADE,
	user_id    INTEGER REFERENCES users(id) ON DELETE CASCADE,
	created_by INTEGER REFERENCES users(id) ON DELETE CASCADE,
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
ALTER TABLE ai_messages ADD COLUMN author TEXT NOT NULL DEFAULT '';
ALTER TABLE ai_config ADD COLUMN allow_private INTEGER NOT NULL DEFAULT 0 CHECK (allow_private IN (0, 1));
UPDATE ai_config SET allow_private = 1 WHERE base_url <> '';
`,
	`
ALTER TABLE users ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';
`,
	`
ALTER TABLE savings_transactions ADD COLUMN is_transfer INTEGER NOT NULL DEFAULT 0 CHECK (is_transfer IN (0, 1));
ALTER TABLE savings_transactions ADD COLUMN peer_id INTEGER REFERENCES savings_transactions(id) ON DELETE SET NULL;
CREATE INDEX idx_savings_tx_peer ON savings_transactions(peer_id);
`,
	`
CREATE TABLE ai_chats (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	title      TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
	updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
INSERT INTO ai_chats (id, title, created_at, updated_at)
SELECT 1, 'Прежний чат', MIN(created_at), MAX(created_at) FROM ai_messages HAVING COUNT(*) > 0;
ALTER TABLE ai_messages ADD COLUMN chat_id INTEGER REFERENCES ai_chats(id) ON DELETE CASCADE;
UPDATE ai_messages SET chat_id = 1;
CREATE INDEX idx_ai_messages_chat ON ai_messages(chat_id);
`,
	`
ALTER TABLE ai_messages ADD COLUMN reasoning TEXT NOT NULL DEFAULT '';
`,
	`
ALTER TABLE incomes ADD COLUMN topup INTEGER NOT NULL DEFAULT 0 CHECK (topup >= 0);
ALTER TABLE savings_transactions ADD COLUMN income_id INTEGER REFERENCES incomes(id) ON DELETE CASCADE;
CREATE INDEX idx_savings_tx_income ON savings_transactions(income_id);
`,
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	)`); err != nil {
		return err
	}
	var current int
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&current); err != nil {
		return err
	}
	for i := current; i < len(migrations); i++ {
		version := i + 1
		err := s.withTx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES (?)`, version)
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %d: %w", version, err)
		}
	}
	return nil
}

package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"xpense/internal/auth"
	"xpense/internal/models"
)

const SessionTTL = 30 * 24 * time.Hour

type User struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	IsAdmin      bool   `json:"is_admin"`
	CreatedAt    string `json:"created_at"`
	HasPassword  bool   `json:"has_password"`
	HasTOTP      bool   `json:"has_totp"`
	Secret       string `json:"-"`
	LastStep     int64  `json:"-"`
	PasswordHash string `json:"-"`
}

func (u User) Active() bool {
	return u.HasPassword || u.HasTOTP
}

const userCols = `u.id, u.name, u.phone, u.is_admin, u.created_at, u.totp_secret, u.last_step, u.password_hash`

const hasLogin = `(totp_secret <> '' OR password_hash <> '')`

func scanUser(row interface{ Scan(...any) error }, extra ...any) (User, error) {
	var u User
	err := row.Scan(append([]any{&u.ID, &u.Name, &u.Phone, &u.IsAdmin, &u.CreatedAt, &u.Secret, &u.LastStep, &u.PasswordHash}, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return u, models.ErrNotFound
	}
	u.HasPassword, u.HasTOTP = u.PasswordHash != "", u.Secret != ""
	return u, err
}

func CleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", models.Invalid("укажите имя")
	}
	if len([]rune(name)) > 40 {
		return "", models.Invalid("имя длиннее 40 символов")
	}
	return name, nil
}

func (s *Store) AdminReady(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_admin = 1 AND `+hasLogin).Scan(&n)
	return n > 0, err
}

func (s *Store) Admin(ctx context.Context) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.is_admin = 1`))
}

func (s *Store) User(ctx context.Context, id int64) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = ?`, id))
}

func (s *Store) UserByPhone(ctx context.Context, phone string) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.phone = ?`, phone))
}

func phoneTaken(ctx context.Context, tx *sql.Tx, phone string, except int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE phone = ? AND id <> ?`, phone, except).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return models.Conflict("этот номер уже зарегистрирован — войдите")
	}
	return nil
}

type Enrollment struct {
	Name         string
	Phone        string
	Secret       string
	Step         int64
	PasswordHash string
	Invite       string
	AsAdmin      bool
}

func (s *Store) Enroll(ctx context.Context, e Enrollment, now time.Time) (User, error) {
	var userID int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var inv Invite
		if e.AsAdmin {
			var adminID sql.NullInt64
			var ready int
			if err := tx.QueryRowContext(ctx, `SELECT MAX(id), COUNT(CASE WHEN `+hasLogin+` THEN 1 END) FROM users WHERE is_admin = 1`).Scan(&adminID, &ready); err != nil {
				return err
			}
			if ready > 0 {
				return models.Conflict("аккаунт администратора уже создан — войдите")
			}
			if adminID.Valid {
				inv = Invite{Kind: InviteReset, UserID: adminID.Int64}
			} else {
				inv = Invite{Kind: InviteRegister}
			}
		} else {
			var err error
			if inv, err = inviteTx(ctx, tx, e.Invite, now); err != nil {
				return err
			}
		}

		if inv.Kind == InviteReset {
			userID = inv.UserID
			if err := phoneTaken(ctx, tx, e.Phone, userID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE users SET phone = ?, totp_secret = ?, last_step = ?, password_hash = ?, name = CASE WHEN ? <> '' THEN ? ELSE name END WHERE id = ?`,
				e.Phone, e.Secret, e.Step, e.PasswordHash, e.Name, e.Name, userID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
				return err
			}
		} else {
			if err := phoneTaken(ctx, tx, e.Phone, 0); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO users (name, phone, totp_secret, last_step, password_hash, is_admin) VALUES (?, ?, ?, ?, ?, ?)`,
				e.Name, e.Phone, e.Secret, e.Step, e.PasswordHash, e.AsAdmin)
			if err != nil {
				return err
			}
			if userID, err = res.LastInsertId(); err != nil {
				return err
			}
			if inv.Kind == InviteFamily {
				if err := joinTx(ctx, tx, userID, inv.FamilyID, roleMember); err != nil {
					return err
				}
			}
		}
		if inv.hash != "" && inv.Kind != InviteFamily {
			_, err := tx.ExecContext(ctx, `DELETE FROM invites WHERE token_hash = ?`, inv.hash)
			return err
		}
		return nil
	})
	if err != nil {
		return User{}, err
	}
	return s.User(ctx, userID)
}

func (s *Store) SetName(ctx context.Context, userID int64, name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE users SET name = ? WHERE id = ?`, name, userID)
	return err
}

func (s *Store) UseStep(ctx context.Context, userID, step int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET last_step = ? WHERE id = ? AND last_step < ?`, step, userID, step)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) SetPassword(ctx context.Context, userID int64, hash, keepToken string) error {
	return s.changeLogin(ctx, userID, keepToken, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID)
}

func (s *Store) SetTOTP(ctx context.Context, userID int64, secret string, step int64, keepToken string) error {
	return s.changeLogin(ctx, userID, keepToken, `UPDATE users SET totp_secret = ?, last_step = ? WHERE id = ?`, secret, step, userID)
}

func (s *Store) DisableTOTP(ctx context.Context, userID int64, keepToken string) error {
	return s.changeLogin(ctx, userID, keepToken, `UPDATE users SET totp_secret = '', last_step = 0 WHERE id = ? AND password_hash <> ''`, userID)
}

func (s *Store) changeLogin(ctx context.Context, userID int64, keepToken, query string, args ...any) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return models.ErrNotFound
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, auth.HashToken(keepToken))
		return err
	})
}

func (s *Store) CreateSession(ctx context.Context, userID int64, now time.Time) (string, time.Time, error) {
	token := auth.NewToken()
	exp := now.Add(SessionTTL).UTC()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		auth.HashToken(token), userID, exp.Format(time.RFC3339))
	if err != nil {
		return "", time.Time{}, err
	}
	stamp := now.UTC().Format(time.RFC3339)
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, stamp); err != nil {
		return "", time.Time{}, err
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM invites WHERE expires_at < ?`, stamp)
	return token, exp, err
}

func (s *Store) SessionUser(ctx context.Context, token string, now time.Time) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND `+hasLogin, auth.HashToken(token), now.UTC().Format(time.RFC3339)))
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, auth.HashToken(token))
	return err
}

func (s *Store) ResetLogin(ctx context.Context, userID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE users SET totp_secret = '', last_step = 0, password_hash = '' WHERE id = ?`, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return models.ErrNotFound
		}
		return nil
	})
}

func (s *Store) ResetAuth(ctx context.Context) error {
	admin, err := s.Admin(ctx)
	if errors.Is(err, models.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.ResetLogin(ctx, admin.ID)
}

type UserRow struct {
	User
	FamilyName string `json:"family_name"`
	Active     bool   `json:"active"`
}

func (s *Store) Users(ctx context.Context) ([]UserRow, error) {
	out := []UserRow{}
	err := eachRow(ctx, s.DB, `SELECT `+userCols+`, COALESCE(f.name, '') FROM users u
		LEFT JOIN family_members m ON m.user_id = u.id LEFT JOIN families f ON f.id = m.family_id
		ORDER BY u.is_admin DESC, u.id`, func(rows *sql.Rows) error {
		var r UserRow
		u, err := scanUser(rows, &r.FamilyName)
		if err != nil {
			return err
		}
		r.User, r.Active = u, u.Active()
		out = append(out, r)
		return nil
	})
	return out, err
}

func (s *Store) DeleteUser(ctx context.Context, userID int64) (dissolved int64, err error) {
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		var admin bool
		if err := tx.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, userID).Scan(&admin); errors.Is(err, sql.ErrNoRows) {
			return models.ErrNotFound
		} else if err != nil {
			return err
		}
		if admin {
			return models.Invalid("администратора удалить нельзя")
		}
		if dissolved, err = leaveTx(ctx, tx, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
		return err
	})
	return dissolved, err
}

package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"xpense/internal/auth"
	"xpense/internal/models"
)

const SessionTTL = 30 * 24 * time.Hour

type User struct {
	ID       int64
	Phone    string
	Secret   string
	LastStep int64
}

func (s *Store) HasUser(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n > 0, err
}

func (s *Store) CreateUser(ctx context.Context, phone, secret string, step int64) (User, error) {
	var u User
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return models.Conflict("аккаунт уже создан — войдите")
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO users (phone, totp_secret, last_step) VALUES (?, ?, ?)`, phone, secret, step)
		if err != nil {
			return err
		}
		u.ID, _ = res.LastInsertId()
		u.Phone, u.Secret, u.LastStep = phone, secret, step
		return nil
	})
	return u, err
}

func (s *Store) UserByPhone(ctx context.Context, phone string) (User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx, `SELECT id, phone, totp_secret, last_step FROM users WHERE phone = ?`, phone).
		Scan(&u.ID, &u.Phone, &u.Secret, &u.LastStep)
	if errors.Is(err, sql.ErrNoRows) {
		return u, models.ErrNotFound
	}
	return u, err
}

func (s *Store) UseStep(ctx context.Context, userID, step int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET last_step = ? WHERE id = ? AND last_step < ?`, step, userID, step)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) CreateSession(ctx context.Context, userID int64, now time.Time) (string, time.Time, error) {
	token := auth.NewToken()
	exp := now.Add(SessionTTL).UTC()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		auth.HashToken(token), userID, exp.Format(time.RFC3339))
	if err != nil {
		return "", time.Time{}, err
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, now.UTC().Format(time.RFC3339))
	return token, exp, err
}

func (s *Store) SessionUser(ctx context.Context, token string, now time.Time) (string, error) {
	var phone string
	err := s.DB.QueryRowContext(ctx, `SELECT u.phone FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, auth.HashToken(token), now.UTC().Format(time.RFC3339)).Scan(&phone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", models.ErrNotFound
	}
	return phone, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, auth.HashToken(token))
	return err
}

func (s *Store) ResetAuth(ctx context.Context) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM users`)
		return err
	})
}

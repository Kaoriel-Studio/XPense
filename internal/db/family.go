package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"xpense/internal/auth"
	"xpense/internal/models"
)

const (
	InviteRegister = "register"
	InviteFamily   = "family"
	InviteReset    = "reset"

	roleOwner  = "owner"
	roleMember = "member"

	InviteTTL = 7 * 24 * time.Hour
	ResetTTL  = 48 * time.Hour
)

type Invite struct {
	Kind       string `json:"kind"`
	FamilyID   int64  `json:"-"`
	FamilyName string `json:"family_name"`
	UserID     int64  `json:"-"`
	UserName   string `json:"user_name"`
	InvitedBy  string `json:"invited_by"`
	ExpiresAt  string `json:"expires_at"`
	hash       string
}

type Member struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
	JoinedAt string `json:"joined_at"`
}

type Family struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Members []Member `json:"members"`
}

var errBadInvite = models.Invalid("приглашение недействительно или устарело — попросите новую ссылку")

func inviteTx(ctx context.Context, q querier, token string, now time.Time) (Invite, error) {
	if token == "" {
		return Invite{}, errBadInvite
	}
	inv := Invite{hash: auth.HashToken(token)}
	var family, user sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT i.kind, i.family_id, COALESCE(f.name, ''), i.user_id, COALESCE(u.name, ''), COALESCE(c.name, ''), i.expires_at
		FROM invites i
		LEFT JOIN families f ON f.id = i.family_id
		LEFT JOIN users u ON u.id = i.user_id
		LEFT JOIN users c ON c.id = i.created_by
		WHERE i.token_hash = ? AND i.expires_at > ?`, inv.hash, now.UTC().Format(time.RFC3339)).
		Scan(&inv.Kind, &family, &inv.FamilyName, &user, &inv.UserName, &inv.InvitedBy, &inv.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return inv, errBadInvite
	}
	inv.FamilyID, inv.UserID = family.Int64, user.Int64
	return inv, err
}

func (s *Store) Invite(ctx context.Context, token string, now time.Time) (Invite, error) {
	return inviteTx(ctx, s.DB, token, now)
}

func (s *Store) createInvite(ctx context.Context, q querier, inv Invite, createdBy int64, ttl time.Duration, now time.Time) (string, string, error) {
	token := auth.NewToken()
	exp := now.Add(ttl).UTC().Format(time.RFC3339)
	_, err := q.ExecContext(ctx, `INSERT INTO invites (token_hash, kind, family_id, user_id, created_by, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		auth.HashToken(token), inv.Kind, nullID(inv.FamilyID), nullID(inv.UserID), createdBy, exp)
	return token, exp, err
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (s *Store) CreateRegisterInvite(ctx context.Context, by int64, now time.Time) (string, string, error) {
	return s.createInvite(ctx, s.DB, Invite{Kind: InviteRegister}, by, InviteTTL, now)
}

func (s *Store) CreateResetInvite(ctx context.Context, by, userID int64, now time.Time) (string, string, error) {
	var token, exp string
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM invites WHERE kind = 'reset' AND user_id = ?`, userID); err != nil {
			return err
		}
		var err error
		token, exp, err = s.createInvite(ctx, tx, Invite{Kind: InviteReset, UserID: userID}, by, ResetTTL, now)
		return err
	})
	return token, exp, err
}

func (s *Store) CreateFamilyInvite(ctx context.Context, userID int64, now time.Time) (string, string, error) {
	var token, exp string
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		famID, _, err := membershipTx(ctx, tx, userID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM invites WHERE kind = 'family' AND family_id = ?`, famID); err != nil {
			return err
		}
		token, exp, err = s.createInvite(ctx, tx, Invite{Kind: InviteFamily, FamilyID: famID}, userID, InviteTTL, now)
		return err
	})
	return token, exp, err
}

func (s *Store) RevokeFamilyInvites(ctx context.Context, userID int64) error {
	famID, _, err := membershipTx(ctx, s.DB, userID)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM invites WHERE kind = 'family' AND family_id = ?`, famID)
	return err
}

func membershipTx(ctx context.Context, q querier, userID int64) (int64, string, error) {
	var famID int64
	var role string
	err := q.QueryRowContext(ctx, `SELECT family_id, role FROM family_members WHERE user_id = ?`, userID).Scan(&famID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", models.Invalid("вы не состоите в семье")
	}
	return famID, role, err
}

func (s *Store) FamilyID(ctx context.Context, userID int64) (int64, error) {
	id, _, err := membershipTx(ctx, s.DB, userID)
	return id, err
}

func (s *Store) FamilyOf(ctx context.Context, userID int64) (*Family, error) {
	famID, role, err := membershipTx(ctx, s.DB, userID)
	var verr *models.ValidationError
	if errors.As(err, &verr) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := &Family{ID: famID, Role: role, Members: []Member{}}
	if err := s.DB.QueryRowContext(ctx, `SELECT name FROM families WHERE id = ?`, famID).Scan(&f.Name); err != nil {
		return nil, err
	}
	err = eachRow(ctx, s.DB, `SELECT u.id, u.name, u.phone, m.role, m.joined_at FROM family_members m JOIN users u ON u.id = m.user_id
		WHERE m.family_id = ? ORDER BY m.role = 'owner' DESC, m.joined_at, u.id`, func(rows *sql.Rows) error {
		var m Member
		if err := rows.Scan(&m.ID, &m.Name, &m.Phone, &m.Role, &m.JoinedAt); err != nil {
			return err
		}
		f.Members = append(f.Members, m)
		return nil
	}, famID)
	return f, err
}

func joinTx(ctx context.Context, tx *sql.Tx, userID, famID int64, role string) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM family_members WHERE user_id = ?`, userID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return models.Conflict("вы уже состоите в семье — сначала выйдите из неё")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO family_members (user_id, family_id, role) VALUES (?, ?, ?)`, userID, famID, role)
	return err
}

func (s *Store) CreateFamily(ctx context.Context, userID int64, name string) error {
	name, err := cleanFamilyName(name)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO families (name) VALUES (?)`, name)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		return joinTx(ctx, tx, userID, id, roleOwner)
	})
}

func cleanFamilyName(name string) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", models.Invalid("укажите название семьи")
	}
	return name, nil
}

func (s *Store) RenameFamily(ctx context.Context, userID int64, name string) error {
	name, err := cleanFamilyName(name)
	if err != nil {
		return err
	}
	famID, role, err := membershipTx(ctx, s.DB, userID)
	if err != nil {
		return err
	}
	if role != roleOwner {
		return models.Invalid("переименовать семью может только её создатель")
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE families SET name = ? WHERE id = ?`, name, famID)
	return err
}

func (s *Store) JoinFamily(ctx context.Context, userID int64, token string, now time.Time) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		inv, err := inviteTx(ctx, tx, token, now)
		if err != nil {
			return err
		}
		if inv.Kind != InviteFamily {
			return errBadInvite
		}
		return joinTx(ctx, tx, userID, inv.FamilyID, roleMember)
	})
}

func leaveTx(ctx context.Context, tx *sql.Tx, userID int64) (int64, error) {
	var famID int64
	var role string
	err := tx.QueryRowContext(ctx, `SELECT family_id, role FROM family_members WHERE user_id = ?`, userID).Scan(&famID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM family_members WHERE user_id = ?`, userID); err != nil {
		return 0, err
	}
	var heir sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT user_id FROM family_members WHERE family_id = ? ORDER BY joined_at, user_id LIMIT 1`, famID).Scan(&heir); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if !heir.Valid {
		_, err := tx.ExecContext(ctx, `DELETE FROM families WHERE id = ?`, famID)
		return famID, err
	}
	if role == roleOwner {
		_, err := tx.ExecContext(ctx, `UPDATE family_members SET role = 'owner' WHERE user_id = ?`, heir.Int64)
		return 0, err
	}
	return 0, nil
}

func (s *Store) LeaveFamily(ctx context.Context, userID int64) (dissolved int64, err error) {
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, _, err := membershipTx(ctx, tx, userID); err != nil {
			return err
		}
		dissolved, err = leaveTx(ctx, tx, userID)
		return err
	})
	return dissolved, err
}

func (s *Store) RemoveMember(ctx context.Context, ownerID, memberID int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		famID, role, err := membershipTx(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		if role != roleOwner {
			return models.Invalid("исключать участников может только создатель семьи")
		}
		if memberID == ownerID {
			return models.Invalid("чтобы уйти самому, нажмите «Выйти из семьи»")
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM family_members WHERE user_id = ? AND family_id = ?`, memberID, famID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return models.ErrNotFound
		}
		return nil
	})
}

func (s *Store) DissolveFamily(ctx context.Context, ownerID int64) (int64, error) {
	var famID int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var role string
		var err error
		famID, role, err = membershipTx(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		if role != roleOwner {
			return models.Invalid("удалить семью может только её создатель")
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM families WHERE id = ?`, famID)
		return err
	})
	return famID, err
}

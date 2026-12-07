package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
)

// Member is someone who signs in to the admin panel with a name of their
// own, next to the owner.
type Member struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
	TwoFactor   bool       `json:"twoFactor"`
	Disabled    bool       `json:"disabled"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	LastLoginAt *time.Time `json:"lastLoginAt"`

	Password   string   `json:"-"` // hash
	TOTPSecret string   `json:"-"`
	Recovery   []string `json:"-"` // hashes of the unused recovery codes
}

// ErrTaken means another member has the user name.
var ErrTaken = errors.New("this user name is taken")

const memberCols = `id, username, name, role, password, totp_secret, totp_on, recovery, disabled, created_at, updated_at, last_login_at`

func scanMember(row interface{ Scan(...any) error }) (Member, error) {
	var m Member
	var on, disabled int
	var recovery string
	var created, updated int64
	var login sql.NullInt64
	err := row.Scan(&m.ID, &m.Username, &m.Name, &m.Role, &m.Password, &m.TOTPSecret, &on, &recovery, &disabled, &created, &updated, &login)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, err
	}
	m.TwoFactor, m.Disabled = on == 1, disabled == 1
	m.CreatedAt, m.UpdatedAt, m.LastLoginAt = fromMS(created), fromMS(updated), fromNullMS(login)
	_ = json.Unmarshal([]byte(recovery), &m.Recovery)
	return m, nil
}

// CreateMember adds a member. Password is the hash.
func (s *Store) CreateMember(ctx context.Context, m Member) (Member, error) {
	now := ms(s.Now())
	m.ID = "mem_" + ids.New()
	_, err := s.db.ExecContext(ctx, `INSERT INTO members(id, username, name, role, password, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Username, m.Name, m.Role, m.Password, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return Member{}, ErrTaken
		}
		return Member{}, err
	}
	return s.GetMember(ctx, m.ID)
}

// GetMember loads a member by ID.
func (s *Store) GetMember(ctx context.Context, id string) (Member, error) {
	return scanMember(s.db.QueryRowContext(ctx, `SELECT `+memberCols+` FROM members WHERE id = ?`, id))
}

// MemberByUsername loads a member by user name.
func (s *Store) MemberByUsername(ctx context.Context, username string) (Member, error) {
	return scanMember(s.db.QueryRowContext(ctx, `SELECT `+memberCols+` FROM members WHERE username = ?`, username))
}

// ListMembers returns every member, by user name.
func (s *Store) ListMembers(ctx context.Context) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+memberCols+` FROM members ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMember stores the changeable fields of m: name, role, password, the
// two-step settings and whether it is disabled.
func (s *Store) SaveMember(ctx context.Context, m Member) (Member, error) {
	if m.Recovery == nil {
		m.Recovery = []string{}
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE members SET name = ?, role = ?, password = ?, totp_secret = ?, totp_on = ?, recovery = ?, disabled = ?, updated_at = ? WHERE id = ?`,
		m.Name, m.Role, m.Password, m.TOTPSecret, boolInt(m.TwoFactor), mustJSON(m.Recovery), boolInt(m.Disabled), ms(s.Now()), m.ID)
	if err != nil {
		return Member{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Member{}, ErrNotFound
	}
	return s.GetMember(ctx, m.ID)
}

// TouchMemberLogin records a sign-in.
func (s *Store) TouchMemberLogin(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE members SET last_login_at = ? WHERE id = ?`, ms(s.Now()), id)
	return err
}

// DeleteMember removes a member and ends their sessions.
func (s *Store) DeleteMember(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM members WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE member_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// AuditEntry is one line of the activity log.
type AuditEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"` // owner, token, or a member's ID
	Name   string    `json:"name"`  // who that was, as shown
	Action string    `json:"action"`
	App    string    `json:"app"`
	Target string    `json:"target"`
	Detail string    `json:"detail"`
	IP     string    `json:"ip"`
}

// AddAudit appends an entry to the activity log.
func (s *Store) AddAudit(ctx context.Context, e AuditEntry) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log(at, actor, name, action, app_id, target, detail, ip) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		ms(s.Now()), e.Actor, clipRunes(e.Name, 100), clipRunes(e.Action, 100), e.App, clipRunes(e.Target, 200), clipRunes(e.Detail, 200), clipRunes(e.IP, 64))
	return err
}

// clipRunes shortens s to n characters without cutting one in half.
func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// AuditFilter narrows the activity log.
type AuditFilter struct {
	Actor  string
	App    string
	Limit  int
	Cursor int64 // entries older than this ID
}

// ListAudit returns the activity log, newest first, and the cursor of the
// next page (0 at the end).
func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEntry, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q := `SELECT id, at, actor, name, action, app_id, target, detail, ip FROM audit_log WHERE 1 = 1`
	var args []any
	if f.Actor != "" {
		q += ` AND actor = ?`
		args = append(args, f.Actor)
	}
	if f.App != "" {
		q += ` AND app_id = ?`
		args = append(args, f.App)
	}
	if f.Cursor > 0 {
		q += ` AND id < ?`
		args = append(args, f.Cursor)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, f.Limit+1)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var at int64
		if err := rows.Scan(&e.ID, &at, &e.Actor, &e.Name, &e.Action, &e.App, &e.Target, &e.Detail, &e.IP); err != nil {
			return nil, 0, err
		}
		e.At = fromMS(at)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) > f.Limit {
		out = out[:f.Limit]
		next = out[len(out)-1].ID
	}
	return out, next, nil
}

// PurgeAudit deletes log entries from before t.
func (s *Store) PurgeAudit(ctx context.Context, before time.Time) (int64, error) {
	if before.IsZero() {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM audit_log WHERE at < ?`, ms(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

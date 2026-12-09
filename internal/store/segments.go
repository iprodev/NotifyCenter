package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
)

// ---------------------------------------------------------------------------
// Segments

const segmentCols = `id, app_id, name, rules, created_at, updated_at`

func scanSegment(row interface{ Scan(...any) error }) (model.Segment, error) {
	var g model.Segment
	var rules string
	var created, updated int64
	if err := row.Scan(&g.ID, &g.App, &g.Name, &rules, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return g, ErrNotFound
		}
		return g, err
	}
	_ = json.Unmarshal([]byte(rules), &g.Rules)
	g.CreatedAt, g.UpdatedAt = fromMS(created), fromMS(updated)
	return g, nil
}

// CreateSegment saves a segment.
func (s *Store) CreateSegment(ctx context.Context, in model.SegmentInput) (model.Segment, error) {
	id := "seg_" + ids.New()
	now := ms(s.Now())
	_, err := s.db.ExecContext(ctx, `INSERT INTO segments(`+segmentCols+`) VALUES(?, ?, ?, ?, ?, ?)`,
		id, in.App, in.Name, mustJSON(in.Rules), now, now)
	if err != nil {
		if isForeignKey(err) {
			return model.Segment{}, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "app does not exist"}}}
		}
		return model.Segment{}, err
	}
	return s.GetSegment(ctx, id)
}

// GetSegment loads a segment.
func (s *Store) GetSegment(ctx context.Context, id string) (model.Segment, error) {
	return scanSegment(s.db.QueryRowContext(ctx, `SELECT `+segmentCols+` FROM segments WHERE id = ?`, id))
}

// ListSegments lists the segments of an app, or of every app.
func (s *Store) ListSegments(ctx context.Context, app string) ([]model.Segment, error) {
	q, args := `SELECT `+segmentCols+` FROM segments ORDER BY name COLLATE NOCASE`, []any{}
	if app != "" {
		q, args = `SELECT `+segmentCols+` FROM segments WHERE app_id = ? ORDER BY name COLLATE NOCASE`, []any{app}
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Segment{}
	for rows.Next() {
		g, err := scanSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// UpdateSegment changes a segment's name and rules.
func (s *Store) UpdateSegment(ctx context.Context, id string, in model.SegmentInput) (model.Segment, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE segments SET name = ?, rules = ?, updated_at = ? WHERE id = ?`,
		in.Name, mustJSON(in.Rules), ms(s.Now()), id)
	if err != nil {
		return model.Segment{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Segment{}, ErrNotFound
	}
	return s.GetSegment(ctx, id)
}

// DeleteSegment deletes a segment. Notifications sent to it keep their users.
func (s *Store) DeleteSegment(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM segments WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Automations

const automationCols = `a.id, a.app_id, a.name, a.enabled, a.trigger, a.delay_minutes, a.unless_event, a.cooldown_days,
  a.template, a.sent, a.last_sent_at, a.created_at, a.updated_at,
  (SELECT COUNT(*) FROM automation_jobs j WHERE j.automation_id = a.id), a.steps, a.unless_filter`

// unlessFilter is how the cancelling event of an automation is matched,
// besides its name.
type unlessFilter struct {
	Match string         `json:"match,omitempty"`
	Props map[string]any `json:"props,omitempty"`
}

func unlessJSON(in model.AutomationInput) string {
	if in.UnlessMatch == "" && len(in.UnlessProps) == 0 {
		return ""
	}
	return mustJSON(unlessFilter{Match: in.UnlessMatch, Props: in.UnlessProps})
}

func scanAutomation(row interface{ Scan(...any) error }) (model.Automation, error) {
	var a model.Automation
	var trigger, template, steps, unless string
	var enabled int
	var last sql.NullInt64
	var created, updated int64
	if err := row.Scan(&a.ID, &a.App, &a.Name, &enabled, &trigger, &a.DelayMinutes, &a.Unless, &a.CooldownDays,
		&template, &a.Sent, &last, &created, &updated, &a.Pending, &steps, &unless); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return a, ErrNotFound
		}
		return a, err
	}
	a.Enabled = enabled == 1
	_ = json.Unmarshal([]byte(trigger), &a.Trigger)
	_ = json.Unmarshal([]byte(template), &a.Notification)
	_ = json.Unmarshal([]byte(steps), &a.Steps)
	if unless != "" {
		var f unlessFilter
		if json.Unmarshal([]byte(unless), &f) == nil {
			a.UnlessMatch, a.UnlessProps = f.Match, f.Props
		}
	}
	if a.Steps == nil {
		a.Steps = []model.AutomationStep{}
	}
	a.LastSentAt = fromNullMS(last)
	a.CreatedAt, a.UpdatedAt = fromMS(created), fromMS(updated)
	return a, nil
}

// CreateAutomation saves an automation.
func (s *Store) CreateAutomation(ctx context.Context, in model.AutomationInput) (model.Automation, error) {
	id := "aut_" + ids.New()
	now := ms(s.Now())
	_, err := s.db.ExecContext(ctx, `INSERT INTO automations(id, app_id, name, enabled, trigger, delay_minutes, unless_event,
  unless_filter, cooldown_days, template, steps, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.App, in.Name, boolInt(*in.Enabled), mustJSON(in.Trigger), in.DelayMinutes, in.Unless, unlessJSON(in), *in.CooldownDays,
		mustJSON(templateOf(in.Notification)), stepsJSON(in.Steps), now, now)
	if err != nil {
		if isForeignKey(err) {
			return model.Automation{}, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "app does not exist"}}}
		}
		return model.Automation{}, err
	}
	return s.GetAutomation(ctx, id)
}

func stepsJSON(steps []model.AutomationStep) string {
	out := make([]model.AutomationStep, len(steps))
	for i, st := range steps {
		out[i] = model.AutomationStep{DelayMinutes: st.DelayMinutes, Notification: templateOf(st.Notification)}
	}
	return mustJSON(out)
}

// templateOf keeps what is sent, without the app and schedule.
func templateOf(n model.NotificationInput) model.NotificationInput {
	n.App, n.Target, n.StartsAt, n.EndsAt, n.Draft = "", model.Target{}, nil, nil, false
	return n
}

// GetAutomation loads an automation.
func (s *Store) GetAutomation(ctx context.Context, id string) (model.Automation, error) {
	return scanAutomation(s.db.QueryRowContext(ctx, `SELECT `+automationCols+` FROM automations a WHERE a.id = ?`, id))
}

// ListAutomations lists the automations of an app, or of every app, or
// only the enabled ones.
func (s *Store) ListAutomations(ctx context.Context, app string, enabledOnly bool) ([]model.Automation, error) {
	q := `SELECT ` + automationCols + ` FROM automations a WHERE (? = '' OR a.app_id = ?) AND (? = 0 OR a.enabled = 1) ORDER BY a.name COLLATE NOCASE`
	rows, err := s.db.QueryContext(ctx, q, app, app, boolInt(enabledOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Automation{}
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateAutomation replaces an automation's settings. Turning it off drops
// its waiting sends.
func (s *Store) UpdateAutomation(ctx context.Context, id string, in model.AutomationInput) (model.Automation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Automation{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE automations SET name = ?, enabled = ?, trigger = ?, delay_minutes = ?, unless_event = ?,
  unless_filter = ?, cooldown_days = ?, template = ?, steps = ?, updated_at = ? WHERE id = ?`,
		in.Name, boolInt(*in.Enabled), mustJSON(in.Trigger), in.DelayMinutes, in.Unless, unlessJSON(in), *in.CooldownDays,
		mustJSON(templateOf(in.Notification)), stepsJSON(in.Steps), ms(s.Now()), id)
	if err != nil {
		return model.Automation{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Automation{}, ErrNotFound
	}
	if !*in.Enabled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM automation_jobs WHERE automation_id = ?`, id); err != nil {
			return model.Automation{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return model.Automation{}, err
	}
	return s.GetAutomation(ctx, id)
}

// DeleteAutomation deletes an automation with its waiting sends.
func (s *Store) DeleteAutomation(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM automations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AutomationJob is a send waiting for its time.
type AutomationJob struct {
	Automation string
	User       string
	TriggerAt  time.Time
	// Step is 0 for the automation's first notification, 1 for its first
	// follow-up and so on.
	Step int
}

// QueueAutomation schedules a send of automation to user at due. A user
// has at most one waiting send per automation; the first one stays.
func (s *Store) QueueAutomation(ctx context.Context, automation, user string, triggerAt, due time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO automation_jobs(automation_id, user_id, trigger_at, due_at) VALUES(?, ?, ?, ?)
ON CONFLICT(automation_id, user_id) DO NOTHING`, automation, user, ms(triggerAt), ms(due))
	return err
}

// DueAutomationJobs returns sends whose time has come.
func (s *Store) DueAutomationJobs(ctx context.Context, limit int) ([]AutomationJob, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT automation_id, user_id, trigger_at, step FROM automation_jobs INDEXED BY idx_automation_jobs_due
WHERE due_at <= ? ORDER BY due_at LIMIT ?`, ms(s.Now()), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutomationJob
	for rows.Next() {
		var j AutomationJob
		var at int64
		if err := rows.Scan(&j.Automation, &j.User, &at, &j.Step); err != nil {
			return nil, err
		}
		j.TriggerAt = fromMS(at)
		out = append(out, j)
	}
	return out, rows.Err()
}

// LastAutomationSends returns when each of users last got automation.
func (s *Store) LastAutomationSends(ctx context.Context, automation string, users []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	for start := 0; start < len(users); start += 500 {
		chunk := users[start:min(len(users), start+500)]
		args := []any{automation}
		q := `SELECT user_id, sent_at FROM automation_sends WHERE automation_id = ? AND user_id IN (`
		for i, u := range chunk {
			if i > 0 {
				q += ","
			}
			q += "?"
			args = append(args, u)
		}
		rows, err := s.db.QueryContext(ctx, q+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var u string
			var at int64
			if err := rows.Scan(&u, &at); err != nil {
				rows.Close()
				return nil, err
			}
			out[u] = fromMS(at)
		}
		rows.Close()
	}
	return out, nil
}

// AutomatedSince counts, per user, the automations of app that sent them a
// notification since a time.
func (s *Store) AutomatedSince(ctx context.Context, app string, users []string, since time.Time) (map[string]int, error) {
	out := map[string]int{}
	for len(users) > 0 {
		chunk := users[:min(len(users), 500)]
		users = users[len(chunk):]
		args := []any{app, ms(since)}
		for _, u := range chunk {
			args = append(args, u)
		}
		rows, err := s.db.QueryContext(ctx, `
SELECT s.user_id, COUNT(*) FROM automation_sends s JOIN automations a ON a.id = s.automation_id
WHERE a.app_id = ? AND s.sent_at >= ? AND s.user_id IN (`+placeholders(len(chunk))+`) GROUP BY s.user_id`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var u string
			var n int
			if err := rows.Scan(&u, &n); err != nil {
				rows.Close()
				return nil, err
			}
			out[u] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// FinishAutomationJobs removes handled sends, records who got the
// notification, and counts it on the automation. When the automation has
// a follow-up, nextStep > 0, the users who got this one wait for it until
// nextDue instead.
func (s *Store) FinishAutomationJobs(ctx context.Context, automation string, handled, sent []string, nextStep int, nextDue time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := ms(s.Now())
	for _, u := range handled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM automation_jobs WHERE automation_id = ? AND user_id = ?`, automation, u); err != nil {
			return err
		}
	}
	if nextStep > 0 {
		for _, u := range sent {
			if _, err := tx.ExecContext(ctx, `INSERT INTO automation_jobs(automation_id, user_id, trigger_at, due_at, step)
SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM automation_jobs WHERE automation_id = ? AND user_id = ?)`,
				automation, u, now, ms(nextDue), nextStep, automation, u); err != nil {
				return err
			}
		}
	}
	for _, u := range sent {
		if _, err := tx.ExecContext(ctx, `INSERT INTO automation_sends(automation_id, user_id, sent_at) VALUES(?, ?, ?)
ON CONFLICT(automation_id, user_id) DO UPDATE SET sent_at = excluded.sent_at`, automation, u, now); err != nil {
			return err
		}
	}
	if len(sent) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE automations SET sent = sent + ?, last_sent_at = ? WHERE id = ?`, len(sent), now, automation); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Funnels

const funnelCols = `id, app_id, name, steps, created_at, updated_at`

func scanFunnel(row interface{ Scan(...any) error }) (model.Funnel, error) {
	var f model.Funnel
	var steps string
	var created, updated int64
	if err := row.Scan(&f.ID, &f.App, &f.Name, &steps, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return f, ErrNotFound
		}
		return f, err
	}
	if json.Unmarshal([]byte(steps), &f.Steps) != nil || f.Steps == nil {
		f.Steps = []model.FunnelStep{}
	}
	f.CreatedAt, f.UpdatedAt = fromMS(created), fromMS(updated)
	return f, nil
}

// CreateFunnel saves a funnel.
func (s *Store) CreateFunnel(ctx context.Context, in model.FunnelInput) (model.Funnel, error) {
	id := "fun_" + ids.New()
	now := ms(s.Now())
	_, err := s.db.ExecContext(ctx, `INSERT INTO funnels(`+funnelCols+`) VALUES(?, ?, ?, ?, ?, ?)`,
		id, in.App, in.Name, mustJSON(in.Steps), now, now)
	if err != nil {
		if isForeignKey(err) {
			return model.Funnel{}, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "app does not exist"}}}
		}
		return model.Funnel{}, err
	}
	return s.GetFunnel(ctx, id)
}

// GetFunnel loads a funnel.
func (s *Store) GetFunnel(ctx context.Context, id string) (model.Funnel, error) {
	return scanFunnel(s.db.QueryRowContext(ctx, `SELECT `+funnelCols+` FROM funnels WHERE id = ?`, id))
}

// ListFunnels lists the funnels of an app.
func (s *Store) ListFunnels(ctx context.Context, app string) ([]model.Funnel, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+funnelCols+` FROM funnels WHERE app_id = ? ORDER BY name COLLATE NOCASE`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Funnel{}
	for rows.Next() {
		f, err := scanFunnel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// UpdateFunnel changes a funnel's name and steps.
func (s *Store) UpdateFunnel(ctx context.Context, id string, in model.FunnelInput) (model.Funnel, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE funnels SET name = ?, steps = ?, updated_at = ? WHERE id = ?`,
		in.Name, mustJSON(in.Steps), ms(s.Now()), id)
	if err != nil {
		return model.Funnel{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Funnel{}, ErrNotFound
	}
	return s.GetFunnel(ctx, id)
}

// DeleteFunnel deletes a funnel.
func (s *Store) DeleteFunnel(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM funnels WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

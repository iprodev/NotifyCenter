package analytics

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"

	"github.com/iprodev/notifycenter/internal/model"
)

// Two SQL functions for the statistics queries:
//
//	nc_prop(props, key)  the text form of one property of an event (see
//	                     model.PropText), or NULL when it has none
//	nc_num(text)         the number text holds, or NULL when it holds none
//
// They are in Go so that filters compare exactly as model.PropsMatch does.
func init() {
	if err := sqlite.RegisterDeterministicScalarFunction("nc_prop", 2, sqlProp); err != nil {
		panic(err)
	}
	if err := sqlite.RegisterDeterministicScalarFunction("nc_num", 1, sqlNum); err != nil {
		panic(err)
	}
}

func sqlText(v driver.Value) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

func sqlProp(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	raw, key := sqlText(args[0]), sqlText(args[1])
	if raw == "" || key == "" || (!strings.Contains(raw, key) && !strings.Contains(raw, `\`)) {
		return nil, nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &obj) != nil {
		return nil, nil
	}
	v, ok := obj[key]
	if !ok {
		return nil, nil
	}
	var x any
	if json.Unmarshal(v, &x) != nil {
		return nil, nil
	}
	if t, ok := model.PropText(x); ok {
		return t, nil
	}
	return nil, nil
}

func sqlNum(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	switch x := args[0].(type) {
	case int64:
		return float64(x), nil
	case float64:
		return x, nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(sqlText(args[0])), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, nil
	}
	return f, nil
}

// eventWhere is the SQL condition on hits that picks the events of f, with
// its arguments. It goes after "kind = 1 AND".
func eventWhere(f model.EventFilter) (string, []any) {
	var b strings.Builder
	var args []any
	if f.Match == "prefix" {
		b.WriteString(`name >= ? AND name < ?`)
		args = append(args, f.Event, f.Event+"\U0010FFFF")
	} else {
		b.WriteString(`name = ?`)
		args = append(args, f.Event)
	}
	for _, k := range model.SortedKeys(f.Props) {
		t, _ := model.PropText(f.Props[k])
		b.WriteString(` AND nc_prop(props, ?) = ?`)
		args = append(args, k, t)
	}
	return b.String(), args
}

// PropRow is one value of a property in a breakdown: how often the events
// with it happened, by how many visitors, and their amounts.
type PropRow struct {
	// Value is nil for the events without the property.
	Value    *string `json:"value"`
	Hits     int     `json:"hits"`
	Visitors int     `json:"visitors"`
	Amount   float64 `json:"amount"`
	// Daily is Hits for each of the breakdown's days.
	Daily []int `json:"daily"`
}

// Breakdown is an event over a period: in total and per value of one of
// its properties.
type Breakdown struct {
	Event string            `json:"event"`
	Match string            `json:"match,omitempty"`
	By    string            `json:"by,omitempty"`
	Where map[string]string `json:"where,omitempty"`
	From  string            `json:"from"`
	To    string            `json:"to"`
	Days  []string          `json:"days"`
	Total PropRow           `json:"total"`
	Rows  []PropRow         `json:"rows"`
	// More counts the values left out of Rows.
	More int `json:"more"`
}

// MaxBreakdownRows is how many values a breakdown lists at most.
const MaxBreakdownRows = 200

// EventBreakdown counts the events of f between from and to (UTC days,
// inclusive), in total and, when by is set, per value of the property by:
// the limit most common values, with the events that lack it as a row
// whose value is nil.
func (s *Store) EventBreakdown(ctx context.Context, app string, f model.EventFilter, by string, from, to time.Time, limit int) (Breakdown, error) {
	from, to = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour)
	res := Breakdown{Event: f.Event, By: by, From: dayOf(from), To: dayOf(to), Rows: []PropRow{}}
	if f.Match == "prefix" {
		res.Match = "prefix"
	}
	if len(f.Props) > 0 {
		res.Where = map[string]string{}
		for k, v := range f.Props {
			res.Where[k], _ = model.PropText(v)
		}
	}
	first := from.Unix() / 86400
	for d := from; !d.After(to); d = d.Add(24 * time.Hour) {
		res.Days = append(res.Days, dayOf(d))
	}
	if limit <= 0 || limit > MaxBreakdownRows {
		limit = 20
	}
	cond, cargs := eventWhere(f)
	where := `FROM hits INDEXED BY hits_event WHERE app_id = ? AND kind = 1 AND ` + cond + ` AND ts >= ? AND ts < ?`
	args := append(append([]any{app}, cargs...), ms(from), ms(to.Add(24*time.Hour)))
	value := `NULL`
	var vargs []any
	if by != "" {
		value = `nc_prop(props, ?)`
		vargs = []any{by}
	}

	// Hits and amounts per value and day.
	rows, err := s.db.QueryContext(ctx, `SELECT `+value+` AS v, ts / 86400000 AS d, COUNT(*), COALESCE(SUM(value), 0) `+where+` GROUP BY v, d`,
		append(append([]any{}, vargs...), args...)...)
	if err != nil {
		return res, err
	}
	type acc struct {
		row   PropRow
		value *string
	}
	byValue := map[string]*acc{}
	key := func(v *string) string {
		if v == nil {
			return "\x00"
		}
		return "=" + *v
	}
	res.Total.Daily = make([]int, len(res.Days))
	for rows.Next() {
		var v *string
		var day int64
		var hits int
		var amount float64
		if err := rows.Scan(&v, &day, &hits, &amount); err != nil {
			rows.Close()
			return res, err
		}
		i := int(day - first)
		if i < 0 || i >= len(res.Days) {
			continue
		}
		res.Total.Hits += hits
		res.Total.Amount += amount
		res.Total.Daily[i] += hits
		if by == "" {
			continue
		}
		a := byValue[key(v)]
		if a == nil {
			a = &acc{value: v, row: PropRow{Value: v, Daily: make([]int, len(res.Days))}}
			byValue[key(v)] = a
		}
		a.row.Hits += hits
		a.row.Amount += amount
		a.row.Daily[i] += hits
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	res.Total.Amount = round2(res.Total.Amount)
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT visitor) `+where, args...).Scan(&res.Total.Visitors); err != nil {
		return res, err
	}
	if by == "" || len(byValue) == 0 {
		return res, nil
	}

	list := make([]*acc, 0, len(byValue))
	for _, a := range byValue {
		list = append(list, a)
	}
	// The most common first; on a tie, values before the events without one.
	slices.SortFunc(list, func(a, b *acc) int {
		if a.row.Hits != b.row.Hits {
			return b.row.Hits - a.row.Hits
		}
		if (a.value == nil) != (b.value == nil) {
			if a.value == nil {
				return 1
			}
			return -1
		}
		return strings.Compare(key(a.value), key(b.value))
	})
	if len(list) > limit {
		res.More = len(list) - limit
		list = list[:limit]
	}
	// Visitors per value, for the values listed.
	vrows, err := s.db.QueryContext(ctx, `SELECT `+value+` AS v, COUNT(DISTINCT visitor) `+where+` GROUP BY v`,
		append(append([]any{}, vargs...), args...)...)
	if err != nil {
		return res, err
	}
	defer vrows.Close()
	for vrows.Next() {
		var v *string
		var n int
		if err := vrows.Scan(&v, &n); err != nil {
			return res, err
		}
		if a := byValue[key(v)]; a != nil {
			a.row.Visitors = n
		}
	}
	if err := vrows.Err(); err != nil {
		return res, err
	}
	for _, a := range list {
		a.row.Amount = round2(a.row.Amount)
		res.Rows = append(res.Rows, a.row)
	}
	return res, nil
}

// PropKey is a property seen on an event: on how many of them, with how
// many values, and the most common ones.
type PropKey struct {
	Key    string   `json:"key"`
	Events int      `json:"events"`
	Values int      `json:"values"`
	Top    []string `json:"top"`
}

// Bounds of EventPropKeys.
const (
	propKeysSample    = 20000
	propKeysMax       = 50
	propValuesTracked = 1000
)

// EventPropKeys lists the properties of the events called event between
// from and to, read from up to the 20,000 newest of them. sampled is how
// many events were read.
func (s *Store) EventPropKeys(ctx context.Context, app, event string, from, to time.Time) (keys []PropKey, sampled int, err error) {
	from, to = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour)
	rows, err := s.db.QueryContext(ctx, `SELECT props FROM hits INDEXED BY hits_event
WHERE app_id = ? AND kind = 1 AND name = ? AND ts >= ? AND ts < ? AND props <> '' ORDER BY ts DESC LIMIT ?`,
		app, event, ms(from), ms(to.Add(24*time.Hour)), propKeysSample)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	type stat struct {
		events int
		values map[string]int
		more   bool
	}
	seen := map[string]*stat{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		sampled++
		var obj map[string]any
		if json.Unmarshal([]byte(raw), &obj) != nil {
			continue
		}
		for k, v := range obj {
			t, ok := model.PropText(v)
			if !ok {
				continue
			}
			st := seen[k]
			if st == nil {
				if len(seen) >= 4*propKeysMax {
					continue
				}
				st = &stat{values: map[string]int{}}
				seen[k] = st
			}
			st.events++
			if _, ok := st.values[t]; ok || len(st.values) < propValuesTracked {
				st.values[t]++
			} else {
				st.more = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	keys = []PropKey{}
	for k, st := range seen {
		pk := PropKey{Key: k, Events: st.events, Values: len(st.values)}
		if st.more {
			pk.Values = -1
		}
		top := make([]string, 0, len(st.values))
		for v := range st.values {
			top = append(top, v)
		}
		slices.SortFunc(top, func(a, b string) int {
			if st.values[a] != st.values[b] {
				return st.values[b] - st.values[a]
			}
			return strings.Compare(a, b)
		})
		if len(top) > 5 {
			top = top[:5]
		}
		pk.Top = top
		keys = append(keys, pk)
	}
	slices.SortFunc(keys, func(a, b PropKey) int {
		if a.Events != b.Events {
			return b.Events - a.Events
		}
		return strings.Compare(a.Key, b.Key)
	})
	if len(keys) > propKeysMax {
		keys = keys[:propKeysMax]
	}
	return keys, sampled, nil
}

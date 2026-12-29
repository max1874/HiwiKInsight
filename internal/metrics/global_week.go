package metrics

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/RedHiwiK/HiwiKInsight/internal/tz"
)

var ErrIncompleteComparison = errors.New("raw events for the partial comparison day have expired. Choose a shorter range or end it before today")

func init() {
	const coverage = " Raw event expiry makes paywall_users and errors null for affected apps. A partial-day comparison requires all raw events for that day."
	defs = append(defs, Def{"global_activity", "Production activity across all apps for an inclusive date range in the reporting time zone, compared with the immediately preceding window of equal length. Both windows include full days unless the selected range ends today, in which case both final days stop at the current local time. Per-app totals use the same definitions as today. Daily counts deduplicate active installations within each app and day. Cumulative counts deduplicate them within each app from the start of its window." + coverage, globalActivity})
	defs = append(defs, Def{"global_week", "Production activity across all apps over seven local calendar days through now, compared with the preceding seven days ending at the same local time. Per-app totals use the same definitions as today. Daily active users count distinct installations per app and day. Cumulative active users count each installation once per app from the start of its seven-day window through each day." + coverage, globalWeek})
}

func globalWeek(ctx context.Context, db *sql.DB, p Params) ([]Table, error) {
	t := now().In(tz.Location())
	start := time.Date(t.Year(), t.Month(), t.Day()-6, 12, 0, 0, 0, tz.Location())
	p.From, p.To = start.Format(time.DateOnly), t.Format(time.DateOnly)
	return activityRange(ctx, db, p, t)
}

func globalActivity(ctx context.Context, db *sql.DB, p Params) ([]Table, error) {
	return activityRange(ctx, db, p, now().In(tz.Location()))
}

// Some reporting zones advance the clock at midnight. Keep calendar arithmetic
// away from that gap and use the first valid instant for a missing midnight.
func activityDayStart(day time.Time) time.Time {
	start := tz.StartOfDay(day)
	if start.Day() != day.Day() {
		_, start = start.ZoneBounds()
	}
	return start
}

// A cutoff inside a skipped hour includes everything before the jump. Date
// can normalize a missing local time to either side of the transition.
func activityCutoff(day, clock time.Time) int64 {
	at := time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), clock.Second(), clock.Nanosecond(), tz.Location())
	if at.Hour() == clock.Hour() && at.Minute() == clock.Minute() {
		return at.UnixMilli() + 1
	}
	before, after := at.ZoneBounds()
	if at.Day() != day.Day() || at.Format("15:04") < clock.Format("15:04") {
		return after.UnixMilli()
	}
	return before.UnixMilli()
}

func activityRange(ctx context.Context, db *sql.DB, p Params, t time.Time) ([]Table, error) {
	start, startErr := tz.ParseDay(p.From)
	end, endErr := tz.ParseDay(p.To)
	if startErr != nil || endErr != nil || p.From > p.To || p.To > t.Format(time.DateOnly) {
		return nil, errors.New("expected calendar dates with from <= to <= today")
	}
	start, end = start.Add(12*time.Hour), end.Add(12*time.Hour)
	if start.Format(time.DateOnly) != p.From || end.Format(time.DateOnly) != p.To {
		return nil, errors.New("date does not exist in the reporting time zone")
	}
	days := dayDiff(p.From, p.To) + 1
	prevStart := start.AddDate(0, 0, -days)
	prevEnd := start.AddDate(0, 0, -1)
	cur := [2]int64{activityDayStart(start).UnixMilli(), activityDayStart(end.AddDate(0, 0, 1)).UnixMilli()}
	prev := [2]int64{activityDayStart(prevStart).UnixMilli(), cur[0]}
	cutoff := "24:00"
	if p.To == t.Format(time.DateOnly) {
		cur[1] = t.UnixMilli() + 1
		prev[1] = min(activityCutoff(prevEnd, t), cur[0])
		cutoff = t.Format("15:04")
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := appsForWindows(ctx, tx, p, cur, prev, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	period := Table{Name: "period", Columns: []string{"from_day", "day", "prev_from_day", "prev_day", "now_local"},
		Rows: [][]any{{p.From, p.To, prevStart.Format(time.DateOnly), prevEnd.Format(time.DateOnly), cutoff}}}
	daily := Table{Name: "daily", Columns: []string{"app", "day", "prev_day", "current", "previous", "cumulative_current", "cumulative_previous"}, Rows: [][]any{}}
	for _, a := range list {
		if !a.analytics {
			continue
		}
		var total, prevTotal int
		for i := 0; i < days; i++ {
			day := start.AddDate(0, 0, i).Format(time.DateOnly)
			prevDay := prevStart.AddDate(0, 0, i).Format(time.DateOnly)
			c, pr := a.cur.daily[day], a.prev.daily[prevDay]
			total += c.first
			prevTotal += pr.first
			daily.Rows = append(daily.Rows, []any{a.key, day, prevDay, c.active, pr.active, total, prevTotal})
		}
	}
	return []Table{period, activityAppsTable(list), daily}, nil
}

type dayCounts struct{ active, first int }

// Compare complete local days with permanent totals. The configured retention
// alone cannot tell whether a purge ran or the policy changed.
func rawEventsMissing(ctx context.Context, tx *sql.Tx, key string, from, to int64) (bool, error) {
	var missing bool
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(events), 0) > (
			SELECT COUNT(*) FROM events WHERE app = ?1 AND env = 'production' AND ts >= ?2 AND ts < ?3
		) FROM daily_active WHERE app = ?1 AND env = 'production' AND day >= ?4 AND day < ?5`,
		key, from, to, tz.Day(from), tz.Day(to)).Scan(&missing)
	return missing, err
}

// Complete days survive raw event expiry in daily_active. Only an incomplete
// final day needs to rebuild its per-install counts up to the exact cutoff.
func dailyActivity(ctx context.Context, tx *sql.Tx, key string, w [2]int64, c *activityCounts, currentStart int64) error {
	last := time.UnixMilli(w[1]).In(tz.Location())
	lastDay := last.Format(time.DateOnly)
	lastStart := activityDayStart(last).UnixMilli()
	if w[0] != currentStart && lastStart < w[1] {
		missing, err := rawEventsMissing(ctx, tx, key, lastStart, currentStart)
		if err != nil {
			return err
		}
		if missing {
			return ErrIncompleteComparison
		}
	}
	rs, err := tx.QueryContext(ctx, `
		WITH active_days AS (
			SELECT day, install_id, sessions FROM daily_active
			WHERE app = ? AND env = 'production' AND day >= ? AND day < ?
			UNION ALL
			SELECT ?, install_id, SUM(name = 'session.started') FROM events
			WHERE app = ? AND env = 'production' AND ts >= ? AND ts < ?
			GROUP BY install_id
		), first_days AS (
			SELECT day, sessions, MIN(day) OVER (PARTITION BY install_id) AS first_day
			FROM active_days
		)
		SELECT day, COUNT(*), SUM(day = first_day), SUM(sessions)
		FROM first_days GROUP BY day`, key, tz.Day(w[0]), lastDay,
		lastDay, key, lastStart, w[1])
	if err != nil {
		return err
	}
	defer rs.Close()
	c.daily = make(map[string]dayCounts)
	for rs.Next() {
		var day string
		var counts dayCounts
		var sessions int
		if err := rs.Scan(&day, &counts.active, &counts.first, &sessions); err != nil {
			return err
		}
		c.daily[day] = counts
		c.active += counts.first
		c.sessions += sessions
	}
	if err := rs.Err(); err != nil || w[0] != currentStart {
		return err
	}
	c.rawIncomplete, err = rawEventsMissing(ctx, tx, key, w[0], lastStart)
	if err != nil || c.rawIncomplete {
		return err
	}
	return tx.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT CASE WHEN name = 'paywall.shown' THEN install_id END),
			COALESCE(SUM(name = 'error'), 0)
		FROM events WHERE app = ? AND env = 'production' AND name IN ('paywall.shown', 'error')
			AND ts >= ? AND ts < ?`, key, w[0], w[1]).Scan(&c.paywall, &c.errors)
}

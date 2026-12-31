package metrics

// Today across all apps from real-time sources only (SDK events and App Store notifications, production):
// App Store Connect reports lag about two days and cannot describe today.

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"time"

	"github.com/RedHiwiK/HiwiKInsight/internal/store"
	"github.com/RedHiwiK/HiwiKInsight/internal/tz"
)

func init() {
	defs = append(defs,
		Def{"today", "Production activity across all apps in the reporting time zone. Totals compare today so far with yesterday up to the same time for active users (distinct install_ids with any event, summed across apps), truly new users (acquisition day matches first production activity), sessions (session.started), distinct paywall viewers (paywall.shown), error events, gross (App Store prices before commission less refunds, in the base currency), paid sales (price > 0), free-trial starts and refunds. Per-app comparisons cover active users, new users, sessions, gross and paid sales; an app not on the App Store is listed only when it has active users on the days compared or transactions in either window. Hourly counts include distinct users within each hour and since local midnight through that hour, for today up to now and all of yesterday. Also includes today's App Store notifications.", today},
	)
}

// now is replaceable in tests.
var now = time.Now

type activityCounts struct {
	active, fresh, sessions, paywall, errors int
	gross                                    float64
	sales, trials, refunds                   int
	daily                                    map[string]dayCounts
	rawIncomplete                            bool
}

type activityApp struct {
	key, bundle string
	cur, prev   activityCounts
	analytics   bool
}

func appsForWindows(ctx context.Context, tx *sql.Tx, p Params, cur, prev [2]int64, withDaily bool) ([]*activityApp, error) {
	byBundle := map[string]*activityApp{}
	for key, bundle := range p.Apps {
		byBundle[bundle] = &activityApp{key: key, bundle: bundle, analytics: true}
	}

	events := func(key string, w [2]int64, c *activityCounts) error {
		if withDaily {
			return dailyActivity(ctx, tx, key, w, c, cur[0])
		}
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT install_id),
				COALESCE(SUM(name = 'session.started'), 0),
				COUNT(DISTINCT CASE WHEN name = 'paywall.shown' THEN install_id END),
				COALESCE(SUM(name = 'error'), 0)
			FROM events WHERE app = ? AND env = 'production' AND ts >= ? AND ts < ?`, key, w[0], w[1]).
			Scan(&c.active, &c.sessions, &c.paywall, &c.errors)
	}
	fresh := func(key string, w [2]int64, c *activityCounts) error {
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM installs WHERE app = ? AND env = 'production'
				AND first_seen >= ? AND first_seen < ? AND local_date(first_seen) = local_date(acquired_at)`, key, w[0], w[1]).Scan(&c.fresh)
	}
	for _, a := range byBundle {
		for _, x := range []struct {
			w [2]int64
			c *activityCounts
		}{{cur, &a.cur}, {prev, &a.prev}} {
			if err := events(a.key, x.w, x.c); err != nil {
				return nil, err
			}
			if err := fresh(a.key, x.w, x.c); err != nil {
				return nil, err
			}
		}
	}

	sumMoney := func(w [2]int64, pick func(*activityApp) *activityCounts) error {
		rs, err := tx.QueryContext(ctx, `
			SELECT bundle_id, COALESCE(SUM(revenue_sign * amount), 0),
				COALESCE(SUM(revenue_sign > 0 AND price_milli > 0), 0),
				COALESCE(SUM(`+store.FreeTrialSQL+`), 0),
				COALESCE(SUM(revenue_sign < 0), 0)
			FROM appstore_events WHERE environment = 'Production' AND revenue_sign != 0 AND signed_at >= ? AND signed_at < ?
			GROUP BY bundle_id`, w[0], w[1])
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var b string
			var c activityCounts
			if err := rs.Scan(&b, &c.gross, &c.sales, &c.trials, &c.refunds); err != nil {
				return err
			}
			if byBundle[b] == nil {
				byBundle[b] = &activityApp{bundle: b}
			}
			x := pick(byBundle[b])
			x.gross, x.sales, x.trials, x.refunds = c.gross, c.sales, c.trials, c.refunds
		}
		return rs.Err()
	}
	if err := sumMoney(cur, func(a *activityApp) *activityCounts { return &a.cur }); err != nil {
		return nil, err
	}
	if err := sumMoney(prev, func(a *activityApp) *activityCounts { return &a.prev }); err != nil {
		return nil, err
	}

	list := make([]*activityApp, 0, len(byBundle))
	for _, a := range byBundle {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].bundle < list[j].bundle })

	// An app off the App Store stays while it has users or transactions. Whole days count: the hourly
	// and daily series run past the cutoff of the previous window.
	// Without App Store Connect the listing is unknown and every app stays.
	onSale, err := stringSet(ctx, tx, `SELECT bundle_id FROM asc_apps`)
	if err != nil || len(onSale) == 0 {
		return list, err
	}
	active, err := stringSet(ctx, tx, `SELECT DISTINCT app FROM daily_active WHERE env = 'production' AND day BETWEEN ? AND ?`,
		tz.Day(prev[0]), tz.Day(cur[1]-1))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(a *activityApp) bool {
		transactions := a.cur.sales + a.cur.trials + a.cur.refunds + a.prev.sales + a.prev.trials + a.prev.refunds
		return !onSale[a.bundle] && !active[a.key] && transactions == 0
	}), nil
}

func stringSet(ctx context.Context, tx *sql.Tx, query string, args ...any) (map[string]bool, error) {
	rs, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	set := map[string]bool{}
	for rs.Next() {
		var s string
		if err := rs.Scan(&s); err != nil {
			return nil, err
		}
		set[s] = true
	}
	return set, rs.Err()
}

func activityAppsTable(list []*activityApp) Table {
	apps := Table{Name: "apps", Columns: []string{"bundle_id", "app", "analytics", "active_users", "prev_active_users", "new_users", "prev_new_users",
		"sessions", "prev_sessions", "paywall_users", "sales", "trials", "refunds", "gross", "prev_gross", "errors", "prev_sales"}, Rows: [][]any{}}
	for _, a := range list {
		c, pr := a.cur, a.prev
		var paywall, errs any = c.paywall, c.errors
		if c.rawIncomplete {
			paywall, errs = nil, nil
		}
		apps.Rows = append(apps.Rows, []any{a.bundle, a.key, a.analytics, c.active, pr.active, c.fresh, pr.fresh,
			c.sessions, pr.sessions, paywall, c.sales, c.trials, c.refunds, money(c.gross), money(pr.gross), errs, pr.sales})
	}
	return apps
}

func today(ctx context.Context, db *sql.DB, p Params) ([]Table, error) {
	t := now().In(tz.Location())
	start := activityDayStart(t)
	yesterday := time.Date(t.Year(), t.Month(), t.Day()-1, 12, 0, 0, 0, tz.Location())
	yStart := activityDayStart(yesterday)
	// Match local clock times even when a change in UTC offset makes the days different lengths.
	cur := [2]int64{start.UnixMilli(), t.UnixMilli() + 1}
	prev := [2]int64{yStart.UnixMilli(), min(activityCutoff(yesterday, t), start.UnixMilli())}

	// A late SDK batch must not change the hourly curve between reading the totals and its last point.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	list, err := appsForWindows(ctx, tx, p, cur, prev, false)
	if err != nil {
		return nil, err
	}
	apps := activityAppsTable(list)
	var tc, tp activityCounts
	for _, a := range list {
		c, pr := a.cur, a.prev
		for _, x := range [][2]*activityCounts{{&tc, &c}, {&tp, &pr}} {
			s, v := x[0], x[1]
			s.active, s.fresh, s.sessions, s.paywall, s.errors = s.active+v.active, s.fresh+v.fresh, s.sessions+v.sessions, s.paywall+v.paywall, s.errors+v.errors
			s.gross, s.sales, s.trials, s.refunds = s.gross+v.gross, s.sales+v.sales, s.trials+v.trials, s.refunds+v.refunds
		}
	}
	kpis := Table{Name: "kpis", Columns: []string{"key", "current", "previous"}, Rows: [][]any{
		{"gross", money(tc.gross), money(tp.gross)},
		{"sales", tc.sales, tp.sales},
		{"trials", tc.trials, tp.trials},
		{"refunds", tc.refunds, tp.refunds},
		{"active_users", tc.active, tp.active},
		{"new_users", tc.fresh, tp.fresh},
		{"sessions", tc.sessions, tp.sessions},
		{"paywall_users", tc.paywall, tp.paywall},
		{"errors", tc.errors, tp.errors},
	}}
	period := Table{Name: "period", Columns: []string{"day", "yesterday", "now_local", "hour"},
		Rows: [][]any{{start.Format("2006-01-02"), yStart.Format("2006-01-02"), t.Format("15:04"), t.Hour()}}}

	// Only an install's first active hour each day contributes to cumulative users.
	hourly := Table{Name: "hourly", Columns: []string{"app", "hour", "today", "yesterday", "cumulative_today", "cumulative_yesterday"}, Rows: [][]any{}}
	type hourCounts struct{ active, first int }
	for _, a := range list {
		if !a.analytics {
			continue
		}
		var current, previous [24]hourCounts
		rs, err := tx.QueryContext(ctx, `
			WITH active_hours AS (
				SELECT DISTINCT ts >= ? AS is_today, install_id, CAST(substr(local_datetime(ts), 12, 2) AS INTEGER) AS h
				FROM events WHERE app = ? AND env = 'production' AND ts >= ? AND ts < ?
			), first_hours AS (
				SELECT is_today, h, MIN(h) OVER (PARTITION BY is_today, install_id) AS first_hour
				FROM active_hours
			)
			SELECT is_today, h, COUNT(*), SUM(h = first_hour)
			FROM first_hours GROUP BY is_today, h`, cur[0], a.key, prev[0], cur[1])
		if err != nil {
			return nil, err
		}
		for rs.Next() {
			var isToday bool
			var h int
			var counts hourCounts
			if err := rs.Scan(&isToday, &h, &counts.active, &counts.first); err != nil {
				rs.Close()
				return nil, err
			}
			if isToday {
				current[h] = counts
			} else {
				previous[h] = counts
			}
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return nil, err
		}
		var total, prevTotal int
		for h := 0; h < 24; h++ {
			prevTotal += previous[h].first
			var td, cumulative any
			if h <= t.Hour() {
				total += current[h].first
				td, cumulative = current[h].active, total
			}
			hourly.Rows = append(hourly.Rows, []any{a.key, h, td, previous[h].active, cumulative, prevTotal})
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	feed, err := portfolioFeed(ctx, db, cur[0])
	if err != nil {
		return nil, err
	}
	return []Table{period, kpis, apps, hourly, feed}, nil
}

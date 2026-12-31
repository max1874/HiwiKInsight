package metrics

// Apps that never sent an SDK event have no users, sessions or live sales of their own to count. What is known about
// them comes from Apple: sales reports by day, and usage by week and month from people who share analytics.

import (
	"context"
	"database/sql"
	"slices"
)

func init() {
	defs = append(defs,
		Def{"apple_apps", "Apps on the App Store that never sent an SDK event, measured by Apple instead. Downloads (first-time) and proceeds (after commission and taxes, in the base currency) come from sales reports: the newest report day, the 7 days ending on it, the 7 days before and the last 30 days (proceeds are null while a sale has no exchange rate). Devices and sessions come from the App Sessions report for its newest week, the week before and its newest month; Apple counts only people who agreed to share analytics with developers, so real usage is higher, leaves out apps with too few of them (null), and counts a device again when its app or OS version changes within the period", appleApps},
	)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// SDKApps returns the keys of the apps that ever sent an event, in any environment.
func SDKApps(ctx context.Context, db queryer) (map[string]bool, error) {
	return stringSet(ctx, db, `SELECT DISTINCT app FROM installs`)
}

// ConnectedApps returns the keys of the apps that ever sent an event, and the bundle IDs of those that had a transaction
// in App Store notifications (their app column is empty in rows from before it existed).
func ConnectedApps(ctx context.Context, db queryer) (map[string]bool, error) {
	return stringSet(ctx, db, `SELECT DISTINCT app FROM installs UNION SELECT bundle_id FROM appstore_events WHERE revenue_sign != 0`)
}

func stringSet(ctx context.Context, db queryer, query string, args ...any) (map[string]bool, error) {
	rs, err := db.QueryContext(ctx, query, args...)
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

func appleApps(ctx context.Context, db *sql.DB, p Params) ([]Table, error) {
	sdk, err := SDKApps(ctx, db)
	if err != nil {
		return nil, err
	}
	period, err := queryTable(ctx, db, "period", `
		SELECT (SELECT MAX(period) FROM asc_reports WHERE frequency = 'DAILY' AND status IN ('ok', 'empty')) AS day,
			(SELECT MAX(date) FROM asc_app_usage WHERE granularity = 'WEEKLY') AS week,
			(SELECT MAX(date) FROM asc_app_usage WHERE granularity = 'MONTHLY') AS month`)
	if err != nil {
		return nil, err
	}
	day, week, month := period.Rows[0][0], period.Rows[0][1], period.Rows[0][2]
	var none any // an app missing from the reports sold nothing, unless there is no report yet
	if day != nil {
		none = 0
	}
	apps, err := queryTable(ctx, db, "apps", `
		WITH sales AS (
			SELECT bundle_id, period, proceeds, CASE WHEN category = 'download' THEN CAST(units AS INTEGER) ELSE 0 END AS downloads
			FROM asc_sales WHERE frequency = 'DAILY' AND period BETWEEN date(?1, '-29 days') AND ?1
		), totals AS (
			SELECT bundle_id,
				SUM(downloads * (period = ?1)) AS downloads,
				SUM(downloads * (period > date(?1, '-7 days'))) AS downloads_7d,
				SUM(downloads * (period <= date(?1, '-7 days') AND period > date(?1, '-14 days'))) AS prev_downloads_7d,
				SUM(downloads) AS downloads_30d,
				CASE WHEN SUM(proceeds IS NULL) = 0 THEN ROUND(SUM(proceeds), 2) END AS proceeds_30d
			FROM sales GROUP BY bundle_id
		)
		SELECT a.bundle_id, '' AS app, a.name AS asc_name,
			COALESCE(t.downloads, ?4) AS downloads, COALESCE(t.downloads_7d, ?4) AS downloads_7d,
			COALESCE(t.prev_downloads_7d, ?4) AS prev_downloads_7d, COALESCE(t.downloads_30d, ?4) AS downloads_30d,
			CASE WHEN t.bundle_id IS NULL THEN ?4 ELSE t.proceeds_30d END AS proceeds_30d,
			w.devices AS week_devices, pw.devices AS prev_week_devices, w.sessions AS week_sessions, pw.sessions AS prev_week_sessions,
			m.devices AS month_devices, m.sessions AS month_sessions
		FROM asc_apps a
		LEFT JOIN totals t ON t.bundle_id = a.bundle_id
		LEFT JOIN asc_app_usage w ON w.bundle_id = a.bundle_id AND w.granularity = 'WEEKLY' AND w.date = ?2
		LEFT JOIN asc_app_usage pw ON pw.bundle_id = a.bundle_id AND pw.granularity = 'WEEKLY' AND pw.date = date(?2, '-7 days')
		LEFT JOIN asc_app_usage m ON m.bundle_id = a.bundle_id AND m.granularity = 'MONTHLY' AND m.date = ?3
		ORDER BY downloads_30d DESC, a.bundle_id`, day, week, month, none)
	if err != nil {
		return nil, err
	}
	keys := map[string]string{}
	for key, bundle := range p.Apps {
		keys[bundle] = key
	}
	apps.Rows = slices.DeleteFunc(apps.Rows, func(r []any) bool { return sdk[keys[r[0].(string)]] })
	for _, r := range apps.Rows {
		r[1] = keys[r[0].(string)]
	}
	return []Table{period, apps}, nil
}

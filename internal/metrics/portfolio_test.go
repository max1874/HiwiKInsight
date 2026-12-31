package metrics

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/RedHiwiK/HiwiKInsight/internal/store"
)

func TestPortfolio(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.ReplaceASCApps([]store.ASCApp{{AppleID: "1", BundleID: "a.app", SKU: "a", Name: "A"}, {AppleID: "2", BundleID: "b.app", SKU: "b", Name: "B"}})
	f := func(v float64) *float64 { return &v }
	sale := func(bundle string, units, proceeds float64) store.SalesRecord {
		return store.SalesRecord{BundleID: bundle, SKU: bundle + ".pro", ProductType: "IA1", Category: "iap", Units: units, ProceedsPerUnit: 10, Proceeds: f(proceeds)}
	}
	dl := func(bundle string, units float64) store.SalesRecord {
		return store.SalesRecord{BundleID: bundle, SKU: bundle, ProductType: "1F", Category: "download", Units: units, Proceeds: f(0)}
	}
	// September daily reports (through 9/22), August daily reports (8/1-8/22 is the same period last month),
	// July has only a partial daily report plus a monthly report (so the monthly report wins)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.ReplaceSales("DAILY", "2026-09-05", "ok", []store.SalesRecord{sale("a.app", 2, 20), dl("a.app", 10), dl("off.app", 1)}))
	must(s.ReplaceSales("DAILY", "2026-09-22", "ok", []store.SalesRecord{sale("b.app", 1, 10), sale("a.app", -1, -10)}))
	must(s.ReplaceSales("DAILY", "2026-08-10", "ok", []store.SalesRecord{sale("a.app", 1, 10), dl("a.app", 5)}))
	must(s.ReplaceSales("DAILY", "2026-08-28", "ok", []store.SalesRecord{sale("b.app", 3, 30)}))
	must(s.ReplaceSales("DAILY", "2026-07-15", "ok", []store.SalesRecord{sale("a.app", 9, 90)}))
	must(s.ReplaceSales("MONTHLY", "2026-07", "ok", []store.SalesRecord{sale("a.app", 5, 50)}))

	res, err := Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-09-23",
		Apps: map[string]string{"a": "a.app", "off": "off.app"}})
	if err != nil {
		t.Fatal(err)
	}
	kpi := map[string][]any{}
	for _, r := range table(t, res, "kpis").Rows {
		kpi[fmt.Sprint(r[0])] = r
	}
	check := func(key string, col int, want string) {
		t.Helper()
		if got := fmt.Sprint(kpi[key][col]); got != want {
			t.Errorf("%s[%d] = %s, want %s", key, col, got, want)
		}
	}
	check("mtd_proceeds", 1, "20")        // 20 + 10 - 10
	check("mtd_proceeds", 2, "10")        // same period last month, 8/1-8/22
	check("last_month_proceeds", 1, "40") // all of August
	check("ytd_proceeds", 1, "110")       // July monthly report only 50 + August 40 + September 20
	check("mtd_downloads", 1, "11")
	check("mtd_refunds", 1, "1")

	apps := map[string][]any{}
	for _, r := range table(t, res, "apps").Rows {
		apps[fmt.Sprint(r[0])] = r
	}
	if len(apps) != 2 { // off.app is configured and has a download, but is not on the App Store
		t.Errorf("apps = %v, want a.app and b.app only", apps)
	}
	if got := fmt.Sprint(apps["a.app"][3]); got != "10" { // A this month: 20 - 10
		t.Errorf("a.app mtd = %s", got)
	}
	if got := fmt.Sprint(apps["b.app"][6]); got != "40" { // B last 12 months: 30 + 10
		t.Errorf("b.app 12m = %s", got)
	}
	if apps["a.app"][1] != "a" || apps["b.app"][1] != "" {
		t.Errorf("analytics key mapping = %v / %v", apps["a.app"][1], apps["b.app"][1])
	}

	// A share is of every app's proceeds, on the App Store or not: b.app has 40 of 110.
	must(s.ReplaceASCApps([]store.ASCApp{{AppleID: "2", BundleID: "b.app", SKU: "b", Name: "B"}}))
	if res, err = Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-09-23"}); err != nil {
		t.Fatal(err)
	}
	if apps := table(t, res, "apps").Rows; len(apps) != 1 || fmt.Sprint(apps[0][7]) != "36.4" {
		t.Errorf("apps = %v, want b.app only with a 36.4%% share", apps)
	}

	// Nothing on the App Store: an empty table, not a null one.
	must(s.ReplaceASCApps(nil))
	if res, err = Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-09-23"}); err != nil {
		t.Fatal(err)
	}
	if apps := table(t, res, "apps").Rows; apps == nil || len(apps) != 0 {
		t.Errorf("apps = %v, want an empty table", apps)
	}

	// Range: defaults to the last 12 months by month (July counts the monthly report only); week / month / custom use daily reports
	sum := func(range_, from, to string) (string, float64, int) {
		t.Helper()
		res, err := Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-09-23",
			From: from, To: to, Args: map[string]string{"range": range_}})
		if err != nil {
			t.Fatal(err)
		}
		var total float64
		tr := table(t, res, "trend")
		for _, r := range tr.Rows {
			total += r[2].(float64)
		}
		return fmt.Sprint(table(t, res, "period").Rows[0][7]), total, len(tr.Rows)
	}
	for _, c := range []struct {
		range_, from, to, gran string
		total                  float64
	}{
		{"", "", "", "month", 110},
		{"week", "", "", "day", 0},                           // 9/16-9/22: 10 - 10
		{"month", "", "", "day", 50},                         // 8/24-9/22: 30 + 20 + 0
		{"custom", "2026-07-01", "2026-08-15", "day", 100},   // daily reports 7/15 90 + 8/10 10
		{"custom", "2026-06-01", "2026-09-22", "month", 150}, // spans more than 92 days, aggregated by month
	} {
		gran, total, _ := sum(c.range_, c.from, c.to)
		if gran != c.gran || total != c.total {
			t.Errorf("range %q %s–%s = %s %v, want %s %v", c.range_, c.from, c.to, gran, total, c.gran, c.total)
		}
	}
}

func TestPortfolioCompleteDailyAnd30DayWindow(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "p2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.ReplaceASCApps([]store.ASCApp{{AppleID: "1", BundleID: "a.app", SKU: "a", Name: "A"}})
	f := func(v float64) *float64 { return &v }
	sale := func(proceeds float64) store.SalesRecord {
		return store.SalesRecord{BundleID: "a.app", SKU: "a.pro", ProductType: "IA1", Category: "iap", Units: 1, ProceedsPerUnit: proceeds, Proceeds: f(proceeds)}
	}
	dl := func(units float64) store.SalesRecord {
		return store.SalesRecord{BundleID: "a.app", SKU: "a", ProductType: "1F", Category: "download", Units: units, Proceeds: f(0)}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// October has 30 ok/empty days plus 1 "gone" day (30 < 31), so it is incomplete and falls back to MONTHLY (50.00).
	must(s.ReplaceSales("DAILY", "2026-10-01", "gone", nil))
	must(s.ReplaceSales("DAILY", "2026-10-02", "ok", []store.SalesRecord{sale(90.00)}))
	for d := 3; d <= 31; d++ {
		must(s.ReplaceSales("DAILY", fmt.Sprintf("2026-10-%02d", d), "empty", nil))
	}
	must(s.ReplaceSales("MONTHLY", "2026-10", "ok", []store.SalesRecord{sale(50.00)}))

	// November has all 30 daily reports (total 275.83) AND a monthly report converted at a later FX rate (272.09).
	// Daily reports must win so the year view, KPIs and last-30-days view agree.
	for d := 1; d <= 30; d++ {
		day := fmt.Sprintf("2026-11-%02d", d)
		switch d {
		case 5:
			must(s.ReplaceSales("DAILY", day, "ok", []store.SalesRecord{sale(200.00)}))
		case 18:
			must(s.ReplaceSales("DAILY", day, "ok", []store.SalesRecord{sale(75.83)}))
		default:
			must(s.ReplaceSales("DAILY", day, "empty", nil))
		}
	}
	must(s.ReplaceSales("MONTHLY", "2026-11", "ok", []store.SalesRecord{sale(272.09)}))

	// December has 2 days so far with 0 proceeds and 18 downloads.
	must(s.ReplaceSales("DAILY", "2026-12-01", "ok", []store.SalesRecord{dl(10)}))
	must(s.ReplaceSales("DAILY", "2026-12-02", "ok", []store.SalesRecord{dl(8)}))

	yearRes, err := Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-12-03"})
	if err != nil {
		t.Fatal(err)
	}
	kpi := map[string][]any{}
	for _, r := range table(t, yearRes, "kpis").Rows {
		kpi[fmt.Sprint(r[0])] = r
	}
	if got := fmt.Sprint(kpi["last_month_proceeds"][1]); got != "275.83" {
		t.Errorf("last_month_proceeds = %s, want 275.83 (from complete daily reports)", got)
	}
	for _, key := range []string{"ytd_proceeds", "last_12m_proceeds", "all_time_proceeds"} {
		if got := fmt.Sprint(kpi[key][1]); got != "325.83" {
			t.Errorf("%s = %s, want 325.83 (Oct monthly 50 + Nov daily 275.83)", key, got)
		}
	}
	if got := fmt.Sprint(kpi["mtd_downloads"][1]); got != "18" {
		t.Errorf("mtd_downloads = %s, want 18", got)
	}

	// Year trend (Nov bucket) and month trend (last 30 days) must agree on November's proceeds.
	monthRes, err := Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-12-03", Args: map[string]string{"range": "month"}})
	if err != nil {
		t.Fatal(err)
	}
	sumTrend := func(res *Result, prefix string) float64 {
		var total float64
		for _, r := range table(t, res, "trend").Rows {
			b := fmt.Sprint(r[0])
			if prefix == "" || (len(b) >= len(prefix) && b[:len(prefix)] == prefix) {
				total += r[2].(float64)
			}
		}
		return money(total)
	}
	if y, m := sumTrend(yearRes, "2026-11"), sumTrend(monthRes, ""); y != 275.83 || m != 275.83 {
		t.Errorf("Nov trend totals: year=%v month=%v, want both 275.83", y, m)
	}
	if got := sumTrend(yearRes, ""); got != 325.83 {
		t.Errorf("year trend total = %v, want 325.83", got)
	}

	// portfolio.daily keeps the documented 30-day window ending on latest_report_day (11-03..12-02).
	daily := table(t, yearRes, "daily")
	if len(daily.Rows) != 30 {
		t.Fatalf("daily rows = %d, want 30 (last 30 report days)", len(daily.Rows))
	}
	if first, last := fmt.Sprint(daily.Rows[0][0]), fmt.Sprint(daily.Rows[29][0]); first != "2026-11-03" || last != "2026-12-02" {
		t.Errorf("daily range = %s..%s, want 2026-11-03..2026-12-02", first, last)
	}
	wantRows := []struct {
		idx            int
		day, proc, dls string
	}{
		{2, "2026-11-05", "200", "0"},
		{15, "2026-11-18", "75.83", "0"},
		{28, "2026-12-01", "0", "10"},
		{29, "2026-12-02", "0", "8"},
	}
	for _, w := range wantRows {
		r := daily.Rows[w.idx]
		if got := fmt.Sprint(r[0]); got != w.day {
			t.Errorf("daily[%d].day = %s, want %s", w.idx, got, w.day)
		}
		if got := fmt.Sprint(r[1]); got != w.proc {
			t.Errorf("daily[%d].proceeds = %s, want %s", w.idx, got, w.proc)
		}
		if got := fmt.Sprint(r[2]); got != w.dls {
			t.Errorf("daily[%d].downloads = %s, want %s", w.idx, got, w.dls)
		}
	}
}

func TestPortfolioDailyMissingProceedsFallsBackToMonthly(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "p3.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.ReplaceASCApps([]store.ASCApp{{AppleID: "1", BundleID: "a.app", SKU: "a", Name: "A"}})
	f := func(v float64) *float64 { return &v }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// All 30 days of November are ok/empty, but one daily sale has Proceeds = nil (missing FX rate).
	for d := 1; d <= 30; d++ {
		day := fmt.Sprintf("2026-11-%02d", d)
		if d == 10 {
			must(s.ReplaceSales("DAILY", day, "ok", []store.SalesRecord{{
				BundleID: "a.app", SKU: "a.pro", ProductType: "IA1", Category: "iap",
				Units: 1, ProceedsPerUnit: 100, Proceeds: nil,
			}}))
		} else {
			must(s.ReplaceSales("DAILY", day, "empty", nil))
		}
	}
	// Monthly report has converted proceeds of 100 and must be kept as the fallback.
	must(s.ReplaceSales("MONTHLY", "2026-11", "ok", []store.SalesRecord{{
		BundleID: "a.app", SKU: "a.pro", ProductType: "IA1", Category: "iap",
		Units: 1, ProceedsPerUnit: 100, Proceeds: f(100.00),
	}}))
	must(s.ReplaceSales("DAILY", "2026-12-01", "empty", nil))

	res, err := Run(context.Background(), s.ReadOnly(), "portfolio", Params{App: "x", Env: "production", Today: "2026-12-02"})
	if err != nil {
		t.Fatal(err)
	}
	kpi := map[string][]any{}
	for _, r := range table(t, res, "kpis").Rows {
		kpi[fmt.Sprint(r[0])] = r
	}
	for _, key := range []string{"last_month_proceeds", "ytd_proceeds", "last_12m_proceeds", "all_time_proceeds"} {
		if got := fmt.Sprint(kpi[key][1]); got != "100" {
			t.Errorf("%s = %s, want 100 (monthly fallback when daily proceeds are NULL)", key, got)
		}
	}
	var novTrend float64
	for _, r := range table(t, res, "trend").Rows {
		if fmt.Sprint(r[0]) == "2026-11" {
			novTrend += r[2].(float64)
		}
	}
	if novTrend != 100 {
		t.Errorf("2026-11 trend proceeds = %v, want 100", novTrend)
	}
	apps := map[string][]any{}
	for _, r := range table(t, res, "apps").Rows {
		apps[fmt.Sprint(r[0])] = r
	}
	if got := fmt.Sprint(apps["a.app"][5]); got != "100" {
		t.Errorf("a.app last_month_proceeds = %s, want 100", got)
	}
	if got := fmt.Sprint(apps["a.app"][6]); got != "100" {
		t.Errorf("a.app last_12m_proceeds = %s, want 100", got)
	}
}

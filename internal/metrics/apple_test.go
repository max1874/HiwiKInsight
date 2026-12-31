package metrics

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/RedHiwiK/HiwiKInsight/internal/store"
)

// quiet and unlisted never sent an event; pawprint did, only in the sandbox so far.
func TestAppleApps(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	defer func(f func() time.Time) { now = f }(now)
	now = func() time.Time { return time.UnixMilli(ms("2026-09-23", 12)) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = s.WriteBatches([]*store.Batch{{App: "pawprint", InstallID: "A", Env: "sandbox",
		Events: []store.AnalyticsEvent{{ID: "e", Name: "session.started", TS: ms("2026-09-20", 8), Session: "s"}}}})
	must(err)
	must(s.ReplaceASCApps([]store.ASCApp{{AppleID: "1", BundleID: "paw.app", Name: "Paw"}, {AppleID: "2", BundleID: "quiet.app", Name: "Quiet"},
		{AppleID: "3", BundleID: "unlisted.app", Name: "Unlisted"}}))
	p := Params{Apps: map[string]string{"pawprint": "paw.app", "quiet": "quiet.app"}, Today: "2026-09-23"}
	apps := func(want string) {
		t.Helper()
		res, err := Run(context.Background(), s.ReadOnly(), "apple_apps", p)
		must(err)
		if got := fmt.Sprint(table(t, res, "apps").Rows); got != want {
			t.Errorf("apps = %s, want %s", got, want)
		}
	}
	// Before the first sales report nothing is known, which is not the same as zero
	apps("[[quiet.app quiet Quiet <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil>] " +
		"[unlisted.app  Unlisted <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil> <nil>]]")

	f := func(v float64) *float64 { return &v }
	dl := func(units float64) store.SalesRecord {
		return store.SalesRecord{BundleID: "quiet.app", ProductType: "1", Category: "download", Units: units, Proceeds: f(0)}
	}
	must(s.ReplaceSales("DAILY", "2026-09-21", "ok", []store.SalesRecord{dl(2), {BundleID: "quiet.app", ProductType: "IA1", Category: "iap", Units: 1, Proceeds: f(49.97)}}))
	must(s.ReplaceSales("DAILY", "2026-09-15", "ok", []store.SalesRecord{dl(3)}))  // first of the last 7 days
	must(s.ReplaceSales("DAILY", "2026-09-14", "ok", []store.SalesRecord{dl(5)}))  // the 7 days before
	must(s.ReplaceSales("DAILY", "2026-08-22", "ok", []store.SalesRecord{dl(90)})) // 31 days ago
	usage := func(id, granularity, date string, devices, sessions int) {
		t.Helper()
		must(s.ApplyUsageInstance(id, "App Sessions Standard", "quiet.app", date,
			[]store.UsageRecord{{Granularity: granularity, Date: date, BundleID: "quiet.app", Devices: devices, Sessions: sessions}}))
	}
	usage("w1", "WEEKLY", "2026-09-07", 9, 40)
	usage("w2", "WEEKLY", "2026-09-07", 13, 50) // a later instance replaces the week
	usage("w3", "WEEKLY", "2026-09-14", 10, 46)
	usage("m1", "MONTHLY", "2026-08-01", 37, 255)

	res, err := Run(context.Background(), s.ReadOnly(), "apple_apps", p)
	must(err)
	if got, want := fmt.Sprint(table(t, res, "period").Rows), "[[2026-09-21 2026-09-14 2026-08-01]]"; got != want {
		t.Errorf("period = %s, want %s", got, want)
	}
	unlisted := " [unlisted.app  Unlisted 0 0 0 0 0 <nil> <nil> <nil> <nil> <nil> <nil>]]"
	apps("[[quiet.app quiet Quiet 2 5 5 10 49.97 10 13 46 50 37 255]" + unlisted)

	// A sale without an exchange rate leaves the sum unknown
	must(s.ReplaceSales("DAILY", "2026-09-20", "ok", []store.SalesRecord{{BundleID: "quiet.app", ProductType: "IA1", Category: "iap", Units: 1, ProceedsPerUnit: 5}}))
	apps("[[quiet.app quiet Quiet 2 5 5 10 <nil> 10 13 46 50 37 255]" + unlisted)

	res, err = Run(context.Background(), s.ReadOnly(), "today", p)
	must(err)
	if apps := table(t, res, "apps").Rows; len(apps) != 1 || apps[0][1] != "pawprint" || apps[0][2] != true {
		t.Errorf("today apps = %v, want pawprint only", apps)
	}
}

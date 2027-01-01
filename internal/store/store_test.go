package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// openTestStore runs against a real postgres when ANALYTICS_TEST_DB_DSN is
// set; otherwise it skips. Rows use a unique host per run and are left in
// place (retention would prune them in production).
func openTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	dsn := os.Getenv("ANALYTICS_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("ANALYTICS_TEST_DB_DSN not set")
	}
	ctx := context.Background()
	st, err := NewStore(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return st, ctx
}

func TestParseRange(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if from, _, err := ParseRange("24h", now); err != nil || !from.Equal(now.Add(-24*time.Hour)) {
		t.Errorf("24h: %v %v", from, err)
	}
	if from, _, err := ParseRange("7d", now); err != nil || !from.Equal(now.Add(-7*24*time.Hour)) {
		t.Errorf("7d: %v %v", from, err)
	}
	if _, _, err := ParseRange("bogus", now); err == nil {
		t.Error("bogus range should error")
	}
	if ParseRangeKey("nonsense") != "24h" {
		t.Error("bad range key should fall back to 24h")
	}
}

func TestInsertAndOverview(t *testing.T) {
	st, ctx := openTestStore(t)
	host := fmt.Sprintf("test-%d.example", time.Now().UnixNano())
	now := time.Now()
	if err := st.InsertRequests(ctx, []RequestRow{
		{TS: now, Host: host, Path: "/", Status: 200, BytesWritten: 100, DurationMs: 10, IPHash: "h1"},
		{TS: now, Host: host, Path: "/missing", Status: 404, BytesWritten: 20, DurationMs: 5, IPHash: "h1"},
		{TS: now, Host: host, Path: "/", Status: 500, IsBot: true, IPHash: "h2"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertPageview(ctx, PageviewRow{TS: now, Host: host, Path: "/"}); err != nil {
		t.Fatal(err)
	}
	from, to, err := ParseRange("24h", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.Overview(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	// other tests / live data may share the window; assert at least the
	// rows we just inserted are accounted for by host-filtered queries.
	hosts, err := st.Hosts(ctx, from, to, 100)
	if err != nil {
		t.Fatal(err)
	}
	var got int64
	for _, h := range hosts {
		if h.Name == host {
			got = h.Count
		}
	}
	if got != 3 {
		t.Errorf("hosts for %s: got %d, want 3", host, got)
	}
	paths, err := st.Paths(ctx, from, to, 100)
	if err != nil {
		t.Fatal(err)
	}
	_ = paths
	statuses, err := st.Statuses(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	_ = statuses
	if o.Pageviews == 0 || o.Requests < 3 {
		t.Errorf("overview too small: %+v", o)
	}
	buckets, err := st.Timeseries(ctx, from, to, "hour")
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) == 0 {
		t.Error("timeseries empty")
	}
	var sumReq, sumPV int64
	for _, b := range buckets {
		sumReq += b.Requests
		sumPV += b.Pageviews
	}
	if sumReq < 3 || sumPV < 1 {
		t.Errorf("timeseries sums: %d requests, %d pageviews", sumReq, sumPV)
	}
}

func TestPrune(t *testing.T) {
	st, ctx := openTestStore(t)
	host := fmt.Sprintf("prune-%d.example", time.Now().UnixNano())
	old := time.Now().Add(-100 * 24 * time.Hour)
	if err := st.InsertRequests(ctx, []RequestRow{{TS: old, Host: host}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Prune(ctx, 90); err != nil {
		t.Fatal(err)
	}
	hosts, err := st.Hosts(ctx, old.Add(-time.Hour), old.Add(time.Hour), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hosts {
		if h.Name == host {
			t.Error("old row was not pruned")
		}
	}
}

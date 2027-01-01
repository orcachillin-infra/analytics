package caddytail

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.orcachill.in/max/analytics/internal/store"
)

// TestTailerReadsAndHandlesTruncation runs against a real postgres when
// ANALYTICS_TEST_DB_DSN is set (like icepick's store tests); otherwise it
// skips. ParseLine itself is covered offline in parse_test.go.
func TestTailerReadsAndHandlesTruncation(t *testing.T) {
	dsn := os.Getenv("ANALYTICS_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("ANALYTICS_TEST_DB_DSN not set")
	}
	ctx := context.Background()
	st, err := store.NewStore(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	// a host no other test uses, so counts start at zero
	host := fmt.Sprintf("tailer-test-%d.example", time.Now().UnixNano())
	// the sample is timestamped 2026; use now so the last-hour query sees it
	line := strings.ReplaceAll(sample, "blog.orcachill.in", host)
	line = strings.ReplaceAll(line, `"ts":1767225600.25`, fmt.Sprintf(`"ts":%d.25`, time.Now().Unix())) + "\n"

	path := filepath.Join(t.TempDir(), "access.log")
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	tailer := &Tailer{
		Path:         path,
		PollInterval: 10 * time.Millisecond,
		BatchSize:    10,
		Salt:         "salt",
		Store:        st,
	}
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tailer.Run(runCtx)

	waitFor := func(want int64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			hosts, err := st.Hosts(ctx, time.Now().Add(-time.Hour), time.Now(), 100)
			var got int64
			for _, h := range hosts {
				if h.Name == host {
					got = h.Count
				}
			}
			if err == nil && got >= want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("requests for %s not ingested: want >=%d, got %d (%v)", host, want, got, err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	waitFor(1)

	// truncate (rotation) and write a second line; tailer must restart at 0
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
	f.Close()
	waitFor(2)
}

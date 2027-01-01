package web

import (
	"strings"
	"testing"
	"time"

	"git.orcachill.in/max/analytics/internal/store"
)

func TestChartRendersSeriesAndLabels(t *testing.T) {
	chart := ChartFromBuckets([]store.Bucket{
		{TS: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), Requests: 3, Pageviews: 1},
		{TS: time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC), Requests: 0, Pageviews: 2},
	})
	out := chart.Render()
	for _, want := range []string{`class="chart-svg"`, "chart-line--accent", "chart-line--success", "10:00", "11:00"} {
		if !strings.Contains(out, want) {
			t.Errorf("chart missing %q", want)
		}
	}
	if strings.Count(out, "<polyline") != 2 {
		t.Errorf("expected 2 polylines, got %d", strings.Count(out, "<polyline"))
	}
}

func TestChartDailyLabels(t *testing.T) {
	chart := ChartFromBuckets([]store.Bucket{
		{TS: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), Requests: 1},
	})
	if !strings.Contains(chart.Render(), "Jan 2") {
		t.Error("daily bucket should be labelled Jan 2")
	}
}

func TestChartEmpty(t *testing.T) {
	out := Chart{}.Render()
	if !strings.Contains(out, `class="chart-svg"`) {
		t.Error("empty chart should still render an svg shell")
	}
}

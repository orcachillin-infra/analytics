package web

import (
	"fmt"
	"math"
	"strings"

	"git.orcachill.in/max/analytics/internal/store"
)

// ChartSeries is one line in a chart.
type ChartSeries struct {
	Name string
	// Class is a chart-line--* modifier from shared's _charts.scss.
	Class string
	// Area fills under the line when true.
	Area   bool
	Values []float64
}

// Chart is a server-rendered svg line chart. It renders to a string so
// templates can embed it with {{.ChartHTML}} via a template func, and
// tests can assert on the output without a browser.
type Chart struct {
	Width  int
	Height int
	Labels []string
	Series []ChartSeries
}

const (
	chartPadLeft   = 44.0
	chartPadRight  = 12.0
	chartPadTop    = 12.0
	chartPadBottom = 24.0
)

// Render returns the chart as an svg string. Empty series render as a
// muted placeholder.
func (c Chart) Render() string {
	if c.Width == 0 {
		c.Width = 720
	}
	if c.Height == 0 {
		c.Height = 240
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart-svg" viewBox="0 0 %d %d" role="img" aria-label="requests and pageviews over time">`, c.Width, c.Height)
	plotW := float64(c.Width) - chartPadLeft - chartPadRight
	plotH := float64(c.Height) - chartPadTop - chartPadBottom
	if plotW <= 0 || plotH <= 0 {
		return "</svg>"
	}

	maxV := 0.0
	for _, s := range c.Series {
		for _, v := range s.Values {
			if v > maxV {
				maxV = v
			}
		}
	}
	if maxV == 0 {
		maxV = 1
	}
	n := len(c.Labels)
	if n == 0 {
		n = 1
	}
	x := func(i int) float64 {
		if n <= 1 {
			return chartPadLeft + plotW/2
		}
		return chartPadLeft + float64(i)*plotW/float64(n-1)
	}
	y := func(v float64) float64 {
		return chartPadTop + plotH - (v/maxV)*plotH
	}

	// horizontal gridlines + y labels (4 ticks)
	for tick := 0; tick <= 4; tick++ {
		v := maxV * float64(tick) / 4
		gy := y(v)
		fmt.Fprintf(&b, `<line class="chart-grid" x1="%s" y1="%s" x2="%s" y2="%s" />`, f(chartPadLeft), f(gy), f(chartPadLeft+plotW), f(gy))
		fmt.Fprintf(&b, `<text class="chart-text" x="%s" y="%s" text-anchor="end">%s</text>`, f(chartPadLeft-6), f(gy+4), formatCount(v))
	}
	// axis
	fmt.Fprintf(&b, `<line class="chart-axis" x1="%s" y1="%s" x2="%s" y2="%s" />`, f(chartPadLeft), f(chartPadTop+plotH), f(chartPadLeft+plotW), f(chartPadTop+plotH))
	fmt.Fprintf(&b, `<line class="chart-axis" x1="%s" y1="%s" x2="%s" y2="%s" />`, f(chartPadLeft), f(chartPadTop), f(chartPadLeft), f(chartPadTop+plotH))

	// x labels: at most 8, evenly spaced
	labelEvery := max(1, (n+7)/8)
	for i, label := range c.Labels {
		if i%labelEvery != 0 && i != n-1 {
			continue
		}
		anchor := "middle"
		if i == 0 {
			anchor = "start"
		}
		if i == n-1 {
			anchor = "end"
		}
		fmt.Fprintf(&b, `<text class="chart-text" x="%s" y="%s" text-anchor="%s">%s</text>`, f(x(i)), f(chartPadTop+plotH+18), anchor, escapeXML(label))
	}

	for _, s := range c.Series {
		if len(s.Values) == 0 {
			continue
		}
		class := s.Class
		if class == "" {
			class = "chart-line--accent"
		}
		points := make([]string, 0, len(s.Values))
		for i, v := range s.Values {
			points = append(points, fmt.Sprintf("%s,%s", f(x(i)), f(y(v))))
		}
		if s.Area {
			area := append([]string{fmt.Sprintf("%s,%s", f(x(0)), f(chartPadTop+plotH))}, points...)
			area = append(area, fmt.Sprintf("%s,%s", f(x(len(s.Values)-1)), f(chartPadTop+plotH)))
			fmt.Fprintf(&b, `<polygon class="chart-area" points="%s" />`, strings.Join(area, " "))
		}
		fmt.Fprintf(&b, `<polyline class="chart-line %s" points="%s" />`, class, strings.Join(points, " "))
		for i, v := range s.Values {
			fmt.Fprintf(&b, `<circle class="chart-point %s" cx="%s" cy="%s" r="3" />`, class, f(x(i)), f(y(v)))
		}
	}
	b.WriteString("</svg>")
	return b.String()
}

func f(v float64) string {
	if math.Abs(v-math.Round(v)) < 0.01 {
		return fmt.Sprintf("%.0f", math.Round(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func formatCount(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.1fk", v/1000)
	}
	return fmt.Sprintf("%.0f", v)
}

func escapeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

// ChartFromBuckets builds a two-series chart (requests + pageviews) from
// store timeseries buckets. Labels are "15:04" for hourly buckets and
// "Jan 2" for daily ones.
func ChartFromBuckets(buckets []store.Bucket) Chart {
	chart := Chart{Series: []ChartSeries{
		{Name: "requests", Class: "chart-line--accent", Area: true},
		{Name: "pageviews", Class: "chart-line--success"},
	}}
	for _, b := range buckets {
		if b.TS.Hour() == 0 && b.TS.Minute() == 0 {
			chart.Labels = append(chart.Labels, b.TS.Format("Jan 2"))
		} else {
			chart.Labels = append(chart.Labels, b.TS.Format("15:04"))
		}
		chart.Series[0].Values = append(chart.Series[0].Values, float64(b.Requests))
		chart.Series[1].Values = append(chart.Series[1].Values, float64(b.Pageviews))
	}
	return chart
}

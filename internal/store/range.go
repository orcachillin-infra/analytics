package store

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParseRange converts "24h", "7d", "30d" or a Go duration into the
// [from, to] window ending at now.
func ParseRange(raw string, now time.Time) (time.Time, time.Time, error) {
	if raw == "" {
		raw = "24h"
	}
	if strings.HasSuffix(raw, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil || n <= 0 {
			return time.Time{}, time.Time{}, fmt.Errorf("bad range %q", raw)
		}
		return now.Add(-time.Duration(n) * 24 * time.Hour), now, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return time.Time{}, time.Time{}, fmt.Errorf("bad range %q", raw)
	}
	return now.Add(-d), now, nil
}

// ParseRangeKey returns the canonical range key for the dashboard form.
// Unknown values fall back to 24h.
func ParseRangeKey(raw string) string {
	switch raw {
	case "24h", "7d", "30d", "90d":
		return raw
	default:
		return "24h"
	}
}

// RangeLabel is a short human label for a range key.
func RangeLabel(key string) string {
	switch key {
	case "7d":
		return "7 days"
	case "30d":
		return "30 days"
	case "90d":
		return "90 days"
	default:
		return "24 hours"
	}
}

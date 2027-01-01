package caddytail

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/url"
	"strings"
	"time"

	"git.orcachill.in/max/analytics/internal/store"
	"git.orcachill.in/max/analytics/internal/ua"
)

// HashIP returns a stable, non-reversible hash of an ip address. The salt
// keeps hashes from being brute-forced against known ip lists.
func HashIP(ip, salt string) string {
	sum := sha256.Sum256([]byte(salt + "\x00" + ip))
	return hex.EncodeToString(sum[:8])
}

type accessLog struct {
	TS      float64 `json:"ts"`
	Msg     string  `json:"msg"`
	Request struct {
		ClientIP string              `json:"client_ip"`
		RemoteIP string              `json:"remote_ip"`
		Proto    string              `json:"proto"`
		Method   string              `json:"method"`
		Host     string              `json:"host"`
		URI      string              `json:"uri"`
		Headers  map[string][]string `json:"headers"`
	} `json:"request"`
	Status       int     `json:"status"`
	BytesWritten int64   `json:"bytes_written"`
	Size         int64   `json:"size"` // caddy >= 2.11 renamed bytes_written to size
	Duration     float64 `json:"duration"`
}

func firstHeader(headers map[string][]string, name string) string {
	for k, v := range headers {
		if strings.EqualFold(k, name) && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

// ParseLine converts one caddy access log json line into a RequestRow.
// It returns ok=false for non-request lines and malformed json.
func ParseLine(line []byte, salt string) (store.RequestRow, bool) {
	var entry accessLog
	if err := json.Unmarshal(line, &entry); err != nil {
		return store.RequestRow{}, false
	}
	if entry.Msg != "handled request" {
		return store.RequestRow{}, false
	}
	bytesWritten := entry.BytesWritten
	if bytesWritten == 0 {
		bytesWritten = entry.Size
	}
	ip := entry.Request.ClientIP
	if ip == "" {
		ip = entry.Request.RemoteIP
	}
	path, query := splitURI(entry.Request.URI)
	userAgent := firstHeader(entry.Request.Headers, "User-Agent")
	return store.RequestRow{
		TS:           time.Unix(int64(math.Round(entry.TS)), 0).UTC(),
		Host:         entry.Request.Host,
		Method:       entry.Request.Method,
		URI:          entry.Request.URI,
		Path:         path,
		Query:        query,
		Status:       entry.Status,
		BytesWritten: bytesWritten,
		DurationMs:   int64(math.Round(entry.Duration * 1000)),
		IPHash:       HashIP(ip, salt),
		UserAgent:    userAgent,
		Browser:      ua.Browser(userAgent),
		OS:           ua.OS(userAgent),
		IsBot:        ua.IsBot(userAgent),
		Referer:      firstHeader(entry.Request.Headers, "Referer"),
		Proto:        entry.Request.Proto,
	}, true
}

func splitURI(uri string) (path, query string) {
	// uri may be absolute (proxy requests) or path-only.
	if u, err := url.Parse(uri); err == nil && u.Path != "" {
		return u.Path, u.RawQuery
	}
	if i := strings.IndexByte(uri, '?'); i >= 0 {
		return uri[:i], uri[i+1:]
	}
	return uri, ""
}

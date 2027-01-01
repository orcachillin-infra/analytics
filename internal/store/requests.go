package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// RequestRow is one caddy access log entry, with the raw ip already hashed.
type RequestRow struct {
	TS           time.Time
	Host         string
	Method       string
	URI          string
	Path         string
	Query        string
	Status       int
	BytesWritten int64
	DurationMs   int64
	IPHash       string
	UserAgent    string
	Browser      string
	OS           string
	IsBot        bool
	Referer      string
	Proto        string
}

func (s *Store) InsertRequests(ctx context.Context, rows []RequestRow) error {
	if len(rows) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, r := range rows {
		batch.Queue(`INSERT INTO requests
			(ts, host, method, uri, path, query, status, bytes_written, duration_ms,
			 ip_hash, user_agent, browser, os, is_bot, referer, proto)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
			r.TS, r.Host, r.Method, r.URI, r.Path, r.Query, r.Status,
			r.BytesWritten, r.DurationMs, r.IPHash, r.UserAgent, r.Browser, r.OS, r.IsBot, r.Referer, r.Proto)
	}
	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range rows {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return br.Close()
}

// CountName is one (name, count) pair for grouped dashboard tables.
type CountName struct {
	Name  string
	Count int64
}

func (s *Store) queryCounts(ctx context.Context, table, column string, from, to time.Time, limit int) ([]CountName, error) {
	q := fmt.Sprintf(`SELECT %s AS name, count(*) AS count FROM %s
		WHERE ts >= $1 AND ts <= $2 AND %s <> '' GROUP BY name ORDER BY count DESC`, column, table, column)
	args := []any{from, to}
	if limit > 0 {
		q += ` LIMIT $3`
		args = append(args, limit)
	}
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CountName
	for rows.Next() {
		var c CountName
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Hosts(ctx context.Context, from, to time.Time, limit int) ([]CountName, error) {
	return s.queryCounts(ctx, "requests", "host", from, to, limit)
}

func (s *Store) Paths(ctx context.Context, from, to time.Time, limit int) ([]CountName, error) {
	return s.queryCounts(ctx, "requests", "path", from, to, limit)
}

func (s *Store) Referrers(ctx context.Context, from, to time.Time, limit int) ([]CountName, error) {
	return s.queryCounts(ctx, "requests", "referer", from, to, limit)
}

func (s *Store) Statuses(ctx context.Context, from, to time.Time) ([]CountName, error) {
	rows, err := s.pool.Query(ctx, `SELECT status::text AS name, count(*) FROM requests
		WHERE ts >= $1 AND ts <= $2 GROUP BY status ORDER BY status`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CountName
	for rows.Next() {
		var c CountName
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Browsers(ctx context.Context, from, to time.Time, limit int) ([]CountName, error) {
	return s.queryCounts(ctx, "requests", "browser", from, to, limit)
}

func (s *Store) OperatingSystems(ctx context.Context, from, to time.Time, limit int) ([]CountName, error) {
	return s.queryCounts(ctx, "requests", "os", from, to, limit)
}

// Overview aggregates requests and pageviews for the range.
type Overview struct {
	Requests      int64
	Pageviews     int64
	UniqueIPs     int64
	Errors        int64
	ErrorRate     float64
	BytesWritten  int64
	AvgDurationMs float64
	Bots          int64
}

func (s *Store) Overview(ctx context.Context, from, to time.Time) (Overview, error) {
	var o Overview
	err := s.pool.QueryRow(ctx, `SELECT
		count(*), count(DISTINCT ip_hash),
		coalesce(sum(CASE WHEN status >= 400 THEN 1 ELSE 0 END), 0),
		coalesce(sum(bytes_written), 0),
		coalesce(avg(duration_ms), 0),
		coalesce(sum(CASE WHEN is_bot THEN 1 ELSE 0 END), 0)
		FROM requests WHERE ts >= $1 AND ts <= $2`, from, to).Scan(
		&o.Requests, &o.UniqueIPs, &o.Errors, &o.BytesWritten, &o.AvgDurationMs, &o.Bots)
	if err != nil {
		return o, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM pageviews WHERE ts >= $1 AND ts <= $2`, from, to).Scan(&o.Pageviews); err != nil {
		return o, err
	}
	if o.Requests > 0 {
		o.ErrorRate = float64(o.Errors) / float64(o.Requests)
	}
	return o, nil
}

// Bucket is one timeseries point.
type Bucket struct {
	TS        time.Time
	Requests  int64
	Pageviews int64
}

// Timeseries returns request and pageview counts per bucket. bucket is
// "hour" or "day"; the caller picks based on the range length.
func (s *Store) Timeseries(ctx context.Context, from, to time.Time, bucket string) ([]Bucket, error) {
	if bucket != "hour" && bucket != "day" {
		return nil, fmt.Errorf("bad bucket %q", bucket)
	}
	reqs, err := s.countByBucket(ctx, "requests", from, to, bucket)
	if err != nil {
		return nil, err
	}
	pvs, err := s.countByBucket(ctx, "pageviews", from, to, bucket)
	if err != nil {
		return nil, err
	}
	merged := map[time.Time]*Bucket{}
	for _, r := range reqs {
		b := merged[r.ts]
		if b == nil {
			b = &Bucket{TS: r.ts}
			merged[r.ts] = b
		}
		b.Requests = r.count
	}
	for _, r := range pvs {
		b := merged[r.ts]
		if b == nil {
			b = &Bucket{TS: r.ts}
			merged[r.ts] = b
		}
		b.Pageviews = r.count
	}
	step := time.Hour
	if bucket == "day" {
		step = 24 * time.Hour
	}
	start := from.Truncate(step)
	var out []Bucket
	for t := start; !t.After(to); t = t.Add(step) {
		if b := merged[t]; b != nil {
			out = append(out, *b)
		} else {
			out = append(out, Bucket{TS: t})
		}
	}
	return out, nil
}

type bucketCount struct {
	ts    time.Time
	count int64
}

func (s *Store) countByBucket(ctx context.Context, table string, from, to time.Time, bucket string) ([]bucketCount, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(
		`SELECT date_trunc('%s', ts) AS bucket, count(*) FROM %s WHERE ts >= $1 AND ts <= $2 GROUP BY bucket ORDER BY bucket`,
		bucket, table), from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bucketCount
	for rows.Next() {
		var bc bucketCount
		if err := rows.Scan(&bc.ts, &bc.count); err != nil {
			return nil, err
		}
		out = append(out, bc)
	}
	return out, rows.Err()
}

// RecentRequest is one row for the /requests listing.
type RecentRequest struct {
	TS           time.Time
	Host         string
	Method       string
	Path         string
	Status       int
	BytesWritten int64
	DurationMs   int64
	IPHash       string
	UserAgent    string
	IsBot        bool
}

// RecentRequests lists the newest requests, optionally filtered by host
// and status. Returns the page plus the total match count.
func (s *Store) RecentRequests(ctx context.Context, host string, status int, limit, offset int) ([]RecentRequest, int, error) {
	if limit <= 0 {
		limit = 50
	}
	var total int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM requests
		WHERE ($1 = '' OR host = $1) AND ($2 = 0 OR status = $2)`, host, status).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT ts, host, method, path, status, bytes_written, duration_ms,
		ip_hash, user_agent, is_bot FROM requests
		WHERE ($1 = '' OR host = $1) AND ($2 = 0 OR status = $2)
		ORDER BY ts DESC, id DESC LIMIT $3 OFFSET $4`, host, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []RecentRequest
	for rows.Next() {
		var r RecentRequest
		if err := rows.Scan(&r.TS, &r.Host, &r.Method, &r.Path, &r.Status, &r.BytesWritten,
			&r.DurationMs, &r.IPHash, &r.UserAgent, &r.IsBot); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

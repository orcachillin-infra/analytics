package store

import (
	"context"
	"time"
)

// PageviewRow is one beacon hit.
type PageviewRow struct {
	TS        time.Time
	Host      string
	Path      string
	URL       string
	Referer   string
	ViewportW int
	ViewportH int
	ScreenW   int
	ScreenH   int
	Language  string
	UserAgent string
	Browser   string
	OS        string
	IsBot     bool
}

func (s *Store) InsertPageview(ctx context.Context, r PageviewRow) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO pageviews
		(ts, host, path, url, referer, viewport_w, viewport_h, screen_w, screen_h,
		 language, user_agent, browser, os, is_bot)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		r.TS, r.Host, r.Path, r.URL, r.Referer, r.ViewportW, r.ViewportH, r.ScreenW, r.ScreenH,
		r.Language, r.UserAgent, r.Browser, r.OS, r.IsBot)
	return err
}

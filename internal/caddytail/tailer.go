package caddytail

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"syscall"
	"time"

	"git.orcachill.in/max/analytics/internal/store"
)

// Tailer follows a caddy access log file, parsing new lines and inserting
// them into the store in batches. It survives rotation: if the file is
// truncated or replaced (new inode) it restarts from the beginning.
type Tailer struct {
	Path         string
	PollInterval time.Duration
	BatchSize    int
	Salt         string
	Store        *store.Store
	Logger       *slog.Logger

	offset  int64
	inode   uint64
	mtime   time.Time
	partial []byte
}

// Run polls until ctx is cancelled.
func (t *Tailer) Run(ctx context.Context) {
	ticker := time.NewTicker(t.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.poll(ctx)
		}
	}
}

func (t *Tailer) poll(ctx context.Context) {
	info, err := os.Stat(t.Path)
	if err != nil {
		// caddy may not have written a log yet; keep waiting.
		return
	}
	inode := inodeOf(info)
	// rotation: new inode, truncation, or a rewrite that did not grow
	if inode != t.inode || info.Size() < t.offset ||
		(t.offset > 0 && info.Size() <= t.offset && !info.ModTime().Equal(t.mtime)) {
		t.offset = 0
		t.partial = t.partial[:0]
		t.inode = inode
		t.mtime = info.ModTime()
	}
	if info.Size() == t.offset {
		t.mtime = info.ModTime()
		return
	}
	f, err := os.Open(t.Path)
	if err != nil {
		t.log().Error("open access log", "path", t.Path, "error", err)
		return
	}
	defer f.Close()
	if _, err := f.Seek(t.offset, 0); err != nil {
		t.log().Error("seek access log", "error", err)
		return
	}
	data := make([]byte, info.Size()-t.offset)
	if _, err := f.ReadAt(data, t.offset); err != nil && len(data) == 0 {
		t.log().Error("read access log", "error", err)
		return
	}
	t.offset += int64(len(data))
	t.mtime = info.ModTime()
	t.partial = append(t.partial, data...)
	t.consume(ctx)
}

// consume turns complete lines in t.partial into store rows.
func (t *Tailer) consume(ctx context.Context) {
	var batch []store.RequestRow
	flush := func() {
		if len(batch) > 0 {
			if err := t.Store.InsertRequests(ctx, batch); err != nil {
				t.log().Error("insert requests", "error", err)
			}
			batch = batch[:0]
		}
	}
	for {
		i := bytes.IndexByte(t.partial, '\n')
		if i < 0 {
			break
		}
		line := bytes.TrimSpace(t.partial[:i])
		t.partial = t.partial[i+1:]
		if len(line) == 0 {
			continue
		}
		if row, ok := ParseLine(line, t.Salt); ok {
			batch = append(batch, row)
			if len(batch) >= t.BatchSize {
				flush()
			}
		}
	}
	flush()
}

func (t *Tailer) log() *slog.Logger {
	if t.Logger != nil {
		return t.Logger
	}
	return slog.Default()
}

func inodeOf(info os.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 0
}

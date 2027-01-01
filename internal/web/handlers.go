package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"git.orcachill.in/max/analytics/internal/store"
	"git.orcachill.in/max/analytics/internal/ua"
)

// dashboardData feeds the overview page.
type dashboardData struct {
	baseData
	RangeKey   string
	RangeLabel string
	Overview   *store.Overview
	Chart      Chart
	Hosts      []store.CountName
	Paths      []store.CountName
	Statuses   []store.CountName
	Referrers  []store.CountName
	Browsers   []store.CountName
	OS         []store.CountName
	Error      string
}

// handleDashboard renders the overview. htmx swaps the whole page on
// range change (hx-target body via the form), plain GET works without js.
func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.renderError(w, r, http.StatusNotFound, "nothing lives at that path.")
		return
	}
	if r.Method != http.MethodGet {
		s.renderError(w, r, http.StatusMethodNotAllowed, "only GET is supported here.")
		return
	}
	d := dashboardData{baseData: s.base("overview", "overview")}
	d.RangeKey = store.ParseRangeKey(r.URL.Query().Get("range"))
	d.RangeLabel = store.RangeLabel(d.RangeKey)

	from, to, err := store.ParseRange(d.RangeKey, time.Now())
	if err != nil {
		s.renderError(w, r, http.StatusBadRequest, "bad range: "+err.Error())
		return
	}
	ctx := r.Context()
	if o, err := s.store.Overview(ctx, from, to); err != nil {
		s.log.Error("overview", "err", err)
		d.Error = "couldn't read overview: " + err.Error()
	} else {
		d.Overview = &o
		bucket := "hour"
		if to.Sub(from) > 48*time.Hour {
			bucket = "day"
		}
		if buckets, err := s.store.Timeseries(ctx, from, to, bucket); err != nil {
			s.log.Error("timeseries", "err", err)
			d.Error = "couldn't read timeseries: " + err.Error()
		} else {
			d.Chart = ChartFromBuckets(buckets)
		}
	}
	if d.Hosts, err = s.store.Hosts(ctx, from, to, 10); err != nil {
		s.log.Error("hosts", "err", err)
	}
	if d.Paths, err = s.store.Paths(ctx, from, to, 10); err != nil {
		s.log.Error("paths", "err", err)
	}
	if d.Statuses, err = s.store.Statuses(ctx, from, to); err != nil {
		s.log.Error("statuses", "err", err)
	}
	if d.Referrers, err = s.store.Referrers(ctx, from, to, 10); err != nil {
		s.log.Error("referrers", "err", err)
	}
	if d.Browsers, err = s.store.Browsers(ctx, from, to, 10); err != nil {
		s.log.Error("browsers", "err", err)
	}
	if d.OS, err = s.store.OperatingSystems(ctx, from, to, 10); err != nil {
		s.log.Error("os", "err", err)
	}
	s.render(w, "home.html", http.StatusOK, d)
}

// requestsData feeds the /requests listing.
type requestsData struct {
	baseData
	Rows    []store.RecentRequest
	Total   int
	Page    int
	Pages   int
	Limit   int
	Host    string
	Status  int
	PrevURL string
	NextURL string
	Error   string
}

const requestsPageSize = 50

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := requestsData{baseData: s.base("requests", "requests"), Limit: requestsPageSize}
	d.Host = strings.TrimSpace(q.Get("host"))
	if v, err := strconv.Atoi(q.Get("status")); err == nil && v >= 100 && v < 600 {
		d.Status = v
	}
	d.Page = 1
	if v, err := strconv.Atoi(q.Get("page")); err == nil && v > 1 {
		d.Page = v
	}
	offset := (d.Page - 1) * requestsPageSize
	rows, total, err := s.store.RecentRequests(r.Context(), d.Host, d.Status, requestsPageSize, offset)
	if err != nil {
		s.log.Error("recent requests", "err", err)
		d.Error = "couldn't load requests: " + err.Error()
		s.render(w, "requests.html", http.StatusInternalServerError, d)
		return
	}
	d.Rows = rows
	d.Total = total
	d.Pages = max((total+requestsPageSize-1)/requestsPageSize, 1)
	pageURL := func(p int) string {
		vals := url.Values{}
		if d.Host != "" {
			vals.Set("host", d.Host)
		}
		if d.Status != 0 {
			vals.Set("status", strconv.Itoa(d.Status))
		}
		if p > 1 {
			vals.Set("page", strconv.Itoa(p))
		}
		if enc := vals.Encode(); enc != "" {
			return "/requests?" + enc
		}
		return "/requests"
	}
	if d.Page > 1 {
		d.PrevURL = pageURL(d.Page - 1)
	}
	if d.Page < d.Pages {
		d.NextURL = pageURL(d.Page + 1)
	}
	s.render(w, "requests.html", http.StatusOK, d)
}

// beaconPayload is what the injected script sends. ts is client time in
// milliseconds; the server only trusts it if it is close to its own clock.
type beaconPayload struct {
	URL      string `json:"url"`
	Referrer string `json:"referrer"`
	TS       int64  `json:"ts"`
	Viewport []int  `json:"viewport"`
	Screen   []int  `json:"screen"`
	Lang     string `json:"lang"`
}

func (s *Server) handleCollect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var p beaconPayload
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := dec.Decode(&p); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Host == "" || u.Path == "" {
		http.Error(w, "bad url", http.StatusBadRequest)
		return
	}
	now := time.Now().UTC()
	ts := now
	if p.TS > 0 {
		clientTS := time.Unix(p.TS/1000, 0).UTC()
		if clientTS.After(now.Add(-10*time.Minute)) && !clientTS.After(now.Add(10*time.Minute)) {
			ts = clientTS
		}
	}
	userAgent := r.Header.Get("User-Agent")
	if err := s.store.InsertPageview(r.Context(), store.PageviewRow{
		TS:        ts,
		Host:      u.Host,
		Path:      u.Path,
		URL:       p.URL,
		Referer:   p.Referrer,
		ViewportW: pair(p.Viewport, 0),
		ViewportH: pair(p.Viewport, 1),
		ScreenW:   pair(p.Screen, 0),
		ScreenH:   pair(p.Screen, 1),
		Language:  p.Lang,
		UserAgent: userAgent,
		Browser:   ua.Browser(userAgent),
		OS:        ua.OS(userAgent),
		IsBot:     ua.IsBot(userAgent),
	}); err != nil {
		s.log.Error("insert pageview", "err", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func pair(v []int, i int) int {
	if i < len(v) && v[i] > 0 && v[i] < 10000 {
		return v[i]
	}
	return 0
}

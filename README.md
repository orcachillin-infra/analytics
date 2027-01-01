# analytics

self-hosted request + pageview analytics for the caddy instance on dora.
postgres for storage, server-rendered ui on top of `../shared`'s css.

two parts, one caddy snippet:

- **request tracking** — caddy writes a json access log, a small go
  service tails it into postgres
- **pageview beacon** — caddy injects a script into `text/html`
  responses, it sends one pageview per page load via `navigator.sendBeacon`

## how it fits together

```
browser ──> caddy ──> upstream / file_server
                 │
                 ├─ replace_response: inject beacon before </body>
                 ├─ log: json access log -> /var/log/analytics/access.log
                 └─ /__analytics/collect ──> 127.0.0.1:8787 (analytics)
                                              │
                                              ├─ tails the log into postgres
                                              ├─ POST /__analytics/collect
                                              └─ GET / , /requests (ssr ui)
```

the analytics container shares the `/var/lib/analytics/logs` host dir
with the caddy container and reads the log file directly. postgres
runs in the same compose file on dora itself, bound to loopback only.

## what gets recorded

requests (from caddy logs): ts, host, method, uri, path, query, status,
bytes, duration, hashed ip, user agent, coarse browser/os, bot flag,
referer, proto. raw ips are never stored — only a salted sha256
truncated to 8 bytes.

pageviews (from the beacon): url, referer, ts, viewport, screen,
language, user agent, coarse browser/os, bot flag. no cookies, no
session id. the beacon checks `navigator.doNotTrack` and stays quiet.

retention defaults to 90 days (`ANALYTICS_RETENTION_DAYS`, 0 disables).

## web ui

- **`/` overview** — stat cards, a server-rendered svg chart of
  requests vs pageviews (hourly, daily for ranges over 48h), plus
  bar/table breakdowns for hosts, paths, statuses, referrers, browsers
  and os. range picker is a plain GET form; htmx swaps the page when
  js is present.
- **`/requests`** — the newest requests, filterable by host and status,
  paginated.
- themes — sidebar picker over every theme in `shared/themes.txt`,
  stored in `localStorage["analytics.theme"]`, default `ocean`.

the ui is `html/template` + htmx + `shared.css` vendored under
`internal/web/static/` (re-copy from `../shared/dist` when it changes),
plus `app.css`/`app.js` for layout and the theme picker. the chart
component itself lives in `../shared/src/components/_charts.scss` —
shared had no graph styles before this.

## deploy

### 1. caddy

already patched in `../infra/dora` (local copy):

- `caddy/Dockerfile` — adds `github.com/caddyserver/replace-response`
- `caddy/config/Caddyfile` — `import analytics.caddy`
- `caddy/config/analytics.caddy` — generated snippet, see below
- every `caddy/config/sites/*.caddy` — `import analytics` at the top of
  each block, added with `scripts/ensure-analytics.py`
- `caddy/compose.yml` — `/var/lib/analytics/logs:/var/log/analytics`

note: the live copy on dora (`/etc/komodo/repos/infra-dora`) is ahead
of the local checkout. pull it first, then re-run the script against
its `config/sites` instead of merging blindly.

to patch a fresh checkout:

```sh
cp caddy/analytics.caddy ../infra/dora/caddy/config/
python3 scripts/ensure-analytics.py ../infra/dora/caddy/config/sites
```

### 2. analytics service

on dora, clone this repo and create the host dir:

```sh
mkdir -p /var/lib/analytics/logs
cd <repo>
cp deploy/.env.example deploy/.env   # set ANALYTICS_PG_PASSWORD + ANALYTICS_IP_SALT
docker compose -f deploy/compose.yml up -d --build
```

migrations run automatically on startup (`analytics migrate` also
works standalone).

### 3. dashboard

add a site block, e.g. `caddy/config/sites/analytics.orcachill.in.caddy`:

```caddyfile
analytics.orcachill.in {
	import desec
	import analytics
	reverse_proxy 127.0.0.1:8787
}
```

then run the ensure script again if needed, rebuild caddy, reload it.
the dashboard has no auth — put it behind forward auth or an ip
allowlist if you want it private.

## regenerating the snippet

`caddy/analytics.caddy` is generated from `internal/beacon/beacon.go`.
after changing the beacon, run:

```sh
go run ./cmd/gen-snippet
```

and copy the result into the caddy config dir. do not edit the
generated file by hand.

## caveats

- `replace` buffers the whole html response, so html responses are not
  streamed. non-html, websocket and `text/event-stream` responses are
  untouched (response matcher on `Content-Type: text/html*`).
- pages without a `</body>` tag get no beacon.
- every site gets the beacon, including admin/auth/media apps — that
  was the choice. remove `import analytics` from a block to exempt it
  (it also turns off its access logging).
- multiple caddy loggers write to the same file. caddy opens it with
  append semantics; if you ever see interleaved lines, split the
  snippet per host instead.
- the analytics container runs as root because caddy writes the log
  as `root:0600`.

## dev

```sh
go test ./...   # store + tailer tests need ANALYTICS_TEST_DB_DSN
```

for the db tests, run a throwaway postgres:

```sh
docker run -d --name analytics-pg-test -e POSTGRES_USER=analytics \
  -e POSTGRES_PASSWORD=test -e POSTGRES_DB=analytics \
  -p 127.0.0.1:15432:5432 postgres:17-alpine
ANALYTICS_TEST_DB_DSN='postgres://analytics:test@127.0.0.1:15432/analytics?sslmode=disable' go test ./...
```

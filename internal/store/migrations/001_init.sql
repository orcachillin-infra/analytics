-- 001_init.sql — core schema for analytics.
-- requests: one row per caddy access log entry (raw ip already hashed).
-- pageviews: one row per beacon hit.

CREATE TABLE IF NOT EXISTS requests (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ts            timestamptz NOT NULL,
    host          text NOT NULL DEFAULT '',
    method        text NOT NULL DEFAULT '',
    uri           text NOT NULL DEFAULT '',
    path          text NOT NULL DEFAULT '',
    query         text NOT NULL DEFAULT '',
    status        int NOT NULL DEFAULT 0,
    bytes_written bigint NOT NULL DEFAULT 0,
    duration_ms   int NOT NULL DEFAULT 0,
    ip_hash       text NOT NULL DEFAULT '',
    user_agent    text NOT NULL DEFAULT '',
    browser       text NOT NULL DEFAULT '',
    os            text NOT NULL DEFAULT '',
    is_bot        boolean NOT NULL DEFAULT false,
    referer       text NOT NULL DEFAULT '',
    proto         text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS requests_ts_idx ON requests (ts);
CREATE INDEX IF NOT EXISTS requests_host_ts_idx ON requests (host, ts);

CREATE TABLE IF NOT EXISTS pageviews (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ts         timestamptz NOT NULL,
    host       text NOT NULL DEFAULT '',
    path       text NOT NULL DEFAULT '',
    url        text NOT NULL DEFAULT '',
    referer    text NOT NULL DEFAULT '',
    viewport_w int NOT NULL DEFAULT 0,
    viewport_h int NOT NULL DEFAULT 0,
    screen_w   int NOT NULL DEFAULT 0,
    screen_h   int NOT NULL DEFAULT 0,
    language   text NOT NULL DEFAULT '',
    user_agent text NOT NULL DEFAULT '',
    browser    text NOT NULL DEFAULT '',
    os         text NOT NULL DEFAULT '',
    is_bot     boolean NOT NULL DEFAULT false
);

CREATE INDEX IF NOT EXISTS pageviews_ts_idx ON pageviews (ts);
CREATE INDEX IF NOT EXISTS pageviews_host_ts_idx ON pageviews (host, ts);

// Package config loads analytics settings from environment variables,
// optionally seeded from a .env file.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the full runtime configuration.
type Config struct {
	Addr          string
	DBDSN         string
	LogFile       string
	IPSalt        string
	PollInterval  time.Duration
	RetentionDays int
	BatchSize     int
}

// Load reads .env (or $ANALYTICS_ENV_FILE) without clobbering exported
// variables, then builds a Config from the environment.
func Load() (*Config, error) {
	loadDotEnv()
	// retention 0 disables pruning, so an explicit 0 must survive envInt.
	retention := 90
	if v := os.Getenv("ANALYTICS_RETENTION_DAYS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			retention = n
		}
	}
	c := &Config{
		Addr:          envOr("ANALYTICS_ADDR", "127.0.0.1:8787"),
		DBDSN:         os.Getenv("ANALYTICS_DB_DSN"),
		LogFile:       envOr("ANALYTICS_LOG_FILE", "/var/log/analytics/access.log"),
		IPSalt:        envOr("ANALYTICS_IP_SALT", "change-me"),
		PollInterval:  time.Duration(envInt("ANALYTICS_POLL_MS", 500)) * time.Millisecond,
		RetentionDays: retention,
		BatchSize:     envInt("ANALYTICS_BATCH_SIZE", 200),
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 500 * time.Millisecond
	}
	if c.BatchSize < 1 {
		c.BatchSize = 200
	}
	return c, nil
}

// RequireDB checks that a postgres DSN is configured.
func (c *Config) RequireDB() error {
	if c.DBDSN == "" {
		return fmt.Errorf("ANALYTICS_DB_DSN is not set")
	}
	return nil
}

func loadDotEnv() {
	path := os.Getenv("ANALYTICS_ENV_FILE")
	if path == "" {
		path = ".env"
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

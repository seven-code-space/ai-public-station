package config

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Addr                 string
	Environment          string
	DatabasePath         string
	SiteURL              string
	AdminUsername        string
	AdminInitialPassword string
	SessionSecret        string
	SessionSecure        bool
	VisitorHashSalt      string
}

func Load() (Config, error) {
	loadDotEnv(`.env`)
	cfg := Config{
		Addr:                 env(`APP_ADDR`, `127.0.0.1:8080`),
		Environment:          env(`APP_ENV`, `development`),
		DatabasePath:         env(`DATABASE_PATH`, `./data/ai-public-station.db`),
		SiteURL:              strings.TrimRight(env(`SITE_URL`, `https://example.com`), `/`),
		AdminUsername:        env(`ADMIN_USERNAME`, `admin`),
		AdminInitialPassword: os.Getenv(`ADMIN_INITIAL_PASSWORD`),
		SessionSecret:        os.Getenv(`SESSION_SECRET`),
		SessionSecure:        env(`SESSION_SECURE`, `false`) == `true`,
		VisitorHashSalt:      os.Getenv(`VISITOR_HASH_SALT`),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	parsed, err := url.ParseRequestURI(c.SiteURL)
	if err != nil || (parsed.Scheme != `http` && parsed.Scheme != `https`) || parsed.Host == `` {
		return fmt.Errorf(`SITE_URL must be an absolute http or https URL`)
	}
	if strings.TrimSpace(c.Addr) == `` || strings.ContainsAny(c.Addr, "\r\n") {
		return errors.New(`APP_ADDR is invalid`)
	}
	if c.DatabasePath == `` {
		return errors.New(`DATABASE_PATH is required`)
	}
	if len(c.SessionSecret) < 32 {
		return errors.New(`SESSION_SECRET must contain at least 32 characters`)
	}
	if c.VisitorHashSalt == `` {
		return errors.New(`VISITOR_HASH_SALT is required`)
	}
	if c.AdminUsername == `` {
		return errors.New(`ADMIN_USERNAME is required`)
	}
	return nil
}

func loadDotEnv(path string) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == `` || strings.HasPrefix(line, `#`) {
			continue
		}
		key, value, ok := strings.Cut(line, `=`)
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "'\"")
		if key != `` && os.Getenv(key) == `` {
			_ = os.Setenv(key, value)
		}
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != `` {
		return value
	}
	return fallback
}

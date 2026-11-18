// Package config loads ShipGuard runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all runtime settings for the ShipGuard service.
type Config struct {
	// Addr is the listen address for the HTTP server, e.g. ":8080".
	Addr string
	// DBPath is the filesystem path to the SQLite database file.
	DBPath string
	// AdminToken is the shared token used for admin endpoints.
	AdminToken string
	// DefaultTeam is used when a check request does not name a team.
	DefaultTeam string
	// ReadHeaderTimeout guards the server against slowloris requests.
	ReadHeaderTimeout time.Duration
}

// Defaults returns a Config populated with sensible local-dev defaults.
func Defaults() Config {
	return Config{
		Addr:              ":8080",
		DBPath:            "shipguard.db",
		AdminToken:        "",
		DefaultTeam:       "",
		ReadHeaderTimeout: 5 * time.Second,
	}
}

// FromEnv builds a Config from environment variables, falling back to
// Defaults() for anything unset.
func FromEnv() (Config, error) {
	cfg := Defaults()

	if v := os.Getenv("SHIPGUARD_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("SHIPGUARD_DB"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("SHIPGUARD_TOKEN"); v != "" {
		cfg.AdminToken = v
	}
	if v := os.Getenv("SHIPGUARD_DEFAULT_TEAM"); v != "" {
		cfg.DefaultTeam = v
	}
	if v := os.Getenv("SHIPGUARD_READ_HEADER_TIMEOUT_MS"); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil || ms <= 0 {
			return cfg, fmt.Errorf("SHIPGUARD_READ_HEADER_TIMEOUT_MS: invalid value %q", v)
		}
		cfg.ReadHeaderTimeout = time.Duration(ms) * time.Millisecond
	}

	return cfg, cfg.Validate()
}

// Validate checks that the configuration is internally consistent.
func (c Config) Validate() error {
	if c.Addr == "" {
		return fmt.Errorf("addr must not be empty")
	}
	if c.DBPath == "" {
		return fmt.Errorf("db path must not be empty")
	}
	if c.ReadHeaderTimeout <= 0 {
		return fmt.Errorf("read header timeout must be positive")
	}
	return nil
}

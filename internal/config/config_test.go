package config

import (
	"os"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	d := Defaults()
	if d.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", d.Addr)
	}
	if d.DBPath != "shipguard.db" {
		t.Errorf("DBPath = %q, want shipguard.db", d.DBPath)
	}
	if d.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", d.ReadHeaderTimeout)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	os.Setenv("SHIPGUARD_ADDR", ":9090")
	os.Setenv("SHIPGUARD_DB", "/tmp/test.db")
	os.Setenv("SHIPGUARD_TOKEN", "secret123")
	os.Setenv("SHIPGUARD_DEFAULT_TEAM", "team-alpha")
	os.Setenv("SHIPGUARD_READ_HEADER_TIMEOUT_MS", "2500")
	defer func() {
		os.Unsetenv("SHIPGUARD_ADDR")
		os.Unsetenv("SHIPGUARD_DB")
		os.Unsetenv("SHIPGUARD_TOKEN")
		os.Unsetenv("SHIPGUARD_DEFAULT_TEAM")
		os.Unsetenv("SHIPGUARD_READ_HEADER_TIMEOUT_MS")
	}()

	cfg, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if cfg.Addr != ":9090" {
		t.Errorf("Addr = %q, want :9090", cfg.Addr)
	}
	if cfg.DBPath != "/tmp/test.db" {
		t.Errorf("DBPath = %q, want /tmp/test.db", cfg.DBPath)
	}
	if cfg.AdminToken != "secret123" {
		t.Errorf("AdminToken = %q, want secret123", cfg.AdminToken)
	}
	if cfg.DefaultTeam != "team-alpha" {
		t.Errorf("DefaultTeam = %q, want team-alpha", cfg.DefaultTeam)
	}
	if cfg.ReadHeaderTimeout != 2500*time.Millisecond {
		t.Errorf("ReadHeaderTimeout = %v, want 2500ms", cfg.ReadHeaderTimeout)
	}
}

func TestFromEnvInvalidTimeout(t *testing.T) {
	os.Setenv("SHIPGUARD_READ_HEADER_TIMEOUT_MS", "not-a-number")
	defer os.Unsetenv("SHIPGUARD_READ_HEADER_TIMEOUT_MS")

	_, err := FromEnv()
	if err == nil {
		t.Fatal("expected error for invalid timeout")
	}
}

func TestValidateEmptyAddr(t *testing.T) {
	cfg := Defaults()
	cfg.Addr = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty addr")
	}
}

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultTTLAndSafeForLog(t *testing.T) {
	cfg := Default()
	if cfg.HTTP.Addr != "0.0.0.0:8080" || cfg.OnlineConf.GRPCAddr != ":9093" {
		t.Fatalf("Default() = %+v", cfg)
	}
	if ttl, err := cfg.Redis.TTLDuration(); err != nil || ttl != 720*time.Hour {
		t.Fatalf("TTLDuration() = %v, %v", ttl, err)
	}
	cfg.Redis.SessionTTL = "not-duration"
	if _, err := cfg.Redis.TTLDuration(); err == nil {
		t.Fatal("TTLDuration() must reject invalid duration")
	}
	cfg.DatabaseURL = "postgres://secret"
	cfg.SMTP.Username = "mailer"
	cfg.SMTP.Password = "password"
	cfg.Redis.Password = "redis-password"
	safe := cfg.SafeForLog()
	if safe.DatabaseURL != "*hiden*" || safe.SMTP.Username != "*hiden*" || safe.SMTP.Password != "*hiden*" || safe.Redis.Password != "*hiden*" {
		t.Fatalf("SafeForLog() leaked secret: %+v", safe)
	}
	if redactIfSet("") != "" || redactIfSet("value") != "*hiden*" {
		t.Fatal("redactIfSet() returned unexpected value")
	}
}

func TestLoadFromFileAndEnvironment(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	if err = os.Mkdir(filepath.Join(temp, "deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(temp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	config := `
http:
  addr: ":8089"
frontend:
  origin: ""
  url: "https://nexly.test"
media:
  dir: "/tmp/media"
  public_url: "/api/media"
logging:
  mode: ""
local:
  is_local: true
  frontend_local:
    origin: "http://localhost:8001"
    url: "http://localhost:8001"
  smtp:
    logo_url: "http://localhost/logo.svg"
redis:
  addr: "redis:6379"
  db: 2
  session_ttl: "1h"
onlineconf:
  http_addr: ":8085"
  grpc_addr: ":9093"
`
	if err = os.WriteFile(filepath.Join(temp, "deploy", "config.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"POSTGRES_DB": "nexly", "POSTGRES_APP_USER": "user", "POSTGRES_APP_PASSWORD": "password", "POSTGRES_HOST": "postgres", "POSTGRES_PORT": "5432",
		"SMTP_HOST": "smtp", "SMTP_PORT": "25", "SMTP_USERNAME": "mailer", "SMTP_PASSWORD": "smtp-password", "SMTP_FROM": "no-reply@nexly.test", "SMTP_FROM_NAME": "Nexly",
		"REDIS_PASSWORD": "redis-password", "ONLINECONF_ADMIN_LOGIN": "admin", "ONLINECONF_ADMIN_PASSWORD": "admin-password", "ONLINECONF_INTERNAL_TOKEN": "internal-token",
	} {
		t.Setenv(key, value)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres://user:password@postgres:5432/nexly?sslmode=disable" || cfg.Frontend.Origin != "http://localhost:8001" || cfg.SMTP.LogoURL != "http://localhost/logo.svg" || cfg.Logging.Mode != "prod" {
		t.Fatalf("Load() unexpected config: %+v", cfg)
	}
	if cfg.OnlineConf.BootstrapAdminLogin != "admin" || cfg.OnlineConf.InternalToken != "internal-token" || cfg.Redis.Password != "redis-password" {
		t.Fatalf("Load() did not load secrets: %+v", cfg)
	}
}

func TestLoadRejectsMissingRequiredFields(t *testing.T) {
	t.Setenv("POSTGRES_APP_USER", "kvmm_app")
	t.Setenv("POSTGRES_APP_PASSWORD", "test-password")
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	if err = os.Mkdir(filepath.Join(temp, "deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(temp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "read config") {
		t.Fatalf("Load() without file = %v", err)
	}
	if err = os.WriteFile(filepath.Join(temp, "deploy", "config.yml"), []byte("media:\n  dir: ''\n  public_url: ''\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "media.dir") {
		t.Fatalf("Load() without media = %v", err)
	}
}

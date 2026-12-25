package platform

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigFromYAML(t *testing.T) {
	example, err := os.ReadFile("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("k", 32)
	config := strings.NewReplacer(
		"verification_reviewers: []", "verification_reviewers: [one@example.org, two@example.org]",
		"REPLACE_WITH_OPENSSL_RAND_BASE64_32", base64.StdEncoding.EncodeToString([]byte(key)),
		"session_token: \"\"", "session_token: test-session-token",
		"enabled: false", "enabled: true",
	).Replace(string(example))
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEAMUP_POSTGRES_DSN", "legacy-env-value")
	t.Setenv("TEAMUP_SMS_TOKEN", "legacy-env-value")
	cfg, err := LoadConfig(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdminWebsite != "http://localhost:5174" {
		t.Fatal("admin site not loaded")
	}
	if len(cfg.VerificationReviewers) != 2 || cfg.VerificationReviewers[1] != "two@example.org" {
		t.Fatal("review recipients not loaded")
	}
	withBot := strings.Replace(config, `app_id: ""`, `app_id: "123456"`, 1)
	if err := os.WriteFile(path, []byte(withBot), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path, true); err == nil {
		t.Fatal("incomplete bot configuration accepted")
	}
	withBot = strings.Replace(withBot, `app_secret: ""`, `app_secret: "test-only"`, 1)
	if err := os.WriteFile(path, []byte(withBot), 0o600); err != nil {
		t.Fatal(err)
	}
	if bot, err := LoadConfig(path, true); err != nil || bot.QQBot.AppID != "123456" {
		t.Fatal("bot configuration not loaded", err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(config, "one@example.org", "invalid", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path, true); err == nil {
		t.Fatal("invalid reviewer email accepted")
	}
	if !strings.Contains(cfg.Postgres, "@localhost:5432/teamup") || cfg.SMS.Token != "YOUR_SMS_GATEWAY_TOKEN" ||
		cfg.Mail.Mode != "smtp" || cfg.Mail.Host != "smtp.example.com" || cfg.Mail.Port != 465 {
		t.Fatal("expected database, SMS and mail settings from YAML")
	}
	if string(cfg.DataKey) != key || cfg.S3.SessionToken != "test-session-token" {
		t.Fatal("expected decoded data key and S3 session token from YAML")
	}
	if !cfg.Trace.Enabled || cfg.Trace.Endpoint != "http://localhost:4318/v1/traces" {
		t.Fatal("expected OTLP settings from YAML")
	}

	if _, err := LoadConfig("../../deploy/local/config.yaml", true); err != nil {
		t.Fatalf("invalid Compose application config: %v", err)
	}
}

func TestOptionalAdminWebsite(t *testing.T) {
	data, err := os.ReadFile("../../deploy/local/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	base := strings.Replace(string(data), `admin_website: "http://localhost:5174"`, "", 1)
	path := filepath.Join(t.TempDir(), "config.yaml")
	for _, site := range []string{"", "https://ops.example.org/", "https://ops.example.org/admin", "https://ops.example.org/?id=1", "https://ops.example.org/#page", "https://user@ops.example.org", "ftp://ops.example.org"} {
		config := base
		if site != "" {
			config += "\nadmin_website: " + site + "\n"
		}
		if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadConfig(path, true)
		wantOK := site == "" || site == "https://ops.example.org/"
		if (err == nil) != wantOK || (wantOK && cfg.AdminWebsite != site) {
			t.Errorf("admin_website %q: %v", site, err)
		}
	}
}

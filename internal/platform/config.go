package platform

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/go-playground/validator/v10"
	"go.yaml.in/yaml/v3"
)

type Config struct {
	Listen                string   `yaml:"listen" validate:"required"`
	Node                  int64    `yaml:"snowflake_node" validate:"min=0,max=1023"`
	Origins               []string `yaml:"origins" validate:"dive,url"`
	Website               string   `yaml:"website" validate:"omitempty,http_url"`
	AdminWebsite          string   `yaml:"admin_website" validate:"omitempty,http_url"`
	VerificationReviewers []string `yaml:"verification_reviewers" validate:"dive,email"`
	QQBot                 struct {
		AppID     string `yaml:"app_id" validate:"required_with=AppSecret,omitempty,numeric"`
		AppSecret string `yaml:"app_secret" validate:"required_with=AppID"`
	} `yaml:"qq_bot"`
	TrustedProxies []string    `yaml:"trusted_proxies"`
	SingleLogin    bool        `yaml:"single_login"`
	Trace          TraceConfig `yaml:"trace"`
	Postgres       string      `yaml:"postgres_dsn" validate:"required"`
	Redis          string      `yaml:"redis_url" validate:"required"`
	JWTSecret      string      `yaml:"jwt_secret" validate:"min=32"`
	DataKey        []byte      `yaml:"-"`
	DataKeyBase64  string      `yaml:"data_key" validate:"required"`
	SMS            struct {
		URL   string `yaml:"url" validate:"required,http_url"`
		Token string `yaml:"token" validate:"required"`
	} `yaml:"sms"`
	Mail struct {
		Mode     string `yaml:"mode" validate:"required,oneof=log smtp"`
		From     string `yaml:"from" validate:"required,email"`
		FromName string `yaml:"from_name"`
		Host     string `yaml:"host" validate:"required_if=Mode smtp"`
		Port     int    `yaml:"port" validate:"min=0,max=65535"`
		Username string `yaml:"username" validate:"required_if=Mode smtp"`
		Password string `yaml:"password" validate:"required_if=Mode smtp"`
		TLS      string `yaml:"tls" validate:"omitempty,oneof=ssl starttls none"`
	} `yaml:"mail"`
	S3 struct {
		URL          string `yaml:"url" validate:"required,http_url"`
		Bucket       string `yaml:"bucket" validate:"required"`
		Region       string `yaml:"region"`
		Access       string `yaml:"access_key" validate:"required"`
		Secret       string `yaml:"secret_key" validate:"required"`
		SessionToken string `yaml:"session_token"`
		PathStyle    bool   `yaml:"path_style"`
	} `yaml:"s3"`
}

type TraceConfig struct {
	Enabled  bool              `yaml:"enabled"`
	Endpoint string            `yaml:"endpoint" validate:"required_if=Enabled true,omitempty,http_url"`
	Headers  map[string]string `yaml:"headers"`
}

func LoadConfig(path string, serve bool) (Config, error) {
	c := Config{Listen: ":8080"}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("invalid YAML configuration")
	}
	v := validator.New()
	if !serve {
		return c, v.StructPartial(c, "Postgres", "Node")
	}
	if err := v.Struct(c); err != nil {
		return c, err
	}
	if c.AdminWebsite != "" {
		site, err := url.Parse(c.AdminWebsite)
		if err != nil || site.Hostname() == "" || site.User != nil || strings.ContainsAny(c.AdminWebsite, "?#") ||
			(site.EscapedPath() != "" && site.EscapedPath() != "/") {
			return c, fmt.Errorf("admin_website must be an HTTP(S) origin without credentials, path, query or fragment")
		}
	}
	if c.Mail.Mode == "smtp" && c.Mail.Port == 0 {
		return c, fmt.Errorf("mail.port is required when mail.mode is smtp")
	}
	c.DataKey, err = base64.StdEncoding.DecodeString(c.DataKeyBase64)
	if err != nil || len(c.DataKey) != 32 {
		return c, fmt.Errorf("data_key must encode 32 bytes in base64")
	}
	return c, nil
}

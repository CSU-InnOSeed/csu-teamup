package platform

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/go-playground/validator/v10"
	"go.yaml.in/yaml/v3"
)

type Config struct {
	Listen         string   `yaml:"listen" validate:"required"`
	Node           int64    `yaml:"snowflake_node" validate:"min=0,max=1023"`
	Origins        []string `yaml:"origins" validate:"dive,url"`
	TrustedProxies []string `yaml:"trusted_proxies"`
	SingleLogin    bool     `yaml:"single_login"`
	Trace          bool     `yaml:"trace"`
	Postgres       string   `yaml:"-" validate:"required"`
	Redis          string   `yaml:"-" validate:"required"`
	JWTSecret      string   `yaml:"-" validate:"min=32"`
	DataKey        []byte   `yaml:"-" validate:"len=32"`
	SMS            struct {
		URL   string `yaml:"url" validate:"required,http_url"`
		Token string `yaml:"-" validate:"required"`
	} `yaml:"sms"`
	S3 struct {
		URL          string `yaml:"url" validate:"required,http_url"`
		Bucket       string `yaml:"bucket" validate:"required"`
		Region       string `yaml:"region" validate:"required"`
		Access       string `yaml:"-" validate:"required"`
		Secret       string `yaml:"-" validate:"required"`
		SessionToken string `yaml:"-"`
		PathStyle    bool   `yaml:"path_style"`
	} `yaml:"s3"`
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
	c.Postgres = os.Getenv("TEAMUP_POSTGRES_DSN")
	c.Redis = os.Getenv("TEAMUP_REDIS_URL")
	c.JWTSecret = os.Getenv("TEAMUP_JWT_SECRET")
	c.DataKey, _ = base64.StdEncoding.DecodeString(os.Getenv("TEAMUP_DATA_KEY"))
	c.SMS.Token = os.Getenv("TEAMUP_SMS_TOKEN")
	c.S3.Access = os.Getenv("TEAMUP_S3_ACCESS_KEY")
	c.S3.Secret = os.Getenv("TEAMUP_S3_SECRET_KEY")
	c.S3.SessionToken = os.Getenv("TEAMUP_S3_SESSION_TOKEN")
	v := validator.New()
	if !serve {
		return c, v.StructPartial(c, "Postgres", "Node")
	}
	return c, v.Struct(c)
}

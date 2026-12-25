package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"csu-teamup/internal/bootstrap"
	accountstore "csu-teamup/internal/modules/account/infrastructure"
	assetstore "csu-teamup/internal/modules/asset/infrastructure"
	notificationstore "csu-teamup/internal/modules/notification/infrastructure"
	"csu-teamup/internal/platform"
	"csu-teamup/internal/platform/postgres"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/bwmarrin/snowflake"
	"github.com/gin-gonic/gin"
	"golang.org/x/term"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("teamup stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	configPath := flag.String("config", "config.yaml", "configuration file")
	admin := flag.String("bootstrap-admin", "", "create initial administrator and exit")
	migrate := flag.Bool("migrate", false, "apply database migrations and exit")
	flag.Parse()

	cfg, err := platform.LoadConfig(*configPath, !*migrate && *admin == "")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := postgres.OpenPostgres(cfg.Postgres)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	migration, cancel := context.WithTimeout(ctx, 45*time.Second)
	err = bootstrap.Migrate(migration, db)
	cancel()
	if err != nil {
		return fmt.Errorf("migrate PostgreSQL: %w", err)
	}
	if *migrate {
		return nil
	}
	node, err := snowflake.NewNode(cfg.Node)
	if err != nil {
		return err
	}
	deps := bootstrap.Dependencies{DB: db, Node: node, Secret: []byte(cfg.JWTSecret), DataKey: cfg.DataKey, SingleLogin: cfg.SingleLogin}
	deps.Website = cfg.Website
	deps.AdminWebsite = cfg.AdminWebsite
	deps.VerificationReviewers = cfg.VerificationReviewers
	if deps.Website == "" && len(cfg.Origins) > 0 {
		deps.Website = cfg.Origins[0]
	}
	if *admin != "" {
		fmt.Fprint(os.Stderr, "Initial administrator password(12-72 letters): ")
		password, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		defer clear(password)
		row, err := bootstrap.Assemble(deps).Account.BootstrapAdmin(ctx, *admin, string(password))
		if err != nil {
			return err
		}
		log.Info("initial administrator created", "admin_id", row.ID)
		return nil
	}
	cache, err := platform.OpenRedis(cfg.Redis)
	if err != nil {
		return errors.New("connect to Redis")
	}
	defer cache.Client.Close()
	endpoint, err := url.Parse(cfg.S3.URL)
	if err != nil {
		return errors.New("invalid S3 endpoint")
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	deps.Redis = cache
	if cfg.QQBot.AppID != "" {
		deps.QQ = notificationstore.NewQQBot(cfg.QQBot.AppID, cfg.QQBot.AppSecret, client)
	}
	deps.SMS = accountstore.SMS{URL: cfg.SMS.URL, Token: cfg.SMS.Token, Client: client}
	switch cfg.Mail.Mode {
	case "smtp":
		deps.Mail = accountstore.SMTP{Addr: net.JoinHostPort(cfg.Mail.Host, strconv.Itoa(cfg.Mail.Port)), Username: cfg.Mail.Username,
			Password: cfg.Mail.Password, From: cfg.Mail.From, FromName: cfg.Mail.FromName}
	default:
		deps.Mail = accountstore.LogMail{Log: log}
	}
	deps.Objects = assetstore.S3{Endpoint: endpoint, Bucket: cfg.S3.Bucket, Region: cfg.S3.Region, PathStyle: cfg.S3.PathStyle, Client: client,
		Credentials: aws.Credentials{AccessKeyID: cfg.S3.Access, SecretAccessKey: cfg.S3.Secret, SessionToken: cfg.S3.SessionToken}}
	shutdownTrace, err := platform.Telemetry(ctx, cfg.Trace)
	if err != nil {
		return errors.New("initialize tracing")
	}
	defer func() {
		final, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTrace(final); err != nil {
			log.Warn("trace shutdown failed")
		}
	}()
	gin.SetMode(gin.ReleaseMode)
	modules := bootstrap.Assemble(deps)
	api := &bootstrap.Server{Modules: modules, Log: log, Origins: cfg.Origins, Proxies: cfg.TrustedProxies, Ready: func(ctx context.Context) error {
		if err := pool.PingContext(ctx); err != nil {
			return err
		}
		return cache.Ping(ctx)
	}}
	router, err := api.Router()
	if err != nil {
		return err
	}
	server := &http.Server{Addr: cfg.Listen, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 35 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 90 * time.Second}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	stopped := make(chan struct{})
	go func() { defer close(stopped); modules.RunJobs(ctx, log) }()
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	log.Info("HTTP server listening", "address", listener.Addr().String())
	select {
	case err := <-result:
		stop()
		<-stopped
		return err
	case <-ctx.Done():
		final, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := server.Shutdown(final)
		<-stopped
		return err
	}
}

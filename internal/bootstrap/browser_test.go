package bootstrap_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"csu-teamup/internal/bootstrap"
	accounts "csu-teamup/internal/modules/account/application"
	account "csu-teamup/internal/modules/account/domain"
	campus "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/platform"
	"csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"github.com/bwmarrin/snowflake"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// TestBrowserAPI is compiled only in the test executable. Control messages
// travel over stdin and stdout. There are no test routes on the HTTP router.
func TestBrowserAPI(t *testing.T) {
	dsn := os.Getenv("TEAMUP_E2E_DATABASE")
	if dsn == "" {
		t.Skip("started by the frontend Playwright fixture")
	}
	addr := os.Getenv("TEAMUP_E2E_API")
	pg, err := url.Parse(dsn)
	if err != nil || !local(pg.Hostname()) || !regexp.MustCompile(`^/teamup_e2e_[a-f0-9]{16}$`).MatchString(pg.Path) || !regexp.MustCompile(`^127\.0\.0\.1:[0-9]+$`).MatchString(addr) {
		t.Fatal("expected a fresh loopback E2E database and API")
	}
	redisURL, err := url.Parse(os.Getenv("TEAMUP_E2E_REDIS"))
	if err != nil || !local(redisURL.Hostname()) {
		t.Fatal("expected loopback E2E Redis")
	}
	db, err := postgres.OpenPostgres(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name != strings.TrimPrefix(pg.Path, "/") || db.Migrator().HasTable("users") {
		t.Fatal("refusing to use a non-empty or mismatched database")
	}
	ctx := t.Context()
	if err := bootstrap.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	cache, err := platform.OpenRedis(redisURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Client.Close()
	if err = cache.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	kv := &browserCache{redis: cache, prefix: name + ":"}
	defer kv.close(ctx)
	node, err := snowflake.NewNode(12)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 64)
	if _, err = rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	mail := &testMailbox{Proofs: map[string]string{}, Notices: []map[string]string{}}
	website := os.Getenv("TEAMUP_E2E_SITE")
	modules := bootstrap.Assemble(bootstrap.Dependencies{DB: db, Node: node, Redis: kv, Secret: secret[:32], DataKey: secret[32:], Website: website,
		Mail: mail, SMS: mail, Objects: &testFiles{}})
	seedBrowser(t, db)
	gin.SetMode(gin.TestMode)
	api := bootstrap.Server{Modules: modules, Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})), Origins: []string{website}, Ready: cache.Ping}
	router, err := api.Router()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: router, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(listener) }()
	defer srv.Close()
	output := json.NewEncoder(os.Stdout)
	_ = output.Encode(map[string]bool{"ready": true})
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		if strings.HasPrefix(scan.Text(), "calendar:") {
			at, err := time.Parse(time.RFC3339Nano, strings.TrimPrefix(scan.Text(), "calendar:"))
			if err == nil {
				err = modules.Recruitment.MaintainCalendar(db, at)
			}
			if err != nil {
				_ = output.Encode(map[string]string{"error": err.Error()})
			} else {
				_ = output.Encode(map[string]bool{"ok": true})
			}
			continue
		}
		switch scan.Text() {
		case "mail-down", "mail-up":
			mail.mu.Lock()
			mail.down = scan.Text() == "mail-down"
			mail.mu.Unlock()
			_ = output.Encode(map[string]bool{"ok": true})
		case "expire-reset":
			kv.keys.Range(func(k, _ any) bool {
				key := k.(string)
				if strings.Contains(key, ":reset:") {
					_ = cache.Delete(ctx, key)
				}
				return true
			})
			_ = output.Encode(map[string]bool{"ok": true})
		case "mail":
			mail.mu.Lock()
			_ = output.Encode(mail)
			mail.mu.Unlock()
		case "jobs":
			if err := modules.Maintain(ctx); err != nil {
				_ = output.Encode(map[string]string{"error": err.Error()})
			} else {
				_ = output.Encode(map[string]bool{"ok": true})
			}
		case "stop":
			return
		default:
			t.Fatal("unsupported browser fixture command")
		}
	}
}
func local(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }

type testFiles struct{ sync.Map }

func (f *testFiles) Put(_ context.Context, key, _ string, b []byte) error {
	f.Store(key, bytes.Clone(b))
	return nil
}
func (f *testFiles) Get(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := f.Load(key)
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b.([]byte))), nil
}
func (f *testFiles) Delete(_ context.Context, key string) error { f.Map.Delete(key); return nil }

type testMailbox struct {
	down    bool
	mu      sync.Mutex
	Proofs  map[string]string   `json:"proofs"`
	Notices []map[string]string `json:"notices"`
}

func (m *testMailbox) Send(_ context.Context, to, code, _, challenge string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Proofs[challenge] = code
	m.Proofs[to] = code
	return nil
}
func (m *testMailbox) SendNotice(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return fmt.Errorf("test delivery interrupted")
	}
	m.Notices = append(m.Notices, map[string]string{"to": to, "subject": subject, "body": body})
	return nil
}

// Isolate even rate limits and tickets. Cleanup only ever touches keys
// written with this fixture's random database name.
type browserCache struct {
	redis  *platform.Redis
	prefix string
	keys   sync.Map
}

func (c *browserCache) key(k string) string { key := c.prefix + k; c.keys.Store(key, true); return key }
func (c *browserCache) Eval(ctx context.Context, source string, keys, args []string) (int64, error) {
	scoped := make([]string, len(keys))
	for i, k := range keys {
		scoped[i] = c.key(k)
	}
	return c.redis.Eval(ctx, source, scoped, args)
}
func (c *browserCache) Set(ctx context.Context, key, val string, ttl int64) error {
	return c.redis.Set(ctx, c.key(key), val, ttl)
}
func (c *browserCache) Get(ctx context.Context, key string) (string, error) {
	return c.redis.Get(ctx, c.key(key))
}
func (c *browserCache) Take(ctx context.Context, key string) (string, error) {
	return c.redis.Take(ctx, c.key(key))
}
func (c *browserCache) Delete(ctx context.Context, key string) error {
	return c.redis.Delete(ctx, c.key(key))
}
func (c *browserCache) close(ctx context.Context) {
	c.keys.Range(func(key, _ any) bool { _ = c.redis.Delete(ctx, key.(string)); return true })
}

func seedBrowser(t *testing.T, db *gorm.DB) {
	t.Helper()
	add := func(v any) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	hash, err := accounts.PasswordHash("Test-only-2026")
	if err != nil {
		t.Fatal(err)
	}
	for index, roles := range [][]string{{"SYSTEM", "MODERATOR", "USER_ADMIN", "VERIFIER"}, {"VERIFIER"}} {
		id := shared.ID(index + 1)
		add(&account.Admin{ID: id, Username: fmt.Sprintf("reviewer%d", id), Status: "ACTIVE", PasswordHash: hash, AuthVersion: 1})
		for _, role := range roles {
			add(&account.AdminRole{AdminID: id, RoleCode: role})
		}
	}
	add(&campus.City{ID: 2001, Name: "星沙市", Enabled: true})
	add(&campus.City{ID: 2002, Name: "南江市", Enabled: true})
	for i := range 3 {
		school, city := shared.ID(3001+i), shared.ID(2001+i/2)
		add(&campus.School{ID: school, Name: []string{"麓山大学", "星沙理工", "南江学院"}[i], Enabled: true})
		add(&campus.Campus{ID: school + 1000, Name: "本部", CityID: city, SchoolID: school, Enabled: true})
	}
	for i, nick := range []string{"陈队长", "陆同学", "宋同学", "程同学", "郭同学", "艾同学", "新同学"} {
		id := shared.ID(101 + i)
		name := fmt.Sprintf("student%d", i+1)
		email := name + "@example.test"
		add(&account.User{ID: id, Username: &name, Email: &email, Nickname: nick, PasswordHash: hash, Agreement: "test", Status: "ACTIVE", AuthVersion: 1, Bio: "周末有空，欢迎联系", Skills: []string{"摄影", "后卫"}, Interests: []string{"足球", "自习"}})
		if i == 6 {
			continue
		}
		school := shared.ID(3001)
		if i >= 4 {
			school = shared.ID(3002 + i - 4)
		}
		city := shared.ID(2001)
		if i == 5 {
			city++
		}
		now := time.Now()
		v := campus.Verification{ID: id + 1000, UserID: id, SchoolID: school, CampusID: school + 1000, Version: 1, Status: "APPROVED", StudentDigest: name, DecidedAt: &now, ReviewBy: now}
		add(&v)
		add(&campus.Identity{UserID: id, SchoolID: school, CampusID: school + 1000, CityID: city, StudentDigest: name, ValidUntil: now.AddDate(2, 0, 0), VerificationID: v.ID})
	}
}

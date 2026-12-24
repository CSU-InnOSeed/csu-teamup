package bootstrap_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"csu-teamup/internal/bootstrap"
	accountstore "csu-teamup/internal/modules/account/infrastructure"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	assetstore "csu-teamup/internal/modules/asset/infrastructure"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/platform"
	"csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/platform/security"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/bwmarrin/snowflake"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var testConfig = flag.String("teamup.test-config", "", "YAML configuration for disposable integration services")

type recordedMail struct {
	reviewRecipients *[]string
	mu               *sync.Mutex
	proofs           map[string]string
	notices          *[]string
}

func (m recordedMail) SendNotice(_ context.Context, to string, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reviewRecipients != nil && subject == "麓伴 · 收到新的校园认证申请" {
		*m.reviewRecipients = append(*m.reviewRecipients, to)
	}
	if m.notices != nil {
		*m.notices = append(*m.notices, subject+" "+body)
	}
	return nil
}

func (m recordedMail) Send(_ context.Context, _ string, code, _, challenge string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.proofs[challenge] = code
	return nil
}

func TestStudentAndAdminJourney(t *testing.T) {
	if *testConfig == "" {
		t.Skip("pass -teamup.test-config with disposable PostgreSQL and Redis connections")
	}
	cfg, err := platform.LoadConfig(*testConfig, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Redis == "" {
		t.Fatal("test configuration requires redis_url")
	}

	// Simulate the external HTTP dependencies, with real PostgreSQL and Redis.
	var mu sync.Mutex
	proofs := make(map[string]string)
	var deliveries []string
	var reviewRecipients []string
	reviewers := []string{"a@example.org", "b@example.org", "c@example.org", "d@example.org", "e@example.org"}
	files := make(map[string][]byte)
	failDelete := false
	providers := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/send" {
			var message map[string]string
			if r.Header.Get("Authorization") != "Bearer integration-only" || json.NewDecoder(r.Body).Decode(&message) != nil {
				w.WriteHeader(400)
				return
			}
			proofs[message["challenge_id"]] = message["code"]
			if strings.HasSuffix(message["phone"], "0099") {
				w.WriteHeader(503)
				return
			}
			w.WriteHeader(202)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/private/teamup/assets/") || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case "PUT":
			files[r.URL.Path], _ = io.ReadAll(r.Body)
			w.WriteHeader(200)
		case "GET":
			if data, ok := files[r.URL.Path]; ok {
				_, _ = w.Write(data)
			} else {
				w.WriteHeader(404)
			}
		case "DELETE":
			if failDelete {
				w.WriteHeader(503)
				return
			}
			delete(files, r.URL.Path)
			w.WriteHeader(204)
		default:
			w.WriteHeader(405)
		}
	}))
	defer providers.Close()

	ctx := t.Context()
	db, err := postgres.OpenPostgres(cfg.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for range 2 {
		if err := bootstrap.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	cache, err := platform.OpenRedis(cfg.Redis)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Client.Close()
	if err := cache.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	kv := &testCache{redis: cache, prefix: "teamup_it_" + rand.Text() + ":"}
	defer kv.close(ctx)
	node, err := snowflake.NewNode(13)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := url.Parse(providers.URL)
	if err != nil {
		t.Fatal(err)
	}
	modules := bootstrap.Assemble(bootstrap.Dependencies{DB: db, Redis: kv, Node: node, Secret: bytes.Repeat([]byte{1}, 32), DataKey: bytes.Repeat([]byte{2}, 32),
		SMS:  accountstore.SMS{URL: providers.URL + "/send", Token: "integration-only", Client: providers.Client()},
		Mail: recordedMail{mu: &mu, proofs: proofs, notices: &deliveries, reviewRecipients: &reviewRecipients}, Website: "https://example.org",
		AdminWebsite: "https://ops.example.org/", VerificationReviewers: append(reviewers, "A@example.org"),
		Objects: assetstore.S3{Endpoint: endpoint, Bucket: "private", Region: "us-east-1", PathStyle: true,
			Credentials: aws.Credentials{AccessKeyID: "test", SecretAccessKey: "test"}, Client: providers.Client()}})
	gin.SetMode(gin.TestMode)
	api := &bootstrap.Server{Modules: modules, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Ready: func(ctx context.Context) error { return cache.Ping(ctx) }}
	router, err := api.Router()
	if err != nil {
		t.Fatal(err)
	}

	hit := func(method, path, token, key string, payload any) *httptest.ResponseRecorder {
		var rd io.Reader
		if payload != nil {
			data, err := json.Marshal(payload)
			if err != nil {
				panic(err)
			}
			rd = bytes.NewReader(data)
		}
		r := httptest.NewRequest(method, path, rd)
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("got %d want %d (%s)", w.Code, status, w.Body.String())
		}
	}
	object := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		check(w, status)
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	array := func(w *httptest.ResponseRecorder, status int) []map[string]any {
		t.Helper()
		check(w, status)
		var v []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	admin := "/admin/api/v1"
	student := "/api/v1"
	check(hit("GET", "/readyz", "", "", nil), 200)
	check(hit("GET", student+"/categories", "", "", nil), 200)
	check(hit("GET", student+"/categories", "", "", nil), 200)
	root, err := modules.Account.BootstrapAdmin(ctx, "integration-admin", "integration-initial-secret")
	if err != nil {
		t.Fatal(err)
	}
	initial := object(hit("POST", admin+"/auth/login", "", "", map[string]any{"username": root.Username, "password": "integration-initial-secret"}), 200)["access_token"].(string)
	check(hit("GET", admin+"/overview", initial, "", nil), 403)
	check(hit("POST", admin+"/auth/password", initial, "", map[string]any{"current_password": "integration-initial-secret", "new_password": "integration-changed-secret"}), 204)
	check(hit("GET", admin+"/overview", initial, "", nil), 401)
	ops := object(hit("POST", admin+"/auth/login", "", "", map[string]any{"username": root.Username, "password": "integration-changed-secret"}), 200)["access_token"].(string)
	check(hit("GET", admin+"/feedback", ops, "", nil), 200)
	for _, role := range []string{"VERIFIER", "MODERATOR", "USER_ADMIN"} {
		check(hit("PUT", fmt.Sprintf("%s/admins/%d/roles/%s", admin, root.ID, role), ops, "", nil), 204)
	}
	city := object(hit("POST", admin+"/cities", ops, "", map[string]any{"name": "测试市", "enabled": true}), 201)["id"].(string)
	school := object(hit("POST", admin+"/schools", ops, "", map[string]any{"name": "测试学校", "enabled": true}), 201)["id"].(string)
	campus := object(hit("POST", admin+"/campuses", ops, "", map[string]any{"name": "测试校区", "school_id": school, "city_id": city, "enabled": true}), 201)["id"].(string)
	otherCity := object(hit("POST", admin+"/cities", ops, "", map[string]any{"name": "外地市", "enabled": true}), 201)["id"].(string)
	otherSchool := object(hit("POST", admin+"/schools", ops, "", map[string]any{"name": "外地学校", "enabled": true}), 201)["id"].(string)
	otherCampus := object(hit("POST", admin+"/campuses", ops, "", map[string]any{"name": "外地校区", "school_id": otherSchool, "city_id": otherCity, "enabled": true}), 201)["id"].(string)

	check(hit("POST", student+"/auth/sms-challenges", "", "", map[string]any{"phone": "13800000099", "purpose": "appeal"}), 422)
	phoneProof := map[string]any{"phone": "13800000099", "challenge_id": "test", "code": "123456"}
	check(hit("POST", student+"/auth/account-appeals/1/status", "", "", phoneProof), 422)
	phoneProof["message"] = "账号被误禁用，请协助恢复使用"
	check(hit("POST", student+"/auth/account-appeals", "", "", phoneProof), 422)
	// Code-only login was replaced by username/email plus password.
	check(hit("POST", student+"/auth/sms-login", "", "", map[string]any{}), 404)
	check(hit("POST", student+"/auth/email-login", "", "", map[string]any{}), 404)
	check(hit("POST", student+"/auth/email-challenges", "", "", map[string]any{"email": "nobody@example.com", "purpose": "login"}), 422)

	clearMailCooldown := func(address string) {
		t.Helper()
		prefix := "teamup:mail:{" + (security.Cipher{Key: bytes.Repeat([]byte{2}, 32)}).Digest(address) + "}:"
		if err := kv.Delete(ctx, prefix+"cooldown"); err != nil {
			t.Fatal(err)
		}
	}
	sendMailCode := func(address, purpose string) (string, string) {
		t.Helper()
		sent := object(hit("POST", student+"/auth/email-challenges", "", "", map[string]any{"email": address, "purpose": purpose}), 201)
		if _, ok := sent["code"]; ok {
			t.Fatal("email verification code included in response")
		}
		mu.Lock()
		code := proofs[sent["challenge_id"].(string)]
		mu.Unlock()
		return sent["challenge_id"].(string), code
	}
	const studentPassword = "integration-student-secret"
	register := func(email, username string) map[string]any {
		t.Helper()
		id, code := sendMailCode(email, "register")
		body := map[string]any{"email": email, "challenge_id": id, "code": code, "username": username,
			"password": studentPassword, "agreement_version": "test"}
		v := object(hit("POST", student+"/auth/register", "", "", body), 200)
		check(hit("POST", student+"/auth/register", "", "", body), 422)
		return v
	}
	login := func(number int) map[string]any {
		username := fmt.Sprintf("student%d", number)
		register(fmt.Sprintf("%s@example.com", username), username)
		return object(hit("POST", student+"/auth/login", "", "", map[string]any{"account": username, "password": studentPassword}), 200)
	}

	t.Run("student password and sessions", func(t *testing.T) {
		const address = "recover@example.com"
		signed := register(address, "recoverself")
		signIn := func(pass string) string {
			return object(hit("POST", student+"/auth/login", "", "", map[string]string{"account": address, "password": pass}), 200)["access_token"].(string)
		}
		second := signIn(studentPassword)
		current := object(hit("POST", student+"/auth/logout-others", second, "", nil), 200)["access_token"].(string)
		check(hit("GET", student+"/me", signed["access_token"].(string), "", nil), 401)
		check(hit("GET", student+"/me", current, "", nil), 200)
		change := map[string]string{"current_password": "wrong", "new_password": "after-change"}
		check(hit("POST", student+"/auth/password-change", current, "", change), 422)
		change["current_password"] = studentPassword
		check(hit("POST", student+"/auth/password-change", current, "", change), 204)
		check(hit("GET", student+"/me", current, "", nil), 401)
		current = signIn("after-change")
		clearMailCooldown(address)
		id, code := sendMailCode(address, "reset")
		reset := map[string]string{"email": address, "challenge_id": id, "code": code, "new_password": "重设密码"}
		check(hit("POST", student+"/auth/password-reset", "", "", reset), 204)
		check(hit("POST", student+"/auth/password-reset", "", "", reset), 422)
		check(hit("GET", student+"/me", current, "", nil), 401)
		notices := array(hit("GET", student+"/notifications", signIn("重设密码"), "", nil), 200)
		if len(notices) != 2 || notices[0]["type"] != "PASSWORD_RESET" || notices[1]["type"] != "PASSWORD_CHANGED" {
			t.Fatalf("missing change receipts: %v", notices)
		}
		current = signIn("重设密码")
		prefsPath := student + "/me/notification-preferences"
		prefs := object(hit("GET", prefsPath, current, "", nil), 200)
		if prefs["results"] != true || prefs["chat"] != false {
			t.Fatal("default preferences")
		}
		prefs["results"] = false
		check(hit("PUT", prefsPath, current, "", prefs), 204)
		if object(hit("GET", prefsPath, current, "", nil), 200)["results"] != false {
			t.Fatal("preferences not saved")
		}
		for range 2 {
			if err := modules.Notification.Deliver(ctx, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if len(deliveries) != 2 || !strings.Contains(deliveries[0], "https://example.org/me/help") || strings.Contains(deliveries[0], "after-change") {
			t.Fatal("expected two independent password receipts")
		}
		if _, code = sendMailCode("absent@example.com", "reset"); code != "" {
			t.Fatal("unknown account received a code")
		}
	})

	mailAddress := "student@example.com"
	mailUsername := "mailstudent"
	mailLogin := register(mailAddress, mailUsername)
	mailToken := mailLogin["access_token"].(string)
	mailAccount := object(hit("GET", student+"/me", mailToken, "", nil), 200)["account"].(map[string]any)
	if mailAccount["email"] != mailAddress || mailAccount["phone"] != nil || mailAccount["username"] != mailUsername {
		t.Fatalf("unexpected email account: %v", mailAccount)
	}
	t.Run("profile names", func(t *testing.T) {
		loginBody := map[string]any{"account": mailAddress, "password": studentPassword, "nickname": "测试昵称"}
		token := object(hit("POST", student+"/auth/login", "", "", loginBody), 200)["access_token"].(string)
		check(hit("PATCH", student+"/me", token, "", map[string]any{"nickname": "第二次"}), 409)
		check(hit("PATCH", student+"/me", token, "", map[string]any{"nickname": "测试昵称", "bio": "可正常编辑"}), 200)
		loginBody["nickname"] = "第二次"
		check(hit("POST", student+"/auth/login", "", "", loginBody), 409)
		path := student + "/me/username-requests"
		change := map[string]any{"username": "newmailstudent"}
		check(hit("POST", path, token, "", change), 204)
		check(hit("POST", path, token, "", change), 409)
		account := func() map[string]any {
			return object(hit("GET", student+"/me", token, "", nil), 200)["account"].(map[string]any)
		}
		pending := account()
		if pending["username"] != mailUsername || pending["pending_username"] != "newmailstudent" {
			t.Fatal("pending request changed username")
		}
		review := admin + "/users/" + pending["id"].(string) + "/username-review"
		decision := map[string]any{"decision": "reject", "request_id": pending["username_request_id"]}
		check(hit("POST", review, ops, "", decision), 204)
		if account()["username_rejected"] != true {
			t.Fatal("rejection missing")
		}
		check(hit("POST", path, token, "", change), 204)
		decision["decision"] = "approve"
		check(hit("POST", review, ops, "", decision), 409)
		decision["request_id"] = account()["username_request_id"]
		check(hit("POST", review, ops, "", decision), 204)
		check(hit("POST", student+"/auth/login", "", "", map[string]any{"account": mailUsername, "password": studentPassword}), 401)
		mailUsername = "newmailstudent"
		mailToken = object(hit("POST", student+"/auth/login", "", "", map[string]any{"account": mailUsername, "password": studentPassword}), 200)["access_token"].(string)
	})
	object(hit("POST", student+"/auth/login", "", "", map[string]any{"account": mailAddress, "password": studentPassword}), 200)
	check(hit("POST", student+"/auth/login", "", "", map[string]any{"account": mailUsername, "password": "wrong-student-password"}), 401)
	check(hit("POST", student+"/auth/login", "", "", map[string]any{"account": "missingstudent", "password": studentPassword}), 401)
	check(hit("POST", student+"/auth/email-challenges", "", "", map[string]any{"email": mailAddress, "purpose": "register"}), 409)
	dupID, dupCode := sendMailCode("duplicate@example.com", "register")
	check(hit("POST", student+"/auth/register", "", "", map[string]any{
		"email": "duplicate@example.com", "challenge_id": dupID, "code": dupCode, "username": mailUsername,
		"password": studentPassword, "agreement_version": "test",
	}), 409)
	available := object(hit("GET", student+"/auth/username-availability?username=freshstudent", "", "", nil), 200)
	if available["available"] != true {
		t.Fatalf("expected username to be available: %v", available)
	}
	taken := object(hit("GET", student+"/auth/username-availability?username="+strings.ToUpper(mailUsername), "", "", nil), 200)
	if taken["available"] != false {
		t.Fatalf("expected username lookup to be case-insensitive: %v", taken)
	}
	check(hit("GET", student+"/auth/username-availability?username=ab", "", "", nil), 422)
	bindPhone := "13900001234"
	check(hit("POST", student+"/auth/sms-challenges", mailToken, "", map[string]any{"phone": bindPhone, "purpose": "bind"}), 422)
	check(hit("POST", student+"/me/phone-bind", mailToken, "", map[string]any{"phone": "123"}), 422)
	check(hit("POST", student+"/me/phone-bind", mailToken, "", map[string]any{"phone": bindPhone}), 204)
	boundAccount := object(hit("GET", student+"/me", mailToken, "", nil), 200)["account"].(map[string]any)
	if boundAccount["phone"] != "+86"+bindPhone {
		t.Fatalf("phone binding did not take effect: %v", boundAccount)
	}
	check(hit("POST", student+"/me/phone-bind", mailToken, "", map[string]any{"phone": "13900005678"}), 409)
	for _, purpose := range []string{"change_old", "change_new"} {
		check(hit("POST", student+"/auth/sms-challenges", mailToken, "", map[string]any{"phone": bindPhone, "purpose": purpose}), 422)
	}
	check(hit("POST", student+"/me/phone-change", mailToken, "", map[string]any{"phone": "+86" + bindPhone}), 422)
	check(hit("POST", student+"/me/phone-change", mailToken, "", map[string]any{"phone": "13900005678"}), 204)
	check(hit("GET", student+"/me", mailToken, "", nil), 401)
	mailToken = object(hit("POST", student+"/auth/login", "", "", map[string]any{"account": mailAddress, "password": studentPassword}), 200)["access_token"].(string)
	if object(hit("GET", student+"/me", mailToken, "", nil), 200)["account"].(map[string]any)["phone"] != "+8613900005678" {
		t.Fatal("phone change did not take effect")
	}

	clearMailCooldown(mailAddress)
	deletionSent := object(hit("POST", student+"/auth/email-challenges", mailToken, "", map[string]any{"email": mailAddress, "purpose": "deletion"}), 201)
	mu.Lock()
	deletionCode := proofs[deletionSent["challenge_id"].(string)]
	mu.Unlock()
	check(hit("POST", student+"/me/deletion-request", mailToken, "", map[string]any{
		"email": mailAddress, "challenge_id": deletionSent["challenge_id"], "code": deletionCode, "confirmed": true,
	}), 204)

	blockedAddress := "blocked@example.com"
	blockedUsername := "blockedstudent"
	blockedLogin := register(blockedAddress, blockedUsername)
	blockedToken := blockedLogin["access_token"].(string)
	blockedID := object(hit("GET", student+"/me", blockedToken, "", nil), 200)["account"].(map[string]any)["id"].(string)
	check(hit("POST", admin+"/users/"+blockedID+"/disable", ops, "", map[string]any{"reason": "integration test"}), 204)
	check(hit("POST", student+"/auth/login", "", "", map[string]any{"account": blockedUsername, "password": studentPassword}), 403)
	clearMailCooldown(blockedAddress)
	appealSent := object(hit("POST", student+"/auth/email-challenges", "", "", map[string]any{"email": blockedAddress, "purpose": "appeal"}), 201)
	mu.Lock()
	appealCode := proofs[appealSent["challenge_id"].(string)]
	mu.Unlock()
	check(hit("POST", student+"/auth/account-appeals", "", "", map[string]any{
		"email": blockedAddress, "challenge_id": appealSent["challenge_id"], "code": appealCode, "message": "账号被误禁用，请协助恢复使用",
	}), 201)

	upload := func(token, purpose string) string {
		var data bytes.Buffer
		m := multipart.NewWriter(&data)
		part, err := m.CreateFormFile("file", "sample.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(part, image.NewRGBA(image.Rect(0, 0, 640, 120))); err != nil {
			t.Fatal(err)
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", student+"/assets?purpose="+purpose, &data)
		r.Header.Set("Content-Type", m.FormDataContentType())
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return object(w, 201)["id"].(string)
	}
	approve := func(token, studentNo, schoolID, campusID string, allowed bool) {
		before := len(reviewRecipients)
		image := upload(token, "VERIFICATION")
		input := map[string]any{
			"school_id": schoolID, "campus_id": campusID, "name": "测试同学", "student_no": studentNo, "consent_version": "test", "asset_ids": []string{image},
		}
		verification := object(hit("POST", student+"/verification-requests", token, "", input), 201)
		if studentNo == "000002" && allowed {
			check(hit("POST", student+"/verification-requests", token, "", input), 409)
		}
		if len(reviewRecipients) != before {
			t.Fatal("review email sent synchronously")
		}
		for range 2 {
			if err := modules.Notification.Deliver(ctx, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(reviewRecipients[before:], reviewers) {
			t.Fatalf("expected independent review emails, got %v", reviewRecipients[before:])
		}
		for _, notice := range deliveries[len(deliveries)-len(reviewers):] {
			redacted := strings.ReplaceAll(notice, verification["id"].(string), "")
			if !strings.Contains(notice, "https://ops.example.org/admin/verification-requests/"+verification["id"].(string)) ||
				strings.Contains(redacted, studentNo) || strings.Contains(notice, "测试同学") || strings.Contains(notice, "@") {
				t.Fatal("unexpected verification mail content")
			}
		}
		if !allowed {
			check(hit("POST", admin+"/verification-requests/"+verification["id"].(string)+"/approve", ops, "", map[string]any{"version": 1}), 409)
			return
		}
		id := verification["id"].(string)
		if studentNo == "000002" {
			queue := array(hit("GET", admin+"/verification-requests?status=PENDING", ops, "", nil), 200)
			if len(queue) != 1 || queue[0]["id"] != id || queue[0]["document"] != nil || queue[0]["student_no"] != nil {
				t.Fatal("unexpected verification queue")
			}
			detail := object(hit("GET", admin+"/verification-requests/"+id, ops, "", nil), 200)
			account := object(hit("GET", student+"/me", token, "", nil), 200)["account"].(map[string]any)
			for _, row := range []map[string]any{queue[0], detail} {
				if row["applicant_nickname"] != account["nickname"] || row["school_name"] != "测试学校" || row["campus_name"] != "测试校区" {
					t.Fatal("missing verification labels")
				}
			}
			mine := object(hit("GET", student+"/verification-requests/"+id, token, "", nil), 200)
			if mine["applicant_nickname"] != nil || mine["document"].(map[string]any)["name"] != "测试同学" {
				t.Fatal("unexpected student verification detail")
			}
		}
		check(hit("GET", student+"/assets/"+image+"/content", "", "", nil), 404)
		w := hit("GET", admin+"/verification-requests/"+id+"/assets/"+image, ops, "", nil)
		check(w, 200)
		if w.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatal("expected watermarked JPEG")
		}
		check(hit("POST", admin+"/verification-requests/"+id+"/approve", ops, "", map[string]any{"version": 1}), 204)
	}

	owner := login(1)["access_token"].(string)
	firstAuth := login(2)
	first := firstAuth["access_token"].(string)
	second := login(3)["access_token"].(string)
	unverifiedUsername := "student4"
	unverifiedEmail := "student4@example.com"
	unverified := login(4)["access_token"].(string)
	t.Run("student feedback", func(t *testing.T) {
		post := func(token, message string, images ...string) *httptest.ResponseRecorder {
			return hit("POST", student+"/feedback", token, "", map[string]any{"message": message, "asset_ids": images})
		}
		check(post("", "意见"), 401)
		check(post(unverified, "  "), 422)
		image := upload(unverified, "FEEDBACK")
		check(post(first, "意见", image), 422)
		check(post(unverified, "意见", upload(unverified, "REPORT")), 422)
		check(post(unverified, "重复", image, image), 422)
		item := object(post(unverified, "  能否增加夜间模式？  ", image), 201)
		id := item["id"].(string)
		if item["message"] != "能否增加夜间模式？" || item["status"] != "OPEN" || item["image_count"] != float64(1) {
			t.Fatal(item)
		}
		check(post(unverified, "重复使用", image), 422)
		inbox := admin + "/feedback"
		if rows := array(hit("GET", inbox+"?status=OPEN", ops, "", nil), 200); len(rows) != 1 || rows[0]["id"] != id {
			t.Fatal(rows)
		}
		if object(hit("GET", admin+"/overview", ops, "", nil), 200)["open_feedback"] != float64(1) {
			t.Fatal("missing feedback in overview")
		}
		mine := student + "/me/feedback"
		check(hit("GET", mine+"/"+id, first, "", nil), 404)
		check(hit("GET", student+"/assets/"+image+"/content", first, "", nil), 404)
		check(hit("GET", student+"/assets/"+image+"/content", unverified, "", nil), 200)
		detail := object(hit("GET", inbox+"/"+id, ops, "", nil), 200)
		if assets := detail["asset_ids"].([]any); len(assets) != 1 || assets[0] != image {
			t.Fatal(detail)
		}
		check(hit("GET", inbox+"/"+id+"/assets/"+image, ops, "", nil), 200)
		reply := map[string]string{"resolution": "已收录到需求列表"}
		check(hit("POST", inbox+"/"+id+"/resolve", ops, "", reply), 204)
		check(hit("POST", inbox+"/"+id+"/resolve", ops, "", reply), 409)
		if rows := array(hit("GET", inbox+"?status=OPEN", ops, "", nil), 200); len(rows) != 0 {
			t.Fatal(rows)
		}
		result := object(hit("GET", mine+"/"+id, unverified, "", nil), 200)
		if result["status"] != "RESOLVED" || result["resolution"] != reply["resolution"] || result["decided_at"] == nil {
			t.Fatal(result)
		}
		notices := array(hit("GET", student+"/notifications", unverified, "", nil), 200)
		if len(notices) == 0 || notices[0]["reference_id"] != id || notices[0]["type"] != "FEEDBACK_RESOLVED" {
			t.Fatal(notices)
		}
		check(post(unverified, "仅文字"), 201)
		check(post(unverified, "", upload(unverified, "FEEDBACK")), 201)
		if rows := array(hit("GET", mine+"?status=OPEN", unverified, "", nil), 200); len(rows) != 2 {
			t.Fatal(rows)
		}
	})
	t.Run("school suggestion", func(t *testing.T) {
		submit := func() string {
			return object(hit("POST", student+"/school-suggestions", unverified, "", map[string]any{"school": " 补录大学 ", "campus": "南校区", "city": "测试市"}), 201)["id"].(string)
		}
		id := submit()
		path := "/school-suggestions/" + id
		check(hit("GET", student+path, first, "", nil), 404)
		check(hit("GET", admin+"/school-suggestions?status=OPEN", ops, "", nil), 200)
		mapping := map[string]any{"school": "补录大学", "campus": "南校区", "city": "测试市"}
		decision := map[string]any{"mapping": mapping}
		check(hit("POST", admin+path+"/resolve", ops, "", decision), 204)
		check(hit("POST", admin+path+"/resolve", ops, "", decision), 409)
		result := object(hit("GET", student+path, unverified, "", nil), 200)
		if result["status"] != "RESOLVED" || !strings.Contains(result["resolution"].(string), "南校区") {
			t.Fatal(result)
		}
		notices := array(hit("GET", student+"/notifications", unverified, "", nil), 200)
		if len(notices) == 0 || notices[0]["reference_id"] != id || notices[0]["type"] != "SCHOOL_SUGGESTION_RESOLVED" {
			t.Fatal(notices)
		}
		schools := array(hit("GET", student+"/schools?q=补录大学", unverified, "", nil), 200)
		if len(schools) != 1 {
			t.Fatal(schools)
		}
		campuses := array(hit("GET", student+"/schools/"+schools[0]["id"].(string)+"/campuses", unverified, "", nil), 200)
		if len(campuses) != 1 || campuses[0]["city_id"] != city {
			t.Fatal(campuses)
		}
		nextPath := "/school-suggestions/" + submit()
		next := admin + nextPath + "/resolve"
		check(hit("POST", next, ops, "", map[string]any{"mapping": mapping, "resolution": "冲突操作"}), 422)
		check(hit("POST", admin+"/cities", ops, "", map[string]any{"name": "停用市", "enabled": false}), 201)
		mapping["city"] = "停用市"
		check(hit("POST", next, ops, "", decision), 409)
		mapping["city"] = "冲突市"
		check(hit("POST", next, ops, "", decision), 409)
		var n int64
		if err := db.Table("cities").Where("name=?", "冲突市").Count(&n).Error; err != nil || n != 0 {
			t.Fatal("conflict did not roll back", err)
		}
		check(hit("POST", next, ops, "", map[string]any{"resolution": "请核对城市"}), 204)
		reply := object(hit("GET", student+nextPath, unverified, "", nil), 200)
		if reply["resolution"] != "请核对城市" {
			t.Fatal(reply)
		}
		if rows := array(hit("GET", admin+"/school-suggestions?status=OPEN", ops, "", nil), 200); len(rows) != 0 {
			t.Fatal(rows)
		}
	})
	// Registered accounts already have a login email; the legacy bind path is
	// rejected instead of silently replacing it.
	check(hit("POST", student+"/auth/email-challenges", unverified, "", map[string]any{"email": "other-legacy@example.com", "purpose": "bind"}), 409)
	check(hit("POST", student+"/me/email-bind", unverified, "", map[string]any{"email": "other-legacy@example.com", "challenge_id": "x", "code": "123456"}), 409)
	registeredAccount := object(hit("GET", student+"/me", unverified, "", nil), 200)["account"].(map[string]any)
	if registeredAccount["email"] != unverifiedEmail {
		t.Fatalf("unexpected registration email: %v", registeredAccount)
	}
	check(hit("POST", student+"/auth/email-challenges", unverified, "", map[string]any{"email": "other-legacy@example.com", "purpose": "change_old"}), 422)
	changedMail := "legacy-new@example.com"
	clearMailCooldown(unverifiedEmail)
	clearMailCooldown(changedMail)
	oldMailSent := object(hit("POST", student+"/auth/email-challenges", unverified, "", map[string]any{"email": unverifiedEmail, "purpose": "change_old"}), 201)
	newMailSent := object(hit("POST", student+"/auth/email-challenges", unverified, "", map[string]any{"email": changedMail, "purpose": "change_new"}), 201)
	mu.Lock()
	oldMailCode := proofs[oldMailSent["challenge_id"].(string)]
	newMailCode := proofs[newMailSent["challenge_id"].(string)]
	mu.Unlock()
	check(hit("POST", student+"/me/email-change", unverified, "", map[string]any{
		"old": map[string]any{"email": unverifiedEmail, "challenge_id": oldMailSent["challenge_id"], "code": oldMailCode},
		"new": map[string]any{"email": changedMail, "challenge_id": newMailSent["challenge_id"], "code": newMailCode},
	}), 204)
	check(hit("GET", student+"/me", unverified, "", nil), 401)
	// Password login survives an email change and accepts the new address.
	unverified = object(hit("POST", student+"/auth/login", "", "", map[string]any{
		"account": unverifiedUsername, "password": studentPassword,
	}), 200)["access_token"].(string)
	object(hit("POST", student+"/auth/login", "", "", map[string]any{"account": changedMail, "password": studentPassword}), 200)
	changedAccount := object(hit("GET", student+"/me", unverified, "", nil), 200)["account"].(map[string]any)
	if changedAccount["email"] != changedMail {
		t.Fatalf("email change did not take effect: %v", changedAccount)
	}
	otherOwner := login(5)["access_token"].(string)
	check(hit("GET", admin+"/overview", owner, "", nil), 401)
	draft := object(hit("POST", student+"/me/drafts", unverified, "", map[string]any{"payload": map[string]any{"title": "先保存草稿"}}), 201)
	draftPath := student + "/me/drafts/" + draft["id"].(string)
	check(hit("PATCH", draftPath, owner, "", map[string]any{"version": 1, "payload": map[string]any{"title": "另一账号"}}), 404)
	check(hit("PATCH", draftPath, unverified, "", map[string]any{"version": 1, "payload": map[string]any{"title": "修改草稿"}}), 200)
	check(hit("PATCH", draftPath, unverified, "", map[string]any{"version": 1, "payload": map[string]any{"title": "已过时修改"}}), 409)
	t.Run("verification review mail switch", func(t *testing.T) {
		path := admin + "/policy/verification-mail"
		check(hit("GET", path, owner, "", nil), 401)
		setting := object(hit("GET", path, ops, "", nil), 200)
		if setting["enabled"] != true || setting["recipient_count"] != float64(len(reviewers)) {
			t.Fatal(setting)
		}
		submit := func() string {
			v := object(hit("POST", student+"/verification-requests", owner, "", map[string]any{
				"school_id": school, "campus_id": campus, "name": "测试同学", "student_no": "009900", "consent_version": "test",
				"asset_ids": []string{upload(owner, "VERIFICATION")},
			}), 201)
			return v["id"].(string)
		}
		withdraw := func(id string) {
			check(hit("POST", student+"/verification-requests/"+id+"/withdraw", owner, "", map[string]any{"version": 1}), 204)
		}
		id := submit()
		if err := db.Exec("UPDATE mail_tasks SET status='RETRY' WHERE reference=? AND kind='VERIFICATION_REVIEW' AND id=(SELECT min(id) FROM mail_tasks WHERE reference=?)", id, id).Error; err != nil {
			t.Fatal(err)
		}
		off := map[string]any{"enabled": false, "version": setting["version"]}
		disabled := object(hit("PUT", path, ops, "", off), 200)
		check(hit("PUT", path, ops, "", off), 409)
		if disabled["enabled"] != false {
			t.Fatal(disabled)
		}
		withdraw(id)
		secondID := submit()
		var count int64
		if err := db.Table("mail_tasks").Where("kind='VERIFICATION_REVIEW' AND reference=?", secondID).Count(&count).Error; err != nil || count != 0 {
			t.Fatal(count, err)
		}
		withdraw(secondID)
		check(hit("PUT", path, ops, "", map[string]any{"enabled": true, "version": disabled["version"]}), 200)
		if err := modules.Notification.Deliver(ctx, time.Now()); err != nil || len(reviewRecipients) != 0 {
			t.Fatal("unexpected backfill", err)
		}
	})
	approve(owner, "000002", school, campus, true)
	approve(first, "000003", school, campus, true)
	approve(second, "000004", school, campus, true)
	approve(unverified, "000002", school, campus, false)
	approve(otherOwner, "000005", otherSchool, otherCampus, true)
	avatar := upload(owner, "AVATAR")
	avatarPath := student + "/assets/" + avatar + "/content"
	preview := hit("GET", avatarPath, owner, "", nil)
	check(preview, 200)
	if !strings.Contains(preview.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("unbound upload cached")
	}
	avatarUpdate := hit("PATCH", student+"/me", owner, "", map[string]any{"avatar_id": avatar})
	if avatarUpdate.Code != 200 {
		check(avatarUpdate, 204)
	}
	photo := upload(owner, "RECRUITMENT")
	qr := upload(owner, "CONTACT")
	publish := map[string]any{
		"asset_ids": []string{photo},
		"category":  "SPORT", "title": "周末球场约球", "description": "周末到学校运动场一起踢足球。",
		"time_type": "FLEXIBLE", "time_note": "周末等大家到齐后协调开场时间",
		"location_type": "OFFLINE", "location": "学校运动场", "capacity": 2,
		"visibility": "SCHOOL", "join_mode": "DIRECT", "fee_type": "FREE",
		"contacts": []any{map[string]any{"type": "WECHAT_QR", "asset_id": qr}},
	}
	direct := object(hit("POST", student+"/recruitments", owner, "publish-direct", publish), 201)
	again := object(hit("POST", student+"/recruitments", owner, "publish-direct", publish), 201)
	publish["title"] = "同键不同内容"
	check(hit("POST", student+"/recruitments", owner, "publish-direct", publish), 409)
	publish["title"] = "周末球场约球"
	if direct["id"] != again["id"] {
		t.Fatal("duplicate publication")
	}
	id := direct["id"].(string)
	recruitment := student + "/recruitments/" + id
	t.Run("template owner isolation and version checks", func(t *testing.T) {
		base := student + "/me/templates"
		check(hit("GET", recruitment+"/reuse", first, "", nil), 404)
		copyFields := object(hit("GET", recruitment+"/reuse", owner, "", nil), 200)
		if copyFields["title"] != publish["title"] {
			t.Fatal(copyFields)
		}
		save := map[string]any{"name": " 周末约球 ", "payload": publish}
		item := object(hit("POST", base, owner, "", save), 201)
		for _, fields := range []map[string]any{copyFields, item["payload"].(map[string]any)} {
			for _, key := range []string{"contacts", "asset_ids", "start_at", "end_at", "visibility", "deadline", "external_count", "owner_id", "member_count"} {
				if _, ok := fields[key]; ok {
					t.Fatal(key, fields)
				}
			}
		}
		check(hit("POST", base, owner, "", save), 409)
		if others := array(hit("GET", base, first, "", nil), 200); len(others) > 0 {
			t.Fatal(others)
		}
		itemPath := base + "/" + item["id"].(string)
		rename := map[string]any{"name": "新名称", "version": 1}
		check(hit("PATCH", itemPath, first, "", rename), 404)
		check(hit("PATCH", itemPath, owner, "", rename), 200)
		check(hit("PATCH", itemPath, owner, "", rename), 409)
		check(hit("DELETE", itemPath, owner, "", map[string]int{"version": 2}), 204)
		for i := 0; i < 20; i++ {
			save["name"] = fmt.Sprintf("模板%d", i)
			check(hit("POST", base, owner, "", save), 201)
		}
		save["name"] = "超出上限"
		check(hit("POST", base, owner, "", save), 409)
		if drafts := array(hit("GET", student+"/me/drafts", owner, "", nil), 200); len(drafts) != 0 {
			t.Fatal(drafts)
		}
	})
	delete(publish, "asset_ids")
	t.Run("private image revalidation", func(t *testing.T) {
		for _, path := range []string{avatarPath + "?context=" + id, student + "/assets/" + photo + "/content"} {
			image := hit("GET", path, first, "", nil)
			check(image, 200)
			tag := image.Header().Get("ETag")
			if tag == "" || image.Body.Len() == 0 || image.Header().Get("Cache-Control") != "private, no-cache, must-revalidate" {
				t.Fatal(image.Header())
			}
			revalidate := func(token, validator string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("GET", path, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("If-None-Match", validator)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				return w
			}
			same := revalidate(first, tag)
			check(same, 304)
			if same.Body.Len() != 0 || same.Header().Get("ETag") != tag {
				t.Fatal("unexpected 304 response")
			}
			check(revalidate(first, `"different"`), 200)
			denied := revalidate(unverified, tag)
			check(denied, 404)
			if denied.Header().Get("ETag") != "" {
				t.Fatal("validator leaked to unauthorized caller")
			}
		}
	})
	check(hit("GET", recruitment, "", "", nil), 404)
	check(hit("GET", recruitment, unverified, "", nil), 404)
	check(hit("GET", recruitment, first, "", nil), 200)
	check(hit("GET", student+"/assets/"+qr+"/content", first, "", nil), 404)
	feed := object(hit("GET", student+"/recruitments?scope=all&school_id="+school, "", "", nil), 200)
	if len(feed["items"].([]any)) != 0 {
		t.Fatal("scope filter conferred access")
	}

	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Go(func() {
			token := first
			if i%2 != 0 {
				token = second
			}
			key := fmt.Sprintf("race-%d", i%2)
			w := hit("POST", recruitment+"/join", token, key, map[string]any{"version": 1})
			codes[i] = w.Code
			if w.Code != 201 && w.Code != 409 {
				t.Errorf("unexpected concurrent join response %d (%s)", w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
	winner := first
	if codes[0] == 409 {
		winner = second
	}
	if !slices.Contains(codes, 201) || !slices.Contains(codes, 409) {
		t.Fatalf("expected one account to win the race and the other to lose: %v", codes)
	}
	var memberCount int64
	if err := db.Model(&recruitmentdomain.Membership{}).Where("recruitment_id=? AND left_at IS NULL", id).Count(&memberCount).Error; err != nil || memberCount != 2 {
		t.Fatalf("unexpected member count %d: %v", memberCount, err)
	}
	contactImage := hit("GET", student+"/assets/"+qr+"/content", winner, "", nil)
	check(contactImage, 200)
	if contactImage.Header().Get("ETag") != "" || !strings.Contains(contactImage.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("contact must not be cached")
	}
	check(hit("POST", recruitment+"/leave", winner, "leave", nil), 204)
	check(hit("GET", student+"/assets/"+qr+"/content", winner, "", nil), 404)

	publish["join_mode"] = "APPLICATION"
	publish["visibility"] = "PUBLIC"
	publish["contacts"] = []any{map[string]any{"type": "QQ_GROUP", "value": "123456"}}
	publicID := object(hit("POST", student+"/recruitments", owner, "publish-application", publish), 201)["id"].(string)
	otherID := object(hit("POST", student+"/recruitments", otherOwner, "publish-other-city", publish), 201)["id"].(string)

	// Private chat: a student who can read a recruitment may message its owner
	// before applying. A conversation is unique per recruitment and pair.
	chatOwnerID := object(hit("GET", student+"/me", owner, "", nil), 200)["account"].(map[string]any)["id"].(string)
	check(hit("POST", student+"/recruitments/"+id+"/conversations", owner, "", nil), 422)
	check(hit("POST", student+"/recruitments/"+id+"/conversations", unverified, "", nil), 404)
	opened := object(hit("POST", student+"/recruitments/"+id+"/conversations", first, "", nil), 201)
	conversationID := opened["id"].(string)
	if opened["recruitment_id"] != id || opened["peer"].(map[string]any)["id"] != chatOwnerID {
		t.Fatalf("unexpected conversation: %v", opened)
	}
	originalTitle := opened["recruitment_title"].(string)
	const renamedTitle = "周末球场临时改名"
	if err := db.Exec("UPDATE recruitments SET title=? WHERE id=?", renamedTitle, id).Error; err != nil {
		t.Fatal(err)
	}
	checkChatTitle := func(want string) {
		t.Helper()
		detail := object(hit("GET", student+"/conversations/"+conversationID, first, "", nil), 200)
		list := array(hit("GET", student+"/me/conversations", owner, "", nil), 200)
		if detail["recruitment_title"] != want || len(list) != 1 || list[0]["recruitment_title"] != want {
			t.Fatalf("expected chat title %q, got detail=%v list=%v", want, detail, list)
		}
	}
	checkChatTitle(renamedTitle)
	reopened := object(hit("POST", student+"/recruitments/"+id+"/conversations", first, "", nil), 200)
	if reopened["recruitment_title"] != renamedTitle {
		t.Fatal("reused conversation returned stale title")
	}
	// Simulate a missing recruitment without deleting the shared test fixture.
	if err := db.Exec("UPDATE chat_conversations SET recruitment_id=1 WHERE id=?", conversationID).Error; err != nil {
		t.Fatal(err)
	}
	checkChatTitle("") // A revoked or missing recruitment must not expose its snapshot.
	if err := db.Exec("UPDATE chat_conversations SET recruitment_id=? WHERE id=?", id, conversationID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE recruitments SET title=? WHERE id=?", originalTitle, id).Error; err != nil {
		t.Fatal(err)
	}
	if reopened["id"] != conversationID {
		t.Fatal("conversation was not reused")
	}
	check(hit("GET", student+"/conversations/"+conversationID, second, "", nil), 404)
	check(hit("GET", student+"/conversations/"+conversationID+"/messages", second, "", nil), 404)
	check(hit("POST", student+"/conversations/"+conversationID+"/messages", second, "", map[string]any{"body": "x"}), 404)
	check(hit("POST", student+"/conversations/"+conversationID+"/messages", first, "", map[string]any{"body": "   "}), 422)
	firstMessage := object(hit("POST", student+"/conversations/"+conversationID+"/messages", first, "", map[string]any{
		"body": "你好，周末还缺人吗？", "client_id": "client-1",
	}), 201)
	firstMessageID := firstMessage["id"].(string)
	replayed := object(hit("POST", student+"/conversations/"+conversationID+"/messages", first, "", map[string]any{
		"body": "你好，周末还缺人吗？", "client_id": "client-1",
	}), 201)
	if replayed["id"] != firstMessageID {
		t.Fatal("client_id did not make the message send idempotent")
	}
	unread := object(hit("GET", student+"/me/conversations/unread-count", owner, "", nil), 200)
	if unread["messages"].(float64) != 1 || unread["conversations"].(float64) != 1 {
		t.Fatalf("unexpected owner unread: %v", unread)
	}
	unread = object(hit("GET", student+"/me/conversations/unread-count", first, "", nil), 200)
	if unread["messages"].(float64) != 0 {
		t.Fatalf("unexpected sender unread: %v", unread)
	}
	if items := array(hit("GET", student+"/me/conversations", owner, "", nil), 200); len(items) != 1 || items[0]["unread_count"].(float64) != 1 {
		t.Fatalf("unexpected owner conversations: %v", items)
	}
	history := object(hit("GET", student+"/conversations/"+conversationID+"/messages", owner, "", nil), 200)
	if items := history["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != firstMessageID || items[0].(map[string]any)["body"] != "你好，周末还缺人吗？" {
		t.Fatalf("unexpected chat history: %v", history)
	}
	reply := object(hit("POST", student+"/conversations/"+conversationID+"/messages", owner, "", map[string]any{
		"body": "还缺一位，欢迎来。", "client_id": "reply-1",
	}), 201)
	replyID := reply["id"].(string)
	unread = object(hit("GET", student+"/me/conversations/unread-count", owner, "", nil), 200)
	if unread["messages"].(float64) != 0 {
		t.Fatalf("sending did not advance owner cursor: %v", unread)
	}
	page := object(hit("GET", student+"/conversations/"+conversationID+"/messages?after_id="+firstMessageID, first, "", nil), 200)
	if items := page["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != replyID || page["has_more"] != false {
		t.Fatalf("unexpected incremental page: %v", page)
	}
	unread = object(hit("GET", student+"/me/conversations/unread-count", first, "", nil), 200)
	if unread["messages"].(float64) != 1 {
		t.Fatalf("unexpected peer unread: %v", unread)
	}
	check(hit("POST", student+"/conversations/"+conversationID+"/read", first, "", map[string]any{"message_id": replyID}), 204)
	unread = object(hit("GET", student+"/me/conversations/unread-count", first, "", nil), 200)
	if unread["messages"].(float64) != 0 {
		t.Fatalf("read did not clear unread: %v", unread)
	}
	view := object(hit("GET", student+"/conversations/"+conversationID, first, "", nil), 200)
	if view["peer_last_read_message_id"] != replyID {
		t.Fatalf("unexpected peer read cursor: %v", view)
	}
	view = object(hit("GET", student+"/conversations/"+conversationID, owner, "", nil), 200)
	if view["peer_last_read_message_id"] != replyID || view["unread_count"].(float64) != 0 {
		t.Fatalf("unexpected owner view: %v", view)
	}
	// The same recruitment can have one conversation per pair.
	secondChat := object(hit("POST", student+"/recruitments/"+id+"/conversations", second, "", nil), 201)
	if secondChat["id"] == conversationID {
		t.Fatal("different users shared one conversation")
	}
	// PUBLIC recruitments can be messaged without campus verification.
	check(hit("POST", student+"/recruitments/"+publicID+"/conversations", unverified, "", nil), 201)

	t.Run("chat privacy and selected evidence", func(t *testing.T) {
		peer := opened["initiated_by"].(string)
		path := student + "/conversations/" + conversationID
		block := student + "/me/blocked-users/"
		body := map[string]any{"body": "请问几点集合？"}
		for _, allow := range []bool{false, true} {
			check(hit("PUT", student+"/me/chat-settings", owner, "", map[string]any{"allow_strangers": allow}), 204)
			if v := object(hit("GET", student+"/me/chat-settings", owner, "", nil), 200); v["allow_strangers"] != allow {
				t.Fatal(v)
			}
			if !allow {
				check(hit("POST", path+"/messages", first, "", body), 403)
				check(hit("POST", student+"/recruitments/"+id+"/conversations", first, "", nil), 403)
			}
		}
		check(hit("PUT", path+"/mute", owner, "", map[string]any{"muted": true}), 204)
		check(hit("POST", path+"/messages", first, "", body), 201)
		if v := object(hit("GET", student+"/me/conversations/unread-count", owner, "", nil), 200); v["messages"] != float64(0) {
			t.Fatal(v)
		}
		if v := object(hit("GET", path, owner, "", nil), 200); v["unread_count"] != float64(1) || v["muted"] != true {
			t.Fatal(v)
		}
		check(hit("PUT", path+"/mute", owner, "", map[string]any{"muted": false}), 204)
		check(hit("PUT", block+peer, owner, "", nil), 204)
		check(hit("PUT", block+chatOwnerID, first, "", nil), 204)
		check(hit("DELETE", block+chatOwnerID, first, "", nil), 204)
		check(hit("POST", path+"/messages", first, "", body), 403)
		check(hit("POST", path+"/messages", owner, "", body), 403)
		check(hit("POST", student+"/recruitments/"+publicID+"/conversations", first, "", nil), 403)
		if v := array(hit("GET", student+"/me/blocked-users", owner, "", nil), 200); len(v) != 1 || v[0]["id"] != peer {
			t.Fatal(v)
		}
		input := map[string]any{"object_type": "CHAT", "object_id": conversationID, "reason": "HARASSMENT", "description": "仅选中此条消息作为举报材料。", "message_ids": []string{replyID}}
		check(hit("POST", student+"/reports", owner, "", input), 422)
		check(hit("POST", student+"/reports", second, "", input), 404)
		input["message_ids"] = []string{firstMessageID}
		r := object(hit("POST", student+"/reports", owner, "", input), 201)
		if dup := object(hit("POST", student+"/reports", owner, "", input), 201); dup["id"] != r["id"] || dup["description"] != r["description"] {
			t.Fatal(dup)
		}
		report := r["id"].(string)
		check(hit("GET", student+"/me/reports/"+report, first, "", nil), 404)
		path = admin + "/reports/" + report
		evidence := array(hit("GET", path+"/evidence", ops, "", nil), 200)
		if len(evidence) != 1 || evidence[0]["body"] != firstMessage["body"] || evidence[0]["sender_id"] != nil {
			t.Fatal(evidence)
		}
		check(hit("POST", path+"/decision", ops, "", map[string]any{"status": "RESOLVED", "resolution": "已完成核查"}), 204)
		if err := db.Exec("UPDATE reports SET decided_at=NOW()-interval '31 days' WHERE id=?", report).Error; err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := modules.Governance.PurgeExpired(db, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if v := array(hit("GET", path+"/evidence", ops, "", nil), 200); len(v) > 0 {
			t.Fatal(v)
		}
		check(hit("DELETE", block+peer, owner, "", nil), 204)
	})
	// WebSocket: a short-lived ticket authenticates the handshake and new
	// messages are pushed to connected participants.
	chatServer := httptest.NewServer(router)
	defer chatServer.Close()
	ticket := object(hit("POST", student+"/chat/ws-ticket", first, "", nil), 201)["ticket"].(string)
	wsURL := "ws" + strings.TrimPrefix(chatServer.URL, "http") + "/api/v1/chat/ws?ticket=" + url.QueryEscape(ticket)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("websocket dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var event map[string]any
	if err := conn.ReadJSON(&event); err != nil || event["type"] != "connected" {
		t.Fatalf("unexpected websocket hello: %v (%v)", event, err)
	}
	pushed := object(hit("POST", student+"/conversations/"+conversationID+"/messages", first, "", map[string]any{"body": "实时推送测试", "client_id": "ws-1"}), 201)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := conn.ReadJSON(&event); err != nil || event["type"] != "message.created" || event["conversation_id"] != conversationID {
		t.Fatalf("unexpected websocket push: %v (%v)", event, err)
	}
	if pushed["id"] != event["message"].(map[string]any)["id"] {
		t.Fatalf("websocket pushed a different message: %v %v", pushed, event)
	}
	if _, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(chatServer.URL, "http")+"/api/v1/chat/ws?ticket=invalid", nil); err == nil {
		t.Fatal("invalid websocket ticket was accepted")
	}
	recruitment = student + "/recruitments/" + publicID
	feedPath := student + "/recruitments"
	assertFeed := func(page map[string]any, want ...string) {
		t.Helper()
		got := make([]string, 0)
		for _, item := range page["items"].([]any) {
			got = append(got, item.(map[string]any)["id"].(string))
		}
		if !slices.Equal(got, want) {
			t.Fatalf("feed IDs = %v, want %v", got, want)
		}
	}
	preferred := feedPath + "?preferred_city_id=" + city
	assertFeed(object(hit("GET", feedPath, first, "", nil), 200), otherID, publicID, id)
	assertFeed(object(hit("GET", feedPath+"?scope=school", first, "", nil), 200), publicID, id)
	assertFeed(object(hit("GET", preferred, "", "", nil), 200), publicID, otherID)
	assertFeed(object(hit("GET", preferred, unverified, "", nil), 200), publicID, otherID)
	assertFeed(object(hit("GET", preferred, otherOwner, "", nil), 200), publicID, otherID)
	check(hit("GET", feedPath+"?preferred_city_id=invalid", "", "", nil), 422)
	pagePath := preferred + "&limit=1"
	page = object(hit("GET", pagePath, first, "", nil), 200)
	assertFeed(page, publicID)
	if page["next_cursor"] != publicID {
		t.Fatalf("first page next cursor = %v, want %s", page["next_cursor"], publicID)
	}
	page = object(hit("GET", pagePath+"&cursor="+publicID, first, "", nil), 200)
	assertFeed(page, id)
	if page["next_cursor"] != id {
		t.Fatalf("second page next cursor = %v, want %s", page["next_cursor"], id)
	}
	page = object(hit("GET", pagePath+"&cursor="+id, first, "", nil), 200)
	assertFeed(page, otherID)
	if page["next_cursor"] != nil {
		t.Fatalf("last feed page returned another cursor: %v", page["next_cursor"])
	}
	check(hit("GET", recruitment, "", "", nil), 200)
	t.Run("restricted sharing and account resumes", func(t *testing.T) {
		private := student + "/recruitments/" + id + "/share"
		card := object(hit("GET", private, owner, "", nil), 200)
		if len(card) != 2 || card["title"] != "麓伴 · 组队邀请" {
			t.Fatal(card)
		}
		check(hit("GET", private, "", "", nil), 404)
		public := object(hit("GET", recruitment+"/share", "", "", nil), 200)
		fields := public["public"].(map[string]any)
		if fields["location"] != nil || fields["owner"] != nil || fields["contacts"] != nil || fields["remaining_count"] == nil {
			t.Fatal(public)
		}
		base := student + "/me/resumes"
		for range 2 {
			check(hit("PUT", base+"/"+publicID, first, "", nil), 204)
		}
		if rows := array(hit("GET", base, first, "", nil), 200); len(rows) != 1 {
			t.Fatal(rows)
		}
		if rows := array(hit("GET", base, owner, "", nil), 200); len(rows) != 0 {
			t.Fatal(rows)
		}
		for i := 1; i <= 10; i++ {
			check(hit("PUT", fmt.Sprintf("%s/%d", base, i), unverified, "", nil), 204)
		}
		check(hit("PUT", base+"/11", unverified, "", nil), 409)
		check(hit("DELETE", base+"/1", unverified, "", nil), 204)
		check(hit("PUT", base+"/11", unverified, "", nil), 204)
	})
	check(hit("POST", recruitment+"/applications", first, "", map[string]any{"version": 1, "message": "  "}), 422)
	application := object(hit("POST", recruitment+"/applications", first, "application", map[string]any{"version": 1, "message": "我周末有空", "intended_role": " 后卫 "}), 201)
	applyPath := student + "/applications/" + application["id"].(string)
	if rows := array(hit("GET", student+"/me/resumes", first, "", nil), 200); len(rows) != 0 {
		t.Fatal(rows)
	}
	t.Run("application progress", func(t *testing.T) {
		aid := application["id"].(string)
		check(hit("POST", applyPath+"/hold", owner, "", nil), 204)
		rows := array(hit("GET", recruitment+"/applications?held=1&sort=newest&role="+url.QueryEscape("后卫"), owner, "", nil), 200)
		if len(rows) != 1 || rows[0]["held"] != true || rows[0]["intended_role"] != "后卫" {
			t.Fatal(rows)
		}
		check(hit("POST", applyPath+"/nudge", first, "", nil), 409)
		if err := db.Exec("UPDATE applications SET created_at=NOW()-interval '25 hours' WHERE id=?", aid).Error; err != nil {
			t.Fatal(err)
		}
		rows = array(hit("GET", student+"/me/applications?offset=80&focus="+aid, first, "", nil), 200)
		if len(rows) != 1 || rows[0]["held"] != nil || rows[0]["can_nudge"] != true || rows[0]["team"].(map[string]any)["id"] != publicID {
			t.Fatal(rows)
		}
		for range 2 {
			check(hit("POST", applyPath+"/nudge", first, "", nil), 204)
		}
		var n int64
		if err := db.Table("notifications").Where("type='APPLICATION_NUDGE' AND reference=?", aid).Count(&n).Error; err != nil || n != 1 {
			t.Fatal(err, n)
		}
		check(hit("POST", applyPath+"/release", owner, "", nil), 204)
		check(hit("POST", applyPath+"/conversation", second, "", nil), 404)
		check(hit("PUT", student+"/me/chat-settings", first, "", map[string]any{"allow_strangers": false}), 204)
		a := object(hit("POST", applyPath+"/conversation", owner, "", nil), 201)
		b := object(hit("POST", recruitment+"/conversations", first, "", nil), 200)
		if a["id"] != b["id"] {
			t.Fatal("different application conversations")
		}
		check(hit("PUT", student+"/me/chat-settings", first, "", map[string]any{"allow_strangers": true}), 204)
	})
	pending := hit("GET", student+"/notifications?filter=pending", owner, "", nil)
	check(pending, 200)
	var pendingItems []map[string]any
	if err := json.Unmarshal(pending.Body.Bytes(), &pendingItems); err != nil || len(pendingItems) != 1 || pendingItems[0]["action_pending"] != true {
		t.Fatalf("expected pending approval, got %s", pending.Body.String())
	}
	check(hit("POST", student+"/notifications/"+pendingItems[0]["id"].(string)+"/read", owner, "", nil), 204)
	pending = hit("GET", student+"/notifications?filter=pending", owner, "", nil)
	check(pending, 200)
	if !strings.Contains(pending.Body.String(), pendingItems[0]["id"].(string)) {
		t.Fatal("reading a notification resolved its action")
	}
	accepted := object(hit("POST", applyPath+"/accept", owner, "accept", nil), 200)
	if accepted["status"] != "ACCEPTED" {
		t.Fatalf("expected accepted application, got %v", accepted)
	}
	check(hit("GET", recruitment+"/contacts", first, "", nil), 200)
	check(hit("GET", recruitment+"/contacts", second, "", nil), 404)
	firstID := object(hit("GET", student+"/me", first, "", nil), 200)["account"].(map[string]any)["id"]
	transfer := object(hit("POST", recruitment+"/transfers", owner, "start-transfer", map[string]any{"version": 1, "user_id": firstID}), 201)
	result := object(hit("POST", student+"/transfers/"+transfer["id"].(string)+"/accept", first, "finish-transfer", map[string]any{
		"version": 1, "contacts": []any{map[string]any{"type": "WECHAT", "value": "new-contact"}},
	}), 200)
	if result["status"] != "ACCEPTED" {
		t.Fatalf("unexpected transfer %v", result)
	}
	check(hit("POST", applyPath+"/conversation", owner, "", nil), 404)
	w := hit("GET", recruitment+"/contacts", owner, "", nil)
	check(w, 200)
	if !strings.Contains(w.Body.String(), "new-contact") || strings.Contains(w.Body.String(), "123456") {
		t.Fatal("contact replacement did not take effect")
	}
	check(hit("GET", student+"/me/recruitments?relation=joined", owner, "", nil), 200)
	check(hit("GET", recruitment+"/members", first, "", nil), 200)

	refresh := map[string]any{"refresh_token": firstAuth["refresh_token"]}
	rotated := object(hit("POST", student+"/auth/refresh", "", "", refresh), 200)
	check(hit("POST", student+"/auth/refresh", "", "", refresh), 401)
	check(hit("GET", admin+"/users", ops, "", nil), 200)
	check(hit("GET", admin+"/stats", ops, "", nil), 200)
	check(hit("POST", admin+"/users/"+firstID.(string)+"/disable", ops, "", map[string]any{"reason": "integration test"}), 204)
	check(hit("GET", recruitment, "", "", nil), 404)
	check(hit("GET", student+"/me", rotated["access_token"].(string), "", nil), 401)
	check(hit("GET", student+"/notifications", owner, "", nil), 200)
	if err := modules.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	expiring := upload(owner, "VERIFICATION")
	if err := db.Model(&assetdomain.Asset{}).Where("id=?", expiring).Update("delete_after", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	failDelete = true
	mu.Unlock()
	if err := modules.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	check(hit("GET", student+"/assets/"+expiring+"/content", owner, "", nil), 404)
	jobs := hit("GET", admin+"/jobs/assets", ops, "", nil)
	check(jobs, 200)
	if !strings.Contains(jobs.Body.String(), expiring) {
		t.Fatal("expected asset cleanup failure to be visible")
	}
	mu.Lock()
	failDelete = false
	mu.Unlock()
	check(hit("POST", admin+"/jobs/assets/"+expiring+"/retry", ops, "", nil), 204)
	if err := modules.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	_, stillExists := files["/private/teamup/assets/"+expiring]
	mu.Unlock()
	if stillExists {
		t.Fatal("cleanup left the object in storage")
	}

	policy := object(hit("GET", admin+"/policy", ops, "", nil), 200)
	policy["review_hours"] = "工作日集中审核"
	check(hit("PUT", admin+"/policy", ops, "", policy), 200)
	check(hit("PUT", admin+"/policy", ops, "", policy), 409)
	help := object(hit("GET", student+"/help", "", "", nil), 200)
	if help["review_hours"] != "工作日集中审核" {
		t.Fatal("published policy did not change")
	}
	firstRecruitment := student + "/recruitments/" + id
	check(hit("POST", firstRecruitment+"/cancel", owner, "", map[string]any{"reason": "活动调整"}), 200)
	summary := object(hit("GET", firstRecruitment, owner, "", nil), 200)
	if summary["status"] != "CANCELLED" || summary["description"] != "" || summary["location"] != "" {
		t.Fatal("cancelled activity exposed its previous details")
	}
	check(hit("GET", student+"/assets/"+qr+"/content", owner, "", nil), 404)

}

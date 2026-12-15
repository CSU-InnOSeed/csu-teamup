package application

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"csu-teamup/internal/modules/account/domain"
	accounts "csu-teamup/internal/modules/account/infrastructure"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Tokens struct {
	Access     string `json:"access_token"`
	Refresh    string `json:"refresh_token"`
	ExpiresIn  int    `json:"expires_in"`
	MustChange bool   `json:"must_change_password,omitempty"`
	ReturnTo   string `json:"return_to,omitempty"`
}

type tokenClaims struct {
	jwt.RegisteredClaims
	Kind    string `json:"kind"`
	Family  string `json:"sid"`
	Version int64  `json:"ver"`
	Until   int64  `json:"until"`
}

const accessTTL = 15 * time.Minute

var (
	invalidCredentials = shared.Problem(401, "invalid_credentials")
	dummyPasswordHash  = func() []byte {
		hash, err := bcrypt.GenerateFromPassword([]byte("teamup-invalid-password"), bcrypt.DefaultCost)
		if err != nil {
			panic(err)
		}
		return hash
	}()
)

const renewSession = `
if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end
local current = redis.call('GET', KEYS[1])
if not current then return 0 end
if ARGV[2] ~= '' then
 if current ~= ARGV[2] then return 0 end
 redis.call('SET', KEYS[1], ARGV[3], 'EX', ARGV[1])
else
 redis.call('EXPIRE', KEYS[1], ARGV[1])
end
return 1
`

const revokeSession = `
redis.call('SET', KEYS[2], '1', 'EX', 2592000)
redis.call('DEL', KEYS[1])
return 1
`

func familyKeys(family string) []string {
	prefix := "teamup:auth:{" + family + "}:"
	return []string{prefix + "refresh", prefix + "revoked"}
}

func (s *Service) newTokens(ctx context.Context, p domain.Principal, until time.Time, previous string) (Tokens, error) {
	t := shared.Now()
	refreshID := rand.Text()
	idle := min(int64(7*24*3600), until.Unix()-t.Unix())
	if idle <= 0 {
		return Tokens{}, shared.ErrAuth
	}
	sign := func(kind, id string, ttl time.Duration) (string, error) {
		c := tokenClaims{
			RegisteredClaims: jwt.RegisteredClaims{Issuer: "csu-teamup", Subject: shared.Number(p.ID), Audience: jwt.ClaimStrings{p.Realm}, ID: id,
				IssuedAt: jwt.NewNumericDate(t), ExpiresAt: jwt.NewNumericDate(shared.Earlier(t.Add(ttl), until))},
			Kind: kind, Family: p.Family, Version: p.Version, Until: until.Unix(),
		}
		return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.Secret)
	}
	access, err := sign("access", rand.Text(), accessTTL)
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := sign("refresh", refreshID, 30*24*time.Hour)
	if err != nil {
		return Tokens{}, err
	}
	keys := familyKeys(p.Family)
	if previous == "" {
		err = s.Redis.Set(ctx, keys[0], refreshID, idle)
	} else {
		var result int64
		result, err = s.Redis.Eval(ctx, renewSession, keys, []string{shared.Number(idle), previous, refreshID})
		if err == nil && result != 1 {
			return Tokens{}, shared.ErrAuth
		}
	}
	if err != nil {
		return Tokens{}, shared.ErrUnavailable
	}
	return Tokens{Access: access, Refresh: refresh, ExpiresIn: int(min(int64(accessTTL.Seconds()), idle))}, nil
}

func (s *Service) principal(ctx context.Context, raw, realm, kind string) (domain.Principal, tokenClaims, bool, error) {
	var c tokenClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return s.Secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("csu-teamup"), jwt.WithAudience(realm), jwt.WithExpirationRequired())
	id, _ := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil || c.Kind != kind || id <= 0 || c.Family == "" || c.ID == "" {
		return domain.Principal{}, c, false, shared.ErrAuth
	}
	p := domain.Principal{ID: shared.ID(id), Realm: realm, Family: c.Family, Version: c.Version}
	var mustChange bool
	db := s.DB.WithContext(ctx)
	if realm == "admin" {
		var a domain.Admin
		err = db.Take(&a, "id=? AND auth_version=? AND status='ACTIVE'", p.ID, p.Version).Error
		mustChange = a.MustChange
	} else {
		var u domain.User
		err = db.Take(&u, "id=? AND auth_version=? AND status='ACTIVE'", p.ID, p.Version).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Principal{}, c, false, shared.ErrAuth
	}
	return p, c, mustChange, err
}

func (s *Service) Authenticate(ctx context.Context, raw, realm string) (domain.Principal, bool, error) {
	p, c, change, err := s.principal(ctx, raw, realm, "access")
	if err != nil {
		return p, false, err
	}
	idle := min(int64(7*24*3600), c.Until-shared.Now().Unix())
	if idle <= 0 {
		return p, false, shared.ErrAuth
	}
	ok, err := s.Redis.Eval(ctx, renewSession, familyKeys(p.Family), []string{shared.Number(idle), "", ""})
	if err != nil {
		return p, false, shared.ErrUnavailable
	}
	if ok != 1 {
		return p, false, shared.ErrAuth
	}
	return p, change, nil
}

func (s *Service) Refresh(ctx context.Context, raw, realm string) (Tokens, error) {
	p, c, change, err := s.principal(ctx, raw, realm, "refresh")
	if err != nil {
		return Tokens{}, err
	}
	tokens, err := s.newTokens(ctx, p, time.Unix(c.Until, 0), c.ID)
	tokens.MustChange = change
	return tokens, err
}

func (s *Service) Logout(ctx context.Context, p domain.Principal) error {
	_, err := s.Redis.Eval(ctx, revokeSession, familyKeys(p.Family), nil)
	if err != nil {
		return shared.ErrUnavailable
	}
	return nil
}

type SMSInput struct {
	Phone   string `json:"phone"`
	Purpose string `json:"purpose"`
}

type EmailInput struct {
	Email   string `json:"email"`
	Purpose string `json:"purpose"`
}

type RegisterInput struct {
	domain.EmailProof
	Username  string `json:"username"`
	Password  string `json:"password"`
	Agreement string `json:"agreement_version"`
	ReturnTo  string `json:"return_to"`
}

type LoginInput struct {
	Account  string `json:"account"`
	Password string `json:"password"`
	ReturnTo string `json:"return_to"`
}

type UsernameAvailability struct {
	Available bool `json:"available"`
}

type Challenge struct {
	ID          string `json:"challenge_id"`
	ExpiresIn   int    `json:"expires_in"`
	ResendAfter int    `json:"resend_after"`
}

const reserveChallenge = `
if tonumber(redis.call('GET',KEYS[2]) or '0') >= 10 then return -1 end
if not redis.call('SET',KEYS[1],ARGV[1],'EX',60,'NX') then return redis.call('TTL',KEYS[1])+1 end
return 0
`

const sentChallenge = `
if redis.call('GET',KEYS[1]) ~= ARGV[1] then return 0 end
redis.call('INCR',KEYS[2])
redis.call('EXPIRE',KEYS[2],ARGV[3])
redis.call('DEL',KEYS[3])
redis.call('HSET',KEYS[3],'id',ARGV[1],'digest',ARGV[2],'attempts',0)
redis.call('EXPIRE',KEYS[3],300)
return 1
`

const checkChallenge = `
if redis.call('HGET',KEYS[1],'id') ~= ARGV[1] then return 0 end
if redis.call('HGET',KEYS[1],'digest') == ARGV[2] then
 redis.call('DEL',KEYS[1])
 return 1
end
if redis.call('HINCRBY',KEYS[1],'attempts',1) >= 5 then redis.call('DEL',KEYS[1]) end
return 0
`

func (s *Service) challengePrefix(channel, target string) string {
	return "teamup:" + channel + ":{" + s.Cipher.Digest(target) + "}:"
}

func (s *Service) reserveChallenge(ctx context.Context, prefix, rateCode string) (string, int64, error) {
	stamp := shared.Now().In(shared.Shanghai())
	y, m, d := stamp.Date()
	dailyTTL := time.Date(y, m, d+1, 0, 0, 0, 0, shared.Shanghai()).Unix() - stamp.Unix()
	id := rand.Text()
	delay, err := s.Redis.Eval(ctx, reserveChallenge, []string{prefix + "cooldown", prefix + stamp.Format("2006-01-02")}, []string{id})
	if err != nil {
		return "", 0, shared.ErrUnavailable
	}
	if delay < 0 {
		delay = dailyTTL
	}
	if delay > 0 {
		return "", 0, &shared.Error{Status: 429, Code: rateCode, Retry: delay}
	}
	return id, dailyTTL, nil
}

func (s *Service) saveChallenge(ctx context.Context, prefix, purpose string, user shared.ID, id, digest string, dailyTTL int64) error {
	stamp := shared.Now().In(shared.Shanghai())
	keys := []string{prefix + "cooldown", prefix + stamp.Format("2006-01-02"), prefix + purpose + ":" + shared.Number(user)}
	ok, err := s.Redis.Eval(ctx, sentChallenge, keys, []string{id, digest, shared.Number(dailyTTL)})
	if err != nil || ok != 1 {
		return shared.ErrUnavailable
	}
	return nil
}

func (s *Service) consumeChallenge(ctx context.Context, key, id, digest, invalidCode string) error {
	ok, err := s.Redis.Eval(ctx, checkChallenge, []string{key}, []string{id, digest})
	if err != nil {
		return shared.ErrUnavailable
	}
	if ok != 1 {
		return shared.Problem(422, invalidCode)
	}
	return nil
}

func (s *Service) SendSMS(ctx context.Context, user shared.ID, input SMSInput) (Challenge, error) {
	phone, err := domain.NormalizePhone(input.Phone)
	if err != nil {
		return Challenge{}, err
	}
	purpose := input.Purpose
	switch purpose {
	case "appeal":
		user = 0
	case "bind":
		if user == 0 {
			return Challenge{}, shared.ErrAuth
		}
		var u domain.User
		if err := s.DB.WithContext(ctx).Take(&u, "id = ? AND status = 'ACTIVE'", user).Error; err != nil {
			return Challenge{}, storage.Missing(err)
		}
		if u.Phone != nil {
			return Challenge{}, shared.Problem(409, "phone_already_bound")
		}
	case "change_old", "deletion":
		var u domain.User
		if user == 0 {
			return Challenge{}, shared.ErrAuth
		}
		if err := s.DB.WithContext(ctx).Take(&u, "id = ? AND status = 'ACTIVE'", user).Error; err != nil {
			return Challenge{}, storage.Missing(err)
		}
		if u.Phone == nil || *u.Phone != phone {
			return Challenge{}, shared.ErrInvalid
		}
	case "change_new":
		if user == 0 {
			return Challenge{}, shared.ErrAuth
		}
	default:
		return Challenge{}, shared.ErrInvalid
	}
	id, dailyTTL, err := s.reserveChallenge(ctx, s.challengePrefix("sms", phone), "sms_rate_limited")
	if err != nil {
		return Challenge{}, err
	}
	r, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return Challenge{}, err
	}
	code := fmt.Sprintf("%06d", r.Int64())
	if err := s.SMS.Send(ctx, phone, code, purpose, id); err != nil {
		return Challenge{}, shared.Problem(503, "sms_send_failed")
	}
	digest := s.Cipher.Digest("sms:" + phone + ":" + purpose + ":" + shared.Number(user) + ":" + id + ":" + code)
	if err := s.saveChallenge(ctx, s.challengePrefix("sms", phone), purpose, user, id, digest, dailyTTL); err != nil {
		return Challenge{}, err
	}
	return Challenge{ID: id, ExpiresIn: 300, ResendAfter: 60}, nil
}

func (s *Service) ConsumeSMS(ctx context.Context, user shared.ID, p domain.Proof, purpose string) (string, error) {
	phone, err := domain.NormalizePhone(p.Phone)
	if err != nil || !shared.ValidLength(p.Challenge, 1, 128) || len(p.Code) != 6 {
		return "", shared.Problem(422, "invalid_sms_code")
	}
	key := s.challengePrefix("sms", phone) + purpose + ":" + shared.Number(user)
	digest := s.Cipher.Digest("sms:" + phone + ":" + purpose + ":" + shared.Number(user) + ":" + p.Challenge + ":" + p.Code)
	return phone, s.consumeChallenge(ctx, key, p.Challenge, digest, "invalid_sms_code")
}

func (s *Service) SendEmail(ctx context.Context, user shared.ID, input EmailInput) (Challenge, error) {
	email, err := domain.NormalizeEmail(input.Email)
	if err != nil {
		return Challenge{}, err
	}
	switch input.Purpose {
	case "reset":
		return s.sendReset(ctx, email)
	case "register":
		if user != 0 {
			return Challenge{}, shared.ErrInvalid
		}
		var u domain.User
		err := s.DB.WithContext(ctx).Take(&u, "email = ?", email).Error
		if err == nil {
			if len(u.PasswordHash) > 0 {
				return Challenge{}, shared.Problem(409, "email_already_registered")
			}
			if u.Status != "ACTIVE" {
				return Challenge{}, shared.Problem(403, "account_restricted")
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return Challenge{}, err
		}
	case "appeal":
		user = 0
	case "bind":
		if user == 0 {
			return Challenge{}, shared.ErrAuth
		}
		var u domain.User
		if err := s.DB.WithContext(ctx).Take(&u, "id = ? AND status = 'ACTIVE'", user).Error; err != nil {
			return Challenge{}, storage.Missing(err)
		}
		if u.Email != nil {
			return Challenge{}, shared.Problem(409, "email_already_bound")
		}
	case "change_old", "deletion":
		if user == 0 {
			return Challenge{}, shared.ErrAuth
		}
		var u domain.User
		if err := s.DB.WithContext(ctx).Take(&u, "id = ? AND status = 'ACTIVE'", user).Error; err != nil {
			return Challenge{}, storage.Missing(err)
		}
		if u.Email == nil || *u.Email != email {
			return Challenge{}, shared.ErrInvalid
		}
	case "change_new":
		if user == 0 {
			return Challenge{}, shared.ErrAuth
		}
	default:
		return Challenge{}, shared.ErrInvalid
	}
	id, dailyTTL, err := s.reserveChallenge(ctx, s.challengePrefix("mail", email), "email_rate_limited")
	if err != nil {
		return Challenge{}, err
	}
	r, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return Challenge{}, err
	}
	code := fmt.Sprintf("%06d", r.Int64())
	if err := s.Mail.Send(ctx, email, code, input.Purpose, id); err != nil {
		return Challenge{}, shared.Problem(503, "email_send_failed")
	}
	digest := s.Cipher.Digest("mail:" + email + ":" + input.Purpose + ":" + shared.Number(user) + ":" + id + ":" + code)
	if err := s.saveChallenge(ctx, s.challengePrefix("mail", email), input.Purpose, user, id, digest, dailyTTL); err != nil {
		return Challenge{}, err
	}
	return Challenge{ID: id, ExpiresIn: 300, ResendAfter: 60}, nil
}

func (s *Service) ConsumeEmail(ctx context.Context, user shared.ID, p domain.EmailProof, purpose string) (string, error) {
	email, err := domain.NormalizeEmail(p.Email)
	if err != nil || !shared.ValidLength(p.Challenge, 1, 128) || len(p.Code) != 6 {
		return "", shared.Problem(422, "invalid_email_code")
	}
	key := s.challengePrefix("mail", email) + purpose + ":" + shared.Number(user)
	digest := s.Cipher.Digest("mail:" + email + ":" + purpose + ":" + shared.Number(user) + ":" + p.Challenge + ":" + p.Code)
	return email, s.consumeChallenge(ctx, key, p.Challenge, digest, "invalid_email_code")
}

func validateReturnTo(returnTo string) error {
	if returnTo == "" {
		return nil
	}
	u, err := url.ParseRequestURI(returnTo)
	if err != nil || u.IsAbs() || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") {
		return shared.ErrInvalid
	}
	return nil
}

func usernameExists(tx *gorm.DB, username string, exclude shared.ID) (bool, error) {
	q := tx.Model(&domain.User{}).Where("LOWER(username) = LOWER(?)", username)
	if exclude != 0 {
		q = q.Where("id <> ?", exclude)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// Register verifies the email challenge and either upgrades an account created
// before password registration, or creates a new student account. Usernames
// are unique regardless of letter case.
func (s *Service) Register(ctx context.Context, in RegisterInput) (Tokens, error) {
	agreement := strings.TrimSpace(in.Agreement)
	if !shared.ValidLength(agreement, 1, 100) {
		return Tokens{}, shared.ErrInvalid
	}
	if err := validateReturnTo(in.ReturnTo); err != nil {
		return Tokens{}, err
	}
	username, err := domain.NormalizeUsername(in.Username)
	if err != nil {
		return Tokens{}, err
	}
	hash, err := StudentPasswordHash(in.Password)
	if err != nil {
		return Tokens{}, err
	}
	email, err := s.ConsumeEmail(ctx, 0, in.EmailProof, "register")
	if err != nil {
		return Tokens{}, err
	}
	var u domain.User
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&u, "email = ?", email).Error
		switch {
		case err == nil:
			if len(u.PasswordHash) > 0 {
				return shared.Problem(409, "email_already_registered")
			}
			if u.Status != "ACTIVE" {
				return shared.Problem(403, "account_restricted")
			}
			if taken, err := usernameExists(tx, username, u.ID); err != nil {
				return err
			} else if taken {
				return shared.Problem(409, "username_unavailable")
			}
			u.Username = &username
			u.PasswordHash = hash
			u.Agreement = agreement
			u.AuthVersion++
			return tx.Model(&u).Updates(map[string]any{
				"username": username, "password_hash": hash, "agreement": agreement, "auth_version": u.AuthVersion,
			}).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			if taken, err := usernameExists(tx, username, 0); err != nil {
				return err
			} else if taken {
				return shared.Problem(409, "username_unavailable")
			}
			id := s.ID()
			u = domain.User{ID: id, Email: &email, Username: &username, PasswordHash: hash, Nickname: username,
				Status: "ACTIVE", AuthVersion: 1, Agreement: agreement}
			return tx.Create(&u).Error
		default:
			return err
		}
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return Tokens{}, shared.Problem(409, "username_unavailable")
	}
	if err != nil {
		return Tokens{}, err
	}
	t, err := s.newTokens(ctx, domain.Principal{ID: u.ID, Realm: "student", Family: rand.Text(), Version: u.AuthVersion}, shared.Now().Add(30*24*time.Hour), "")
	t.ReturnTo = in.ReturnTo
	return t, err
}

// Login accepts the username or email chosen at registration together with the
// account password.
func (s *Service) Login(ctx context.Context, in LoginInput) (Tokens, error) {
	if err := validateReturnTo(in.ReturnTo); err != nil {
		return Tokens{}, err
	}
	account := strings.TrimSpace(in.Account)
	if account == "" || len(in.Password) == 0 || len(in.Password) > 72 {
		return Tokens{}, invalidCredentials
	}
	db := s.DB.WithContext(ctx)
	var u domain.User
	var err error
	if strings.Contains(account, "@") {
		email, normalizeErr := domain.NormalizeEmail(account)
		if normalizeErr != nil {
			return Tokens{}, invalidCredentials
		}
		err = db.Take(&u, "email = ?", email).Error
	} else {
		username, normalizeErr := domain.NormalizeUsername(account)
		if normalizeErr != nil {
			return Tokens{}, invalidCredentials
		}
		err = db.Take(&u, "LOWER(username) = LOWER(?)", username).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Spend the same bcrypt work as a real password check so unknown
		// accounts cannot be identified by response time.
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(in.Password))
		return Tokens{}, invalidCredentials
	}
	if err != nil {
		return Tokens{}, err
	}
	if len(u.PasswordHash) == 0 || bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(in.Password)) != nil {
		return Tokens{}, invalidCredentials
	}
	if u.Status != "ACTIVE" {
		return Tokens{}, shared.Problem(403, "account_restricted")
	}
	if s.SingleLogin {
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := storage.Lock(tx, &u, u.ID); err != nil {
				return err
			}
			u.AuthVersion++
			return tx.Model(&u).Update("auth_version", u.AuthVersion).Error
		})
		if err != nil {
			return Tokens{}, err
		}
	}
	t, err := s.newTokens(ctx, domain.Principal{ID: u.ID, Realm: "student", Family: rand.Text(), Version: u.AuthVersion}, shared.Now().Add(30*24*time.Hour), "")
	t.ReturnTo = in.ReturnTo
	if err == nil {
		// Only record logins related to recent resets. Routine logins are excluded.
		_ = db.Exec(`INSERT INTO events(id,user_id,type,reference,channel,created_at)
 SELECT gen_random_uuid()::text, ?, 'reset_login', 0, '', now()
 WHERE EXISTS(SELECT 1 FROM notifications WHERE user_id=? AND type='PASSWORD_RESET' AND created_at>=now()-interval '30 minutes')`, u.ID, u.ID).Error
	}
	return t, err
}

// UsernameAvailable lets the registration form check a candidate name before
// submitting. The uniqueness rule matches Register (case-insensitive).
func (s *Service) UsernameAvailable(ctx context.Context, raw string) (UsernameAvailability, error) {
	username, err := domain.NormalizeUsername(raw)
	if err != nil {
		return UsernameAvailability{}, err
	}
	taken, err := usernameExists(s.DB.WithContext(ctx), username, 0)
	if err != nil {
		return UsernameAvailability{}, err
	}
	return UsernameAvailability{Available: !taken}, nil
}

func (s *Service) AdminLogin(ctx context.Context, username, password string) (Tokens, error) {
	var a domain.Admin
	err := s.DB.WithContext(ctx).Take(&a, "username = ? AND status='ACTIVE'", username).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Tokens{}, shared.ErrAuth
	}
	if err != nil {
		return Tokens{}, err
	}
	if bcrypt.CompareHashAndPassword(a.PasswordHash, []byte(password)) != nil {
		return Tokens{}, shared.ErrAuth
	}
	t, err := s.newTokens(ctx, domain.Principal{ID: a.ID, Realm: "admin", Family: rand.Text(), Version: a.AuthVersion}, shared.Now().Add(30*24*time.Hour), "")
	t.MustChange = a.MustChange
	return t, err
}

func PasswordHash(password string) ([]byte, error) {
	if len(password) < 12 || len(password) > 72 {
		return nil, shared.ErrInvalid
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

func StudentPasswordHash(password string) ([]byte, error) {
	if len(password) < 8 || len(password) > 72 {
		return nil, shared.Problem(422, "invalid_password")
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

func (s *Service) ChangePassword(ctx context.Context, p domain.Principal, current, next string) error {
	hash, err := PasswordHash(next)
	if err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a domain.Admin
		if err := storage.Lock(tx, &a, p.ID); err != nil {
			return err
		}
		if bcrypt.CompareHashAndPassword(a.PasswordHash, []byte(current)) != nil {
			return shared.ErrAuth
		}
		return tx.Model(&a).Updates(map[string]any{"password_hash": hash, "auth_version": a.AuthVersion + 1, "must_change": false}).Error
	})
}

func (s *Service) ChangePhone(ctx context.Context, p domain.Principal, oldProof, newProof domain.Proof) error {
	var account domain.User
	if err := s.DB.WithContext(ctx).Take(&account, "id=? AND status='ACTIVE' AND auth_version=?", p.ID, p.Version).Error; err != nil {
		return storage.Missing(err)
	}
	expected, err := domain.NormalizePhone(oldProof.Phone)
	if err != nil || account.Phone == nil || *account.Phone != expected {
		return shared.ErrInvalid
	}
	old, err := s.ConsumeSMS(ctx, p.ID, oldProof, "change_old")
	if err != nil {
		return err
	}
	next, err := s.ConsumeSMS(ctx, p.ID, newProof, "change_new")
	if err != nil {
		return err
	}
	if old == next {
		return shared.ErrInvalid
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Phone == nil || *u.Phone != old || u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrState
		}
		return tx.Model(&u).Updates(map[string]any{"phone": next, "auth_version": u.AuthVersion + 1}).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return shared.Problem(409, "phone_unavailable")
	}
	return err
}

func (s *Service) ChangeEmail(ctx context.Context, p domain.Principal, oldProof, newProof domain.EmailProof) error {
	var account domain.User
	if err := s.DB.WithContext(ctx).Take(&account, "id=? AND status='ACTIVE' AND auth_version=?", p.ID, p.Version).Error; err != nil {
		return storage.Missing(err)
	}
	expected, err := domain.NormalizeEmail(oldProof.Email)
	if err != nil || account.Email == nil || *account.Email != expected {
		return shared.ErrInvalid
	}
	old, err := s.ConsumeEmail(ctx, p.ID, oldProof, "change_old")
	if err != nil {
		return err
	}
	next, err := s.ConsumeEmail(ctx, p.ID, newProof, "change_new")
	if err != nil {
		return err
	}
	if old == next {
		return shared.ErrInvalid
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Email == nil || *u.Email != old || u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrState
		}
		return tx.Model(&u).Updates(map[string]any{"email": next, "auth_version": u.AuthVersion + 1}).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return shared.Problem(409, "email_unavailable")
	}
	return err
}

func (s *Service) BindPhone(ctx context.Context, p domain.Principal, proof domain.Proof) error {
	var account domain.User
	if err := s.DB.WithContext(ctx).Take(&account, "id=? AND status='ACTIVE' AND auth_version=?", p.ID, p.Version).Error; err != nil {
		return storage.Missing(err)
	}
	if account.Phone != nil {
		return shared.Problem(409, "phone_already_bound")
	}
	phone, err := s.ConsumeSMS(ctx, p.ID, proof, "bind")
	if err != nil {
		return err
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Phone != nil || u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrState
		}
		return tx.Model(&u).Update("phone", phone).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return shared.Problem(409, "phone_unavailable")
	}
	return err
}

func (s *Service) BindEmail(ctx context.Context, p domain.Principal, proof domain.EmailProof) error {
	var account domain.User
	if err := s.DB.WithContext(ctx).Take(&account, "id=? AND status='ACTIVE' AND auth_version=?", p.ID, p.Version).Error; err != nil {
		return storage.Missing(err)
	}
	if account.Email != nil {
		return shared.Problem(409, "email_already_bound")
	}
	email, err := s.ConsumeEmail(ctx, p.ID, proof, "bind")
	if err != nil {
		return err
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Email != nil || u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrState
		}
		return tx.Model(&u).Update("email", email).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return shared.Problem(409, "email_unavailable")
	}
	return err
}

func (s *Service) RequireActive(tx *gorm.DB, id shared.ID) error {
	return accounts.RequireActive(tx, id)
}

func (s *Service) LockUserStatus(tx *gorm.DB, id shared.ID) (string, error) {
	return accounts.LockUserStatus(tx, id)
}

func (s *Service) RequireSession(tx *gorm.DB, actor domain.Principal) error {
	return accounts.RequireSession(tx, actor)
}

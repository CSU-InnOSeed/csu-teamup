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
	case "login", "appeal":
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
	case "login", "appeal":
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

func (s *Service) SMSLogin(ctx context.Context, p domain.Proof, agreement, returnTo string) (Tokens, error) {
	if agreement == "" || len(agreement) > 100 {
		return Tokens{}, shared.ErrInvalid
	}
	if returnTo != "" {
		u, err := url.ParseRequestURI(returnTo)
		if err != nil || u.IsAbs() || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") {
			return Tokens{}, shared.ErrInvalid
		}
	}
	phone, err := s.ConsumeSMS(ctx, 0, p, "login")
	if err != nil {
		return Tokens{}, err
	}
	var u domain.User
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		id := s.ID()
		candidate := domain.User{ID: id, Phone: &phone, Nickname: "同学" + shared.Number(id%100000000), Status: "ACTIVE", AuthVersion: 1, Agreement: agreement}
		insert := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "phone"}}, DoNothing: true}).Create(&candidate)
		if insert.Error != nil {
			return insert.Error
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&u, "phone = ?", phone).Error; err != nil {
			return err
		}
		if u.Status != "ACTIVE" {
			return shared.Problem(403, "account_restricted")
		}
		if s.SingleLogin && insert.RowsAffected == 0 {
			u.AuthVersion++
		}
		return tx.Model(&u).Updates(map[string]any{"auth_version": u.AuthVersion, "agreement": agreement}).Error
	})
	if err != nil {
		return Tokens{}, err
	}
	t, err := s.newTokens(ctx, domain.Principal{ID: u.ID, Realm: "student", Family: rand.Text(), Version: u.AuthVersion}, shared.Now().Add(30*24*time.Hour), "")
	t.ReturnTo = returnTo
	return t, err
}

func (s *Service) EmailLogin(ctx context.Context, p domain.EmailProof, agreement, returnTo string) (Tokens, error) {
	if agreement == "" || len(agreement) > 100 {
		return Tokens{}, shared.ErrInvalid
	}
	if returnTo != "" {
		u, err := url.ParseRequestURI(returnTo)
		if err != nil || u.IsAbs() || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") {
			return Tokens{}, shared.ErrInvalid
		}
	}
	email, err := s.ConsumeEmail(ctx, 0, p, "login")
	if err != nil {
		return Tokens{}, err
	}
	var u domain.User
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		id := s.ID()
		candidate := domain.User{ID: id, Email: &email, Nickname: "同学" + shared.Number(id%100000000), Status: "ACTIVE", AuthVersion: 1, Agreement: agreement}
		insert := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "email"}}, DoNothing: true}).Create(&candidate)
		if insert.Error != nil {
			return insert.Error
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&u, "email = ?", email).Error; err != nil {
			return err
		}
		if u.Status != "ACTIVE" {
			return shared.Problem(403, "account_restricted")
		}
		if s.SingleLogin && insert.RowsAffected == 0 {
			u.AuthVersion++
		}
		return tx.Model(&u).Updates(map[string]any{"auth_version": u.AuthVersion, "agreement": agreement}).Error
	})
	if err != nil {
		return Tokens{}, err
	}
	t, err := s.newTokens(ctx, domain.Principal{ID: u.ID, Realm: "student", Family: rand.Text(), Version: u.AuthVersion}, shared.Now().Add(30*24*time.Hour), "")
	t.ReturnTo = returnTo
	return t, err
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

package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Middleware struct {
	Limit             func(context.Context, string, time.Duration, int) error
	AuthenticateToken func(context.Context, string, string) (accountdomain.Principal, bool, error)
	Allowed           func(context.Context, shared.ID, string) (bool, error)
}

func Context(c *gin.Context) context.Context { return c.Request.Context() }

func (a Middleware) Gateway(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		err := a.Limit(Context(c), "gateway:"+ip, time.Minute, 900)
		if err != nil {
			openRead := !admin && c.Request.Method == "GET" && c.GetHeader("Authorization") == ""
			if !(errors.Is(err, shared.ErrUnavailable) && openRead) {
				Fail(c, err)
				return
			}
		}
		c.Next()
	}
}

func (a Middleware) Rate(key string, limit int) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := a.Limit(Context(c), key+":"+c.ClientIP(), time.Minute, limit); err != nil {
			Fail(c, err)
			return
		}
		c.Next()
	}
}

func (a Middleware) Authenticate(realm string, optional bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if optional && (strings.HasPrefix(c.FullPath(), "/api/v1/auth/account-appeals") || strings.HasSuffix(c.FullPath(), "/auth/refresh") ||
			strings.HasSuffix(c.FullPath(), "/auth/login") || strings.HasSuffix(c.FullPath(), "/auth/register")) {
			c.Next()
			return
		}
		raw := c.GetHeader("Authorization")
		if raw == "" && optional {
			c.Next()
			return
		}
		kind, value, ok := strings.Cut(raw, " ")
		if !ok || !strings.EqualFold(kind, "Bearer") || value == "" {
			Fail(c, shared.ErrAuth)
			return
		}
		p, change, err := a.AuthenticateToken(Context(c), value, realm)
		if err != nil {
			Fail(c, err)
			return
		}
		if change && !strings.HasSuffix(c.FullPath(), "/auth/password") && !strings.HasSuffix(c.FullPath(), "/auth/logout") {
			Fail(c, &shared.Error{Status: 403, Code: "password_change_required"})
			return
		}
		c.Set("principal", p)
		c.Next()
	}
}

func Principal(c *gin.Context) accountdomain.Principal {
	p, _ := c.Get("principal")
	out, _ := p.(accountdomain.Principal)
	return out
}

func Actor(c *gin.Context) shared.ID { return Principal(c).ID }

func RequireUser(c *gin.Context) {
	if Actor(c) == 0 {
		Fail(c, shared.ErrAuth)
		return
	}
	c.Next()
}

func (a Middleware) Permission(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := a.Allowed(Context(c), Actor(c), name)
		if err != nil {
			Fail(c, err)
			return
		}
		if !ok {
			Fail(c, shared.ErrForbidden)
			return
		}
		c.Next()
	}
}

func Fail(c *gin.Context, err error) {
	if errors.Is(c.Request.Context().Err(), context.Canceled) && errors.Is(err, context.Canceled) {
		c.Set("error_code", "client_closed_request")
		c.AbortWithStatus(499)
		return
	}
	var e *shared.Error
	switch {
	case errors.As(err, &e):
	case errors.Is(err, gorm.ErrRecordNotFound):
		e = shared.ErrMissing
	case errors.Is(err, gorm.ErrDuplicatedKey):
		e = &shared.Error{Status: 409, Code: "already_exists"}
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		e = shared.ErrInvalid
	default:
		e = shared.ErrUnavailable
		var driver interface{ SQLState() string }
		details := ""
		if errors.As(err, &driver) {
			details = driver.SQLState()
		}
		slog.ErrorContext(Context(c), "request failed", "request_id", c.GetString("request_id"), "route", c.FullPath(), "sqlstate", details)
	}
	if e.Retry > 0 {
		c.Header("Retry-After", strconv.FormatInt(e.Retry, 10))
	}
	c.Set("error_code", e.Code)
	c.AbortWithStatusJSON(e.Status, gin.H{"code": e.Code, "request_id": c.GetString("request_id")})
}

func Reply[T any](c *gin.Context, status int, v T, err error) {
	if err != nil {
		Fail(c, err)
		return
	}
	c.JSON(status, v)
}

func Respond[T any](c *gin.Context, status int, fn func() (T, error)) {
	v, err := fn()
	Reply(c, status, v, err)
}

func Done(c *gin.Context, err error) {
	if err != nil {
		Fail(c, err)
		return
	}
	c.Status(204)
}

func Body[T any](c *gin.Context, optional bool) (T, bool) {
	var in T
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
	d.DisallowUnknownFields()
	err := d.Decode(&in)
	if optional && errors.Is(err, io.EOF) {
		return in, true
	}
	if err != nil || d.Decode(new(json.RawMessage)) != io.EOF {
		Fail(c, shared.ErrInvalid)
		return in, false
	}
	return in, true
}

func IDParam(c *gin.Context, key string) shared.ID { return parseID(c.Param(key)) }

func IDQuery(c *gin.Context, key string) shared.ID { return parseID(c.Query(key)) }

func parseID(s string) shared.ID {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return shared.ID(id)
}

func Page(c *gin.Context) (int, int) {
	l, _ := strconv.Atoi(c.Query("limit"))
	if l <= 0 {
		l = 20
	}
	o, _ := strconv.Atoi(c.Query("offset"))
	return min(l, 50), max(0, o)
}

func ParameterIDs(keys ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, key := range keys {
			if IDParam(c, key) == 0 {
				Fail(c, shared.ErrMissing)
				return
			}
		}
		c.Next()
	}
}

func SendFile(c *gin.Context, file assetdomain.File, err error) {
	if err != nil {
		Fail(c, err)
		return
	}
	defer file.Body.Close()
	c.DataFromReader(200, -1, file.MIME, file.Body, nil)
}

type ReasonInput struct {
	Reason  string `json:"reason"`
	Version int    `json:"version"`
}

type RefreshInput struct {
	Refresh string `json:"refresh_token"`
}

type PasswordInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

package bootstrap

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"

	accounthttp "csu-teamup/internal/modules/account/interfaces/http"
	assethttp "csu-teamup/internal/modules/asset/interfaces/http"
	campushttp "csu-teamup/internal/modules/campus/interfaces/http"
	chathttp "csu-teamup/internal/modules/chat/interfaces/http"
	governancehttp "csu-teamup/internal/modules/governance/interfaces/http"
	notificationhttp "csu-teamup/internal/modules/notification/interfaces/http"
	recruitmenthttp "csu-teamup/internal/modules/recruitment/interfaces/http"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Server struct {
	Modules Modules
	Log     *slog.Logger
	Origins []string
	Proxies []string
	Ready   func(context.Context) error
}

func (a *Server) Router() (*gin.Engine, error) {
	r := gin.New()
	if err := r.SetTrustedProxies(a.Proxies); err != nil {
		return nil, err
	}
	r.HandleMethodNotAllowed = true
	r.Use(a.request, gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		a.Log.Error("handler panicked", "request_id", c.GetString("request_id"), "route", c.FullPath())
		transport.Fail(c, &shared.Error{Status: 500, Code: "internal_error"})
	}), a.cors)
	r.NoRoute(func(c *gin.Context) { transport.Fail(c, shared.ErrMissing) })
	r.NoMethod(func(c *gin.Context) { transport.Fail(c, &shared.Error{Status: 405, Code: "method_not_allowed"}) })
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		readyCtx, cancel := context.WithTimeout(transport.Context(c), 2*time.Second)
		defer cancel()
		if err := a.Ready(readyCtx); err != nil {
			transport.Fail(c, shared.ErrUnavailable)
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})
	middleware := transport.Middleware{Limit: a.Modules.limiter.Limit, AuthenticateToken: a.Modules.Account.Authenticate, Allowed: a.Modules.Account.Allowed}
	api := r.Group("/api/v1", middleware.Gateway(false), middleware.Authenticate("student", true))
	student := api.Group("", transport.RequireUser)
	accounthttp.RegisterStudent(api, student, a.Modules.Account, middleware)
	campushttp.RegisterStudent(api, student, a.Modules.Campus)
	recruitmenthttp.RegisterStudent(api, student, a.Modules.Recruitment)
	chathttp.RegisterStudent(student, a.Modules.Chat)
	chathttp.RegisterWebSocket(api, a.Modules.Chat, a.Modules.ChatHub, a.Origins)
	assethttp.RegisterStudent(api, student, a.Modules.Asset)
	notificationhttp.RegisterStudent(student, a.Modules.Notification)
	governancehttp.RegisterStudent(api, student, a.Modules.Governance, middleware)
	admin := r.Group("/admin/api/v1", middleware.Gateway(true))
	accounthttp.RegisterAdminAuth(admin, a.Modules.Account, middleware)
	admin = admin.Group("", middleware.Authenticate("admin", false))
	accounthttp.RegisterAdmin(admin, a.Modules.Account, middleware)
	campushttp.RegisterAdmin(admin, a.Modules.Campus, middleware)
	recruitmenthttp.RegisterAdmin(admin, a.Modules.Recruitment, middleware)
	assethttp.RegisterAdmin(admin, a.Modules.Asset, middleware)
	governancehttp.RegisterAdmin(admin, a.Modules.Governance, middleware)
	return r, nil
}

func (a *Server) request(c *gin.Context) {
	start := time.Now()
	id := rand.Text()
	c.Set("request_id", id)
	c.Header("X-Request-ID", id)
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 11<<20)
	route := c.FullPath()
	if route == "" {
		route = "unmatched"
	}
	parent := otel.GetTextMapPropagator().Extract(transport.Context(c), propagation.HeaderCarrier(c.Request.Header))
	requestCtx, span := otel.Tracer("teamup.http").Start(parent, c.Request.Method+" "+route, trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.request.method", c.Request.Method), attribute.String("http.route", route)))
	defer span.End()
	c.Request = c.Request.WithContext(requestCtx)
	c.Next()
	status := c.Writer.Status()
	span.SetAttributes(attribute.Int("http.response.status_code", status), attribute.String("teamup.error_code", c.GetString("error_code")))
	if status >= 500 {
		span.SetStatus(codes.Error, c.GetString("error_code"))
	}
	a.Log.InfoContext(requestCtx, "http request", "request_id", id, "trace_id", span.SpanContext().TraceID().String(), "route", route,
		"method", c.Request.Method, "status", status, "error_code", c.GetString("error_code"), "elapsed_ms", time.Since(start).Milliseconds())
}

func (a *Server) cors(c *gin.Context) {
	origin := c.GetHeader("Origin")
	if origin != "" {
		c.Header("Vary", "Origin")
		if slices.Contains(a.Origins, origin) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Session-Mode")
			c.Header("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
		} else if c.Request.Method == http.MethodOptions {
			transport.Fail(c, shared.ErrForbidden)
			return
		}
	}
	if c.Request.Method == http.MethodOptions {
		c.AbortWithStatus(204)
		return
	}
	c.Next()
}

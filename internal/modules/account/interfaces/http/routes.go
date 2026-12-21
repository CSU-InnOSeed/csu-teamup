package http

import (
	"net/http"
	"strings"

	app "csu-teamup/internal/modules/account/application"
	"csu-teamup/internal/modules/account/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"

	"github.com/gin-gonic/gin"
)

// Browser clients opt in with a non-simple header. Other clients keep the JSON contract.
func sessionCookie(c *gin.Context, value string) *http.Cookie {
	name, path := "teamup_student_refresh", "/api/v1/auth"
	if strings.HasPrefix(c.FullPath(), "/admin/") {
		name, path = "teamup_admin_refresh", "/admin/api/v1/auth"
	}
	age := 30 * 24 * 60 * 60
	if value == "" {
		age = -1
	}
	return &http.Cookie{Name: name, Value: value, Path: path, MaxAge: age, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func refreshInput(c *gin.Context) (transport.RefreshInput, bool) {
	if c.GetHeader("X-Session-Mode") != "cookie" {
		return transport.Body[transport.RefreshInput](c, false)
	}
	raw, err := c.Cookie(sessionCookie(c, "").Name)
	if err != nil || raw == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "authentication_required"})
		return transport.RefreshInput{}, false
	}
	return transport.RefreshInput{Refresh: raw}, true
}

func respondTokens(c *gin.Context, issue func() (app.Tokens, error)) {
	t, err := issue()
	c.Header("Cache-Control", "no-store")
	if err != nil {
		transport.Fail(c, err)
		return
	}
	if c.GetHeader("X-Session-Mode") != "cookie" {
		c.JSON(200, t)
		return
	}
	http.SetCookie(c.Writer, sessionCookie(c, t.Refresh))
	c.JSON(200, gin.H{"access_token": t.Access, "expires_in": t.ExpiresIn, "must_change_password": t.MustChange, "return_to": t.ReturnTo})
}

func finishSession(c *gin.Context, err error) {
	if err == nil && c.GetHeader("X-Session-Mode") == "cookie" {
		http.SetCookie(c.Writer, sessionCookie(c, ""))
	}
	transport.Done(c, err)
}

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	r.POST("/auth/sms-challenges", middleware.Rate("sms", 60), func(c *gin.Context) {
		in, ok := transport.Body[app.SMSInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (app.Challenge, error) { return s.SendSMS(transport.Context(c), transport.Actor(c), in) })
		}
	})
	r.POST("/auth/email-challenges", middleware.Rate("email", 60), func(c *gin.Context) {
		in, ok := transport.Body[app.EmailInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (app.Challenge, error) { return s.SendEmail(transport.Context(c), transport.Actor(c), in) })
		}
	})
	r.POST("/auth/register", middleware.Rate("register", 30), func(c *gin.Context) {
		in, ok := transport.Body[app.RegisterInput](c, false)
		if ok {
			respondTokens(c, func() (app.Tokens, error) { return s.Register(transport.Context(c), in) })
		}
	})
	r.POST("/auth/password-reset", middleware.Rate("reset_password", 15), func(c *gin.Context) {
		in, ok := transport.Body[app.ResetPasswordInput](c, false)
		if ok {
			finishSession(c, s.ResetPassword(transport.Context(c), in))
		}
	})
	u.POST("/auth/password-change", middleware.Rate("change_password", 15), func(c *gin.Context) {
		in, ok := transport.Body[app.StudentPasswordInput](c, false)
		if ok {
			finishSession(c, s.ChangeStudentPassword(transport.Context(c), transport.Principal(c), in))
		}
	})
	u.POST("/auth/logout-others", middleware.Rate("logout_others", 10), func(c *gin.Context) {
		respondTokens(c, func() (app.Tokens, error) {
			return s.LogoutOthers(transport.Context(c), transport.Principal(c))
		})
	})
	r.POST("/auth/login", middleware.Rate("login", 90), func(c *gin.Context) {
		in, ok := transport.Body[app.LoginInput](c, false)
		if ok {
			respondTokens(c, func() (app.Tokens, error) { return s.Login(transport.Context(c), in) })
		}
	})
	r.GET("/auth/username-availability", middleware.Rate("username_check", 300), func(c *gin.Context) {
		transport.Respond(c, 200, func() (app.UsernameAvailability, error) {
			return s.UsernameAvailable(transport.Context(c), c.Query("username"))
		})
	})
	r.POST("/auth/refresh", func(c *gin.Context) {
		in, ok := refreshInput(c)
		if ok {
			respondTokens(c, func() (app.Tokens, error) { return s.Refresh(transport.Context(c), in.Refresh, "student") })
		}
	})
	r.POST("/auth/logout", transport.RequireUser, func(c *gin.Context) { finishSession(c, s.Logout(transport.Context(c), transport.Principal(c))) })
	u.GET("/me", func(c *gin.Context) {
		v, err := s.MyAccount(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.POST("/me/username-requests", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Username string `json:"username"`
		}](c, false)
		if ok {
			transport.Done(c, s.RequestUsername(transport.Context(c), transport.Actor(c), in.Username))
		}
	})
	u.PATCH("/me", func(c *gin.Context) {
		in, ok := transport.Body[domain.ProfileChange](c, false)
		if ok {
			transport.Respond(c, 200, func() (domain.User, error) { return s.EditProfile(transport.Context(c), transport.Actor(c), in) })
		}
	})
	u.POST("/me/email-bind", func(c *gin.Context) {
		in, ok := transport.Body[domain.EmailProof](c, false)
		if ok {
			transport.Done(c, s.BindEmail(transport.Context(c), transport.Principal(c), in))
		}
	})
	type phoneInput struct {
		Phone string `json:"phone"`
	}
	u.POST("/me/phone-bind", func(c *gin.Context) {
		in, ok := transport.Body[phoneInput](c, false)
		if ok {
			transport.Done(c, s.BindPhone(transport.Context(c), transport.Principal(c), in.Phone))
		}
	})
	u.POST("/me/phone-change", func(c *gin.Context) {
		in, ok := transport.Body[phoneInput](c, false)
		if ok {
			finishSession(c, s.ChangePhone(transport.Context(c), transport.Principal(c), in.Phone))
		}
	})
	u.POST("/me/email-change", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Old domain.EmailProof `json:"old"`
			New domain.EmailProof `json:"new"`
		}](c, false)
		if ok {
			finishSession(c, s.ChangeEmail(transport.Context(c), transport.Principal(c), in.Old, in.New))
		}
	})
	u.POST("/me/deletion-request", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			domain.DeletionProof
			Confirmed bool `json:"confirmed"`
		}](c, false)
		if ok {
			finishSession(c, s.RequestDeletion(transport.Context(c), transport.Principal(c), in.DeletionProof, in.Confirmed))
		}
	})
}

func RegisterAdminAuth(r *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	r.POST("/auth/login", middleware.Rate("admin_login", 10), func(c *gin.Context) {
		in, ok := transport.Body[transport.PasswordInput](c, false)
		if ok {
			respondTokens(c, func() (app.Tokens, error) { return s.AdminLogin(transport.Context(c), in.Username, in.Password) })
		}
	})
	r.POST("/auth/refresh", func(c *gin.Context) {
		in, ok := refreshInput(c)
		if ok {
			respondTokens(c, func() (app.Tokens, error) { return s.Refresh(transport.Context(c), in.Refresh, "admin") })
		}
	})
}

func RegisterAdmin(g *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	g.POST("/auth/logout", func(c *gin.Context) { finishSession(c, s.Logout(transport.Context(c), transport.Principal(c))) })
	g.POST("/auth/password", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Current string `json:"current_password"`
			Next    string `json:"new_password"`
		}](c, false)
		if ok {
			finishSession(c, s.ChangePassword(transport.Context(c), transport.Principal(c), in.Current, in.Next))
		}
	})
	g.POST("/users/:id/username-review", transport.ParameterIDs("id"), middleware.Permission("user:manage"), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			RequestID shared.ID `json:"request_id,string"`
			Decision  string    `json:"decision"`
		}](c, false)
		if ok {
			transport.Done(c, s.ReviewUsername(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.RequestID, in.Decision))
		}
	})
	g.GET("/users", middleware.Permission("user:manage"), func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.AdminUsers(transport.Context(c), c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	for _, action := range []string{"disable", "restore", "revoke-sessions", "complete-deletion"} {
		g.POST("/users/:id/"+action, transport.ParameterIDs("id"), middleware.Permission("user:manage"), func(c *gin.Context) {
			in, ok := transport.Body[transport.ReasonInput](c, action != "disable")
			if ok {
				transport.Done(c, s.AccountAction(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), action, in.Reason))
			}
		})
	}
	r := g.Group("/admins", middleware.Permission("rbac:manage"))
	r.POST("", func(c *gin.Context) {
		in, ok := transport.Body[transport.PasswordInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.Admin, error) {
				return s.CreateAdmin(transport.Context(c), transport.Actor(c), in.Username, in.Password)
			})
		}
	})
	r.GET("", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.AdminAccounts(transport.Context(c), l, o)
		transport.Reply(c, 200, v, err)
	})
	r.GET("/:id/roles", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.AdminRoles(transport.Context(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	r.PUT("/:id/roles/:role", transport.ParameterIDs("id"), func(c *gin.Context) {
		transport.Done(c, s.SetAdminRole(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), c.Param("role"), true))
	})
	r.DELETE("/:id/roles/:role", transport.ParameterIDs("id"), func(c *gin.Context) {
		transport.Done(c, s.SetAdminRole(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), c.Param("role"), false))
	})
	r.PATCH("/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Enabled *bool `json:"enabled"`
		}](c, false)
		if !ok {
			return
		}
		if in.Enabled == nil {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		transport.Done(c, s.SetAdminStatus(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), *in.Enabled))
	})
}

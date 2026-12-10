package http

import (
	app "csu-teamup/internal/modules/account/application"
	"csu-teamup/internal/modules/account/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"

	"github.com/gin-gonic/gin"
)

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	r.POST("/auth/sms-challenges", middleware.Rate("sms", 60), func(c *gin.Context) {
		in, ok := transport.Body[app.SMSInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (app.Challenge, error) { return s.SendSMS(transport.Context(c), transport.Actor(c), in) })
		}
	})
	r.POST("/auth/sms-login", middleware.Rate("sms_login", 90), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			domain.Proof
			Agreement string `json:"agreement_version"`
			ReturnTo  string `json:"return_to"`
		}](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.Tokens, error) {
				return s.SMSLogin(transport.Context(c), in.Proof, in.Agreement, in.ReturnTo)
			})
		}
	})
	r.POST("/auth/email-challenges", middleware.Rate("email", 60), func(c *gin.Context) {
		in, ok := transport.Body[app.EmailInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (app.Challenge, error) { return s.SendEmail(transport.Context(c), transport.Actor(c), in) })
		}
	})
	r.POST("/auth/email-login", middleware.Rate("email_login", 90), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			domain.EmailProof
			Agreement string `json:"agreement_version"`
			ReturnTo  string `json:"return_to"`
		}](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.Tokens, error) {
				return s.EmailLogin(transport.Context(c), in.EmailProof, in.Agreement, in.ReturnTo)
			})
		}
	})
	r.POST("/auth/refresh", func(c *gin.Context) {
		in, ok := transport.Body[transport.RefreshInput](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.Tokens, error) { return s.Refresh(transport.Context(c), in.Refresh, "student") })
		}
	})
	r.POST("/auth/logout", transport.RequireUser, func(c *gin.Context) { transport.Done(c, s.Logout(transport.Context(c), transport.Principal(c))) })
	u.GET("/me", func(c *gin.Context) {
		v, err := s.MyAccount(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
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
	u.POST("/me/phone-bind", func(c *gin.Context) {
		in, ok := transport.Body[domain.Proof](c, false)
		if ok {
			transport.Done(c, s.BindPhone(transport.Context(c), transport.Principal(c), in))
		}
	})
	u.POST("/me/phone-change", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Old domain.Proof `json:"old"`
			New domain.Proof `json:"new"`
		}](c, false)
		if ok {
			transport.Done(c, s.ChangePhone(transport.Context(c), transport.Principal(c), in.Old, in.New))
		}
	})
	u.POST("/me/email-change", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Old domain.EmailProof `json:"old"`
			New domain.EmailProof `json:"new"`
		}](c, false)
		if ok {
			transport.Done(c, s.ChangeEmail(transport.Context(c), transport.Principal(c), in.Old, in.New))
		}
	})
	u.POST("/me/deletion-request", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			domain.DeletionProof
			Confirmed bool `json:"confirmed"`
		}](c, false)
		if ok {
			transport.Done(c, s.RequestDeletion(transport.Context(c), transport.Principal(c), in.DeletionProof, in.Confirmed))
		}
	})
}

func RegisterAdminAuth(r *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	r.POST("/auth/login", middleware.Rate("admin_login", 10), func(c *gin.Context) {
		in, ok := transport.Body[transport.PasswordInput](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.Tokens, error) { return s.AdminLogin(transport.Context(c), in.Username, in.Password) })
		}
	})
	r.POST("/auth/email-challenges", middleware.Rate("email", 60), func(c *gin.Context) {
		in, ok := transport.Body[app.EmailInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (app.Challenge, error) { return s.SendEmail(transport.Context(c), transport.Actor(c), in) })
		}
	})
	r.POST("/auth/email-login", middleware.Rate("email_login", 90), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			domain.EmailProof
			Agreement string `json:"agreement_version"`
			ReturnTo  string `json:"return_to"`
		}](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.Tokens, error) {
				return s.EmailLogin(transport.Context(c), in.EmailProof, in.Agreement, in.ReturnTo)
			})
		}
	})
	r.POST("/auth/refresh", func(c *gin.Context) {
		in, ok := transport.Body[transport.RefreshInput](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.Tokens, error) { return s.Refresh(transport.Context(c), in.Refresh, "admin") })
		}
	})
}

func RegisterAdmin(g *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	g.POST("/auth/logout", func(c *gin.Context) { transport.Done(c, s.Logout(transport.Context(c), transport.Principal(c))) })
	g.POST("/auth/password", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Current string `json:"current_password"`
			Next    string `json:"new_password"`
		}](c, false)
		if ok {
			transport.Done(c, s.ChangePassword(transport.Context(c), transport.Principal(c), in.Current, in.Next))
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

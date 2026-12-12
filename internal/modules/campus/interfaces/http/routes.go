package http

import (
	app "csu-teamup/internal/modules/campus/application"
	"csu-teamup/internal/modules/campus/domain"
	transport "csu-teamup/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service) {
	r.GET("/cities", func(c *gin.Context) {
		l, o := transport.Page(c)
		rows, err := s.Cities(transport.Context(c), false, l, o)
		transport.Reply(c, 200, rows, err)
	})
	r.GET("/schools", func(c *gin.Context) {
		l, o := transport.Page(c)
		items, err := s.Schools(transport.Context(c), false, c.Query("q"), l, o)
		transport.Reply(c, 200, items, err)
	})
	r.GET("/schools/:id/campuses", transport.ParameterIDs("id"), func(c *gin.Context) {
		items, err := s.Campuses(transport.Context(c), transport.IDParam(c, "id"), false)
		transport.Reply(c, 200, items, err)
	})
	r.GET("/categories", func(c *gin.Context) {
		items, err := s.Categories(transport.Context(c), false)
		transport.Reply(c, 200, items, err)
	})
	u.GET("/school-suggestions/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.MySuggestion(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.POST("/school-suggestions", func(c *gin.Context) {
		in, ok := transport.Body[app.SuggestionInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.SchoolSuggestion, error) {
				return s.SuggestSchool(transport.Context(c), transport.Actor(c), in)
			})
		}
	})
	u.GET("/me/verification", func(c *gin.Context) {
		v, err := s.MyVerification(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.POST("/verification-requests", func(c *gin.Context) {
		in, ok := transport.Body[app.VerificationInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.Verification, error) {
				return s.VerifySubmit(transport.Context(c), transport.Actor(c), in)
			})
		}
	})
	u.GET("/verification-requests/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.VerificationDetail(transport.Context(c), 0, transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.POST("/verification-requests/:id/withdraw", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[app.Decision](c, false)
		if ok {
			transport.Done(c, s.DecideVerification(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), "WITHDRAWN", in))
		}
	})
}

func RegisterAdmin(g *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	g.GET("/verification-requests", middleware.Permission("verification:read"), func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.VerificationQueue(transport.Context(c), c.DefaultQuery("status", "PENDING"), l, o)
		transport.Reply(c, 200, v, err)
	})
	g.GET("/verification-requests/:id", transport.ParameterIDs("id"), middleware.Permission("verification:material"), func(c *gin.Context) {
		v, err := s.VerificationDetail(transport.Context(c), transport.Actor(c), 0, transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	for path, decision := range map[string]string{"approve": "APPROVED", "reject": "REJECTED"} {
		g.POST("/verification-requests/:id/"+path, transport.ParameterIDs("id"), middleware.Permission("verification:decide"), func(c *gin.Context) {
			in, ok := transport.Body[app.Decision](c, false)
			if ok {
				transport.Done(c, s.DecideVerification(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), decision, in))
			}
		})
	}
	g.POST("/users/:id/revoke-verification", transport.ParameterIDs("id"), middleware.Permission("verification:revoke"), func(c *gin.Context) {
		in, ok := transport.Body[transport.ReasonInput](c, false)
		if ok {
			transport.Done(c, s.RevokeIdentity(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.Reason))
		}
	})
	d := g.Group("", middleware.Permission("dictionary:manage"))
	d.GET("/cities", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Cities(transport.Context(c), true, l, o)
		transport.Reply(c, 200, v, err)
	})
	d.GET("/schools", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Schools(transport.Context(c), true, c.Query("q"), l, o)
		transport.Reply(c, 200, v, err)
	})
	d.GET("/schools/:id/campuses", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Campuses(transport.Context(c), transport.IDParam(c, "id"), true)
		transport.Reply(c, 200, v, err)
	})
	d.GET("/campuses/:id/impact", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.CampusImpact(transport.Context(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	d.GET("/categories", func(c *gin.Context) {
		v, err := s.Categories(transport.Context(c), true)
		transport.Reply(c, 200, v, err)
	})
	for _, key := range []string{"schools", "cities", "campuses"} {
		d.POST("/"+key, func(c *gin.Context) {
			in, ok := transport.Body[app.DictionaryInput](c, false)
			if ok {
				transport.Respond(c, 201, func() (any, error) {
					return s.WriteDictionary(transport.Context(c), transport.Actor(c), 0, key, "", in)
				})
			}
		})
		d.PATCH("/"+key+"/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
			in, ok := transport.Body[app.DictionaryInput](c, false)
			if ok {
				transport.Respond(c, 200, func() (any, error) {
					return s.WriteDictionary(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), key, "", in)
				})
			}
		})
	}
	d.PATCH("/categories/:code", func(c *gin.Context) {
		in, ok := transport.Body[app.DictionaryInput](c, false)
		if ok {
			transport.Respond(c, 200, func() (any, error) {
				return s.WriteDictionary(transport.Context(c), transport.Actor(c), 0, "categories", c.Param("code"), in)
			})
		}
	})
	d.GET("/school-suggestions", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Suggestions(transport.Context(c), c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	d.POST("/school-suggestions/:id/resolve", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[app.SuggestionDecision](c, false)
		if ok {
			transport.Done(c, s.ResolveSuggestion(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in))
		}
	})
}

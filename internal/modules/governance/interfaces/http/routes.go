package http

import (
	accountdomain "csu-teamup/internal/modules/account/domain"
	app "csu-teamup/internal/modules/governance/application"
	"csu-teamup/internal/modules/governance/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	r.POST("/auth/account-appeals", middleware.Rate("appeal", 30), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			accountdomain.EmailProof
			Message string `json:"message"`
		}](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.Appeal, error) {
				return s.AccountAppeal(transport.Context(c), in.EmailProof, in.Message)
			})
		}
	})
	r.POST("/auth/account-appeals/:id/status", middleware.Rate("appeal", 30), transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[accountdomain.EmailProof](c, false)
		if ok {
			transport.Respond(c, 200, func() (domain.Appeal, error) {
				return s.AccountAppealStatus(transport.Context(c), in, transport.IDParam(c, "id"))
			})
		}
	})
	r.GET("/help", func(c *gin.Context) {
		p, err := s.GetPolicy(transport.Context(c))
		transport.Reply(c, 200, gin.H{"review_hours": p.ReviewHours, "appeal_help": p.AppealHelp}, err)
	})
	u.POST("/feedback", func(c *gin.Context) {
		in, ok := transport.Body[app.FeedbackInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.Feedback, error) {
				return s.SubmitFeedback(transport.Context(c), transport.Actor(c), in)
			})
		}
	})
	u.GET("/me/feedback", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.FeedbackList(transport.Context(c), transport.Actor(c), c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	u.GET("/me/feedback/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.FeedbackDetail(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.POST("/appeals", func(c *gin.Context) {
		in, ok := transport.Body[app.AppealInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.Appeal, error) { return s.Appeal(transport.Context(c), transport.Actor(c), in) })
		}
	})
	u.GET("/me/appeals", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Appeals(transport.Context(c), transport.Actor(c), c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	u.POST("/reports", func(c *gin.Context) {
		in, ok := transport.Body[app.ReportInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (domain.Report, error) { return s.Report(transport.Context(c), transport.Actor(c), in) })
		}
	})
	u.GET("/me/reports", func(c *gin.Context) {
		l, o := transport.Page(c)
		rows, err := s.Reports(transport.Context(c), transport.Actor(c), c.Query("status"), l, o)
		transport.Reply(c, 200, rows, err)
	})
	u.GET("/me/reports/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		rows, err := s.MyReport(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, rows, err)
	})
	r.POST("/events/batch", func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Events []app.EventInput `json:"events"`
		}](c, false)
		if ok {
			transport.Done(c, s.Events(transport.Context(c), transport.Actor(c), in.Events))
		}
	})
}

func RegisterAdmin(g *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	g.GET("/overview", middleware.Permission("overview:read"), func(c *gin.Context) {
		v, err := s.Overview(transport.Context(c))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/stats", middleware.Permission("overview:read"), func(c *gin.Context) {
		v, err := s.Stats(transport.Context(c))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/stats/users", middleware.Permission("overview:read"), func(c *gin.Context) {
		v, err := s.UserStats(transport.Context(c))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/stats/weekly", middleware.Permission("overview:read"), func(c *gin.Context) {
		v, err := s.Weekly(transport.Context(c), c.Query("date"))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/audit", middleware.Permission("audit:read"), func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.AuditLog(transport.Context(c), transport.IDQuery(c, "actor_id"), transport.IDQuery(c, "object_id"), c.Query("action"), l, o)
		transport.Reply(c, 200, v, err)
	})
	g.GET("/audit/mine", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.AuditLog(transport.Context(c), transport.Actor(c), transport.IDQuery(c, "object_id"), c.Query("action"), l, o)
		transport.Reply(c, 200, v, err)
	})
	g.GET("/policy/verification-mail", middleware.Permission("rbac:manage"), func(c *gin.Context) {
		v, err := s.ReviewMail(transport.Context(c))
		transport.Reply(c, 200, v, err)
	})
	g.POST("/policy/verification-qq/bind", middleware.Permission("rbac:manage"), middleware.Rate("review_qq_bind", 3), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Version int `json:"version"`
		}](c, false)
		if !ok {
			return
		}
		if in.Version < 1 {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		v, err := s.BindReviewQQ(transport.Context(c), transport.Actor(c), in.Version)
		transport.Reply(c, 202, v, err)
	})
	g.POST("/policy/verification-qq/activate", middleware.Permission("rbac:manage"), middleware.Rate("review_qq_activate", 6), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Version int    `json:"version"`
			Code    string `json:"code"`
		}](c, false)
		if !ok {
			return
		}
		if in.Version < 1 || len(in.Code) != 6 {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		v, err := s.ActivateReviewQQ(transport.Context(c), transport.Actor(c), in.Version, in.Code)
		transport.Reply(c, 200, v, err)
	})
	g.PUT("/policy/verification-mail", middleware.Permission("rbac:manage"), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Enabled *bool `json:"enabled"`
			Version int   `json:"version"`
		}](c, false)
		if !ok {
			return
		}
		if in.Enabled == nil || in.Version < 1 {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		v, err := s.SetReviewMail(transport.Context(c), transport.Actor(c), *in.Enabled, in.Version)
		transport.Reply(c, 200, v, err)
	})
	g.GET("/policy", middleware.Permission("rbac:manage"), func(c *gin.Context) {
		v, err := s.GetPolicy(transport.Context(c))
		transport.Reply(c, 200, v, err)
	})
	g.PUT("/policy", middleware.Permission("rbac:manage"), func(c *gin.Context) {
		in, ok := transport.Body[domain.Policy](c, false)
		if ok {
			transport.Respond(c, 200, func() (domain.Policy, error) { return s.UpdatePolicy(transport.Context(c), transport.Actor(c), in) })
		}
	})
	feedback := g.Group("/feedback", middleware.Permission("feedback:manage"))
	feedback.GET("", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.FeedbackList(transport.Context(c), 0, c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	feedback.GET("/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.FeedbackDetail(transport.Context(c), 0, transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	feedback.POST("/:id/resolve", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Resolution string `json:"resolution"`
		}](c, false)
		if ok {
			transport.Done(c, s.ResolveFeedback(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.Resolution))
		}
	})
	g.GET("/appeals", middleware.Permission("appeal:manage"), func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Appeals(transport.Context(c), 0, c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	g.POST("/appeals/:id/resolve", transport.ParameterIDs("id"), middleware.Permission("appeal:manage"), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Resolution string `json:"resolution"`
		}](c, false)
		if ok {
			transport.Done(c, s.ResolveAppeal(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.Resolution))
		}
	})
	g.GET("/reports", middleware.Permission("report:manage"), func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Reports(transport.Context(c), 0, c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	g.GET("/reports/:id", transport.ParameterIDs("id"), middleware.Permission("report:manage"), func(c *gin.Context) {
		v, err := s.ReportDetail(transport.Context(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/reports/:id/evidence", transport.ParameterIDs("id"), middleware.Permission("report:manage"), func(c *gin.Context) {
		v, err := s.Evidence(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		c.Header("Cache-Control", "no-store")
		transport.Reply(c, 200, v, err)
	})
	g.POST("/reports/:id/decision", transport.ParameterIDs("id"), middleware.Permission("report:manage"), func(c *gin.Context) {
		in, ok := transport.Body[struct {
			Status     string `json:"status"`
			Resolution string `json:"resolution"`
		}](c, false)
		if ok {
			transport.Done(c, s.ResolveReport(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.Status, in.Resolution))
		}
	})
	g.GET("/reports/:id/contact", transport.ParameterIDs("id"), middleware.Permission("contact:review"), func(c *gin.Context) {
		v, err := s.ReviewContacts(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/reports/:id/contact/assets/:asset_id", transport.ParameterIDs("id", "asset_id"), middleware.Permission("contact:review"), func(c *gin.Context) {
		f, err := s.ReviewContactAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), transport.IDParam(c, "asset_id"))
		transport.SendFile(c, f, err)
	})
}

package http

import (
	"path"
	"strconv"

	app "csu-teamup/internal/modules/recruitment/application"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service) {
	registerTemplates(u, s)
	registerInvitations(u, s)
	registerWaitlist(u, s)
	registerRoles(u, s)
	registerFollowing(u, s)
	registerCalendar(u, s)
	r.GET("/recruitments", func(c *gin.Context) {
		p, ok := browse(c)
		if ok {
			transport.Respond(c, 200, func() (app.Feed, error) { return s.Discover(transport.Context(c), p) })
		}
	})
	r.GET("/recruitments/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Recruitment(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	r.GET("/recruitments/:id/share", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Share(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		c.Header("Cache-Control", "private, no-store")
		transport.Reply(c, 200, v, err)
	})
	r.GET("/users/:id/profile", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.PublicProfile(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), transport.IDQuery(c, "context"))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/me/resumes", func(c *gin.Context) {
		v, err := s.Resumes(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	for _, method := range []string{"PUT", "DELETE"} {
		u.Handle(method, "/me/resumes/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
			transport.Done(c, s.SetResume(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), c.Request.Method == "PUT"))
		})
	}
	u.GET("/me/drafts", func(c *gin.Context) {
		v, err := s.Drafts(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	type draftInput struct {
		Version int              `json:"version"`
		Payload app.RecruitInput `json:"payload"`
	}
	u.POST("/me/drafts", func(c *gin.Context) {
		in, ok := transport.Body[draftInput](c, false)
		if ok {
			transport.Respond(c, 201, func() (app.DraftView, error) {
				return s.WriteDraft(transport.Context(c), transport.Actor(c), 0, 0, &in.Payload)
			})
		}
	})
	u.PATCH("/me/drafts/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[draftInput](c, false)
		if ok {
			transport.Respond(c, 200, func() (app.DraftView, error) {
				return s.WriteDraft(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.Version, &in.Payload)
			})
		}
	})
	u.DELETE("/me/drafts/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[draftInput](c, false)
		if ok {
			_, err := s.WriteDraft(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.Version, nil)
			transport.Done(c, err)
		}
	})
	u.GET("/me/recruitments", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.MyRecruitments(transport.Context(c), transport.Actor(c), c.DefaultQuery("relation", "owned"), c.Query("status"), l, o)
		transport.Reply(c, 200, v, err)
	})
	u.GET("/me/applications", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Applications(transport.Context(c), transport.Actor(c), 0, app.ApplicationFilter{Status: c.Query("status"), Focus: transport.IDQuery(c, "focus")}, l, o)
		transport.Reply(c, 200, v, err)
	})
	registerCommands(u, s)
}

func registerCommands(r *gin.RouterGroup, s *app.Service) {
	r.POST("/recruitments", func(c *gin.Context) {
		if c.GetHeader("Idempotency-Key") == "" {
			transport.Fail(c, &shared.Error{Status: 422, Code: "idempotency_key_required"})
			return
		}
		in, ok := transport.Body[app.RecruitInput](c, false)
		if ok {
			command(s, c, 201, 0, in, func(team app.Commands) (any, error) { return team.Publish(transport.Actor(c), in) })
		}
	})
	g := r.Group("/recruitments/:id", transport.ParameterIDs("id"))
	g.POST("/preview-edit", func(c *gin.Context) {
		if in, ok := transport.Body[app.RecruitInput](c, false); ok {
			id := transport.IDParam(c, "id")
			// A preview has no persistent side effects or replay cache.
			result, err := s.Command(transport.Context(c), transport.Principal(c), "preview-edit", "", in, func(team app.Commands) (any, error) { return team.PreviewEdit(transport.Actor(c), id, in) })
			transport.Reply(c, 200, result, err)
		}
	})
	g.PATCH("", func(c *gin.Context) {
		in, ok := transport.Body[app.RecruitInput](c, false)
		id := transport.IDParam(c, "id")
		if ok {
			command(s, c, 200, id, in, func(team app.Commands) (any, error) { return team.EditRecruitment(transport.Actor(c), id, in) })
		}
	})
	for _, action := range []string{"pause", "resume", "close", "end", "cancel"} {
		g.POST("/"+action, func(c *gin.Context) {
			in, ok := transport.Body[transport.ReasonInput](c, true)
			id := transport.IDParam(c, "id")
			if ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) {
					return team.StateRecruitment(transport.Actor(c), id, action, in.Version, in.Reason)
				})
			}
		})
	}
	for _, route := range []string{"applications", "join"} {
		g.POST("/"+route, func(c *gin.Context) {
			in, ok := transport.Body[app.JoinInput](c, false)
			id := transport.IDParam(c, "id")
			if ok {
				command(s, c, 201, id, in, func(team app.Commands) (any, error) { return team.Join(transport.Actor(c), id, in, route == "join") })
			}
		})
	}
	g.GET("/applications", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Applications(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), app.ApplicationFilter{
			Flexible: c.Query("flexible") == "1", RoleID: c.Query("role_id"),
			Status: c.Query("status"), Focus: transport.IDQuery(c, "focus"), Role: c.Query("role"), Sort: c.Query("sort"), Held: c.Query("held") == "1",
		}, l, o)
		transport.Reply(c, 200, v, err)
	})
	g.GET("/members", func(c *gin.Context) {
		v, err := s.Members(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	g.POST("/leave", func(c *gin.Context) {
		in, ok := transport.Body[transport.ReasonInput](c, true)
		id := transport.IDParam(c, "id")
		if ok {
			command(s, c, 204, id, in, func(team app.Commands) (any, error) {
				return nil, team.Leave(transport.Actor(c), id, transport.Actor(c), in.Reason, false)
			})
		}
	})
	g.POST("/members/:user_id/remove", transport.ParameterIDs("user_id"), func(c *gin.Context) {
		in, ok := transport.Body[transport.ReasonInput](c, false)
		id := transport.IDParam(c, "id")
		target := transport.IDParam(c, "user_id")
		if ok {
			input := struct {
				Reason transport.ReasonInput
				Target shared.ID
			}{in, target}
			command(s, c, 204, id, input, func(team app.Commands) (any, error) {
				return nil, team.Leave(transport.Actor(c), id, target, in.Reason, true)
			})
		}
	})
	g.POST("/transfers", func(c *gin.Context) {
		in, ok := transport.Body[app.TransferInput](c, false)
		id := transport.IDParam(c, "id")
		if ok {
			command(s, c, 201, id, in, func(team app.Commands) (any, error) { return team.StartTransfer(transport.Actor(c), id, in) })
		}
	})
	g.GET("/contacts", func(c *gin.Context) {
		v, err := s.Contacts(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	g.PUT("/contacts", func(c *gin.Context) {
		in, ok := transport.Body[app.TransferInput](c, false)
		id := transport.IDParam(c, "id")
		if ok {
			command(s, c, 204, id, in, func(team app.Commands) (any, error) {
				return nil, team.UpdateContacts(transport.Actor(c), id, in.Version, in.ContactMode, in.Contacts)
			})
		}
	})
	r.POST("/applications/:id/reconfirm", transport.ParameterIDs("id"), func(c *gin.Context) {
		if in, ok := transport.Body[app.AdmissionConsent](c, false); ok {
			id := transport.IDParam(c, "id")
			command(s, c, 200, id, in, func(team app.Commands) (any, error) { return team.ReconfirmApplication(transport.Actor(c), id, in) })
		}
	})
	for _, action := range []string{"hold", "release", "nudge"} {
		r.POST("/applications/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			command(s, c, 204, id, action, func(team app.Commands) (any, error) { return nil, team.MarkApplication(transport.Actor(c), id, action) })
		})
	}
	for _, action := range []string{"withdraw", "accept", "reject"} {
		r.POST("/applications/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			in, ok := transport.Body[transport.ReasonInput](c, true)
			id := transport.IDParam(c, "id")
			if ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) {
					return team.DecideApplication(transport.Actor(c), id, action, in.Reason, in.Version)
				})
			}
		})
		r.POST("/transfers/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			in, ok := transport.Body[app.TransferInput](c, false)
			id := transport.IDParam(c, "id")
			if ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) { return team.DecideTransfer(transport.Actor(c), id, action, in) })
			}
		})
	}
	r.GET("/transfers/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Transfer(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
}

func browse(c *gin.Context) (app.Browse, bool) {
	var token string
	if cursor := c.Query("cursor"); len(cursor) > 3 && cursor[:3] == "s2." {
		token = cursor[3:]
	}
	for _, field := range []string{"school_id", "city_id", "preferred_city_id", "campus_id", "cursor"} {
		if field == "cursor" && token != "" {
			continue
		}
		if c.Query(field) != "" && transport.IDQuery(c, field) == 0 {
			transport.Fail(c, shared.ErrInvalid)
			return app.Browse{}, false
		}
	}
	limit, _ := transport.Page(c)
	return app.Browse{User: transport.Actor(c), School: transport.IDQuery(c, "school_id"), City: transport.IDQuery(c, "city_id"), Campus: transport.IDQuery(c, "campus_id"), Cursor: transport.IDQuery(c, "cursor"),
		Seeking: c.Query("seeking") == "true", Scope: c.Query("scope"), Category: c.Query("category"), Keyword: c.Query("q"), Location: c.Query("location_type"), Mode: c.Query("join_mode"),
		Fee: c.Query("fee_type"), Sort: c.Query("sort"), StartAfter: c.Query("start_after"), Evening: c.Query("evening") == "true", HideConflicts: c.Query("hide_conflicts") == "true", PageToken: token,
		PreferredCity: transport.IDQuery(c, "preferred_city_id"), Time: c.Query("time"), IncludeFull: c.Query("include_full") == "true", Limit: limit}, true
}

func RegisterAdmin(g *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	g.GET("/recruitments", middleware.Permission("recruitment:moderate"), func(c *gin.Context) {
		l, o := transport.Page(c)
		p, ok := browse(c)
		if ok {
			transport.Respond(c, 200, func() ([]map[string]any, error) {
				return s.AdminRecruitments(transport.Context(c), p, c.Query("status"), l, o)
			})
		}
	})
	g.GET("/recruitments/:id", transport.ParameterIDs("id"), middleware.Permission("recruitment:moderate"), func(c *gin.Context) {
		v, err := s.AdminRecruitment(transport.Context(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	for _, action := range []string{"hide", "restore"} {
		g.POST("/recruitments/:id/"+action, transport.ParameterIDs("id"), middleware.Permission("recruitment:moderate"), func(c *gin.Context) {
			in, ok := transport.Body[transport.ReasonInput](c, action == "restore")
			if ok {
				transport.Done(c, s.Moderation(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), action == "hide", in.Reason))
			}
		})
	}
}

func command(s *app.Service, c *gin.Context, status int, subject shared.ID, input any, run func(app.Commands) (any, error)) {
	p := transport.Principal(c)
	action := path.Join(c.FullPath(), strconv.FormatInt(int64(subject), 10))
	result, err := s.Command(transport.Context(c), p, action, c.GetHeader("Idempotency-Key"), input, run)
	if conflict, ok := err.(*app.EditConflict); ok {
		c.Set("error_code", conflict.Code)
		c.AbortWithStatusJSON(409, conflict)
		return
	}
	if err != nil {
		transport.Fail(c, err)
		return
	}
	if status == 204 {
		c.Status(status)
		return
	}
	c.Data(status, "application/json; charset=utf-8", result)
}

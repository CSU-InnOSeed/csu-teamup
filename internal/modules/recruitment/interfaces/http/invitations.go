package http

import (
	app "csu-teamup/internal/modules/recruitment/application"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
	"strconv"
)

func registerInvitations(u *gin.RouterGroup, s *app.Service) {
	u.GET("/me/card", func(c *gin.Context) {
		v, err := s.MyCard(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.PUT("/me/card", func(c *gin.Context) {
		if in, ok := transport.Body[app.CardInput](c, false); ok {
			v, err := s.SaveCard(transport.Context(c), transport.Principal(c), in)
			transport.Reply(c, 200, v, err)
		}
	})
	g := u.Group("/team-cards", func(c *gin.Context) { c.Header("Cache-Control", "private, no-store") })
	g.GET("", func(c *gin.Context) {
		limit, offset := transport.Page(c)
		hours, err := strconv.Atoi(c.DefaultQuery("hours", "0"))
		if err != nil {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		v, err := s.Cards(transport.Context(c), transport.Actor(c), 0, app.CardSearch{
			Category: c.Query("category"), Role: c.Query("role"), Keyword: c.Query("q"), Skill: c.Query("skill"), College: c.Query("college"), Grade: c.Query("grade"), Hours: hours, Limit: limit, Offset: offset,
		})
		transport.Reply(c, 200, v, err)
	})
	g.GET("/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Card(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	g.GET("/:id/avatar", transport.ParameterIDs("id"), func(c *gin.Context) {
		f, err := s.CardAvatar(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.SendFile(c, f, err)
	})
	g.GET("/:id/options", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.InviteOptions(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/me/invitations", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Invitations(transport.Context(c), transport.Actor(c), c.Query("sent") == "1", transport.IDQuery(c, "focus"), l, o)
		c.Header("Cache-Control", "private, no-store")
		transport.Reply(c, 200, v, err)
	})
	u.POST("/recruitments/:id/invitations", transport.ParameterIDs("id"), func(c *gin.Context) {
		id := transport.IDParam(c, "id")
		if in, ok := transport.Body[app.InviteInput](c, false); ok {
			command(s, c, 201, id, in, func(team app.Commands) (any, error) { return team.Invite(transport.Actor(c), id, in) })
		}
	})
	for _, action := range []string{"accept", "decline", "withdraw"} {
		u.POST("/invitations/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			if in, ok := transport.Body[struct {
				ConfirmConflict bool `json:"confirm_conflict"`
			}](c, true); ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) {
					return team.DecideInvitation(transport.Actor(c), id, action, in.ConfirmConflict)
				})
			}
		})
	}
}

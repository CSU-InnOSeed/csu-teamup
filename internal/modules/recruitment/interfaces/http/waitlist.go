package http

import (
	app "csu-teamup/internal/modules/recruitment/application"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func registerWaitlist(u *gin.RouterGroup, s *app.Service) {
	list := func(c *gin.Context) {
		l, o := transport.Page(c)
		var id shared.ID
		if c.Param("id") != "" {
			id = transport.IDParam(c, "id")
		}
		rows, err := s.Waitlist(transport.Context(c), transport.Actor(c), id, transport.IDQuery(c, "focus"), transport.IDQuery(c, "action"), l, o)
		c.Header("Cache-Control", "private, no-store")
		transport.Reply(c, 200, rows, err)
	}
	u.GET("/me/waitlist", list)
	u.GET("/recruitments/:id/waitlist", transport.ParameterIDs("id"), list)
	u.POST("/recruitments/:id/waitlist", transport.ParameterIDs("id"), func(c *gin.Context) {
		id := transport.IDParam(c, "id")
		if in, ok := transport.Body[app.WaitInput](c, false); ok {
			command(s, c, 201, id, in, func(team app.Commands) (any, error) { return team.RegisterWait(transport.Actor(c), id, in) })
		}
	})
	for _, action := range []string{"ask-waitlist", "decline-waitlist"} {
		u.POST("/applications/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			command(s, c, 204, id, nil, func(team app.Commands) (any, error) {
				return nil, team.WaitQuestion(transport.Actor(c), id, action == "ask-waitlist")
			})
		})
	}
	for _, action := range []string{"offer", "accept", "reconfirm", "withdraw"} {
		u.POST("/waitlist/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			if in, ok := transport.Body[app.WaitDecision](c, false); ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) { return team.DecideWait(transport.Actor(c), id, action, in) })
			}
		})
	}
}

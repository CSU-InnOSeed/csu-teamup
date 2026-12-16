package http

import (
	app "csu-teamup/internal/modules/recruitment/application"
	transport "csu-teamup/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func registerFollowing(u *gin.RouterGroup, s *app.Service) {
	u.GET("/me/discovery-resume", func(c *gin.Context) {
		v, err := s.DiscoveryResume(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.PUT("/me/discovery-resume", func(c *gin.Context) {
		if in, ok := transport.Body[app.SearchInput](c, false); ok {
			command(s, c, 204, 0, in, func(team app.Commands) (any, error) { return nil, team.SaveSearch(transport.Actor(c), &in) })
		}
	})
	u.DELETE("/me/discovery-resume", func(c *gin.Context) {
		command(s, c, 204, 0, nil, func(team app.Commands) (any, error) { return nil, team.SaveSearch(transport.Actor(c), nil) })
	})
	u.GET("/me/favorites", func(c *gin.Context) {
		l, o := transport.Page(c)
		rows, err := s.Favorites(transport.Context(c), transport.Actor(c), c.Query("open") == "1", l, o)
		transport.Reply(c, 200, rows, err)
	})
	for _, method := range []string{"PUT", "PATCH", "DELETE"} {
		u.Handle(method, "/me/favorites/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			var in app.FavoriteInput
			if method == "PATCH" {
				var ok bool
				in, ok = transport.Body[app.FavoriteInput](c, false)
				if !ok {
					return
				}
			}
			status := 200
			if method == "DELETE" {
				status = 204
			}
			command(s, c, status, id, in, func(team app.Commands) (any, error) { return team.SaveFavorite(transport.Actor(c), id, method, in) })
		})
	}
	u.GET("/me/subscriptions", func(c *gin.Context) {
		l, o := transport.Page(c)
		rows, err := s.Subscriptions(transport.Context(c), transport.Actor(c), transport.IDQuery(c, "focus"), l, o)
		transport.Reply(c, 200, rows, err)
	})
	u.POST("/me/subscriptions", func(c *gin.Context) {
		if in, ok := transport.Body[app.SubscriptionInput](c, false); ok {
			command(s, c, 200, 0, in, func(team app.Commands) (any, error) { return team.WriteSubscription(transport.Actor(c), 0, in, false) })
		}
	})
	for _, method := range []string{"PATCH", "DELETE"} {
		u.Handle(method, "/me/subscriptions/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			status := 200
			if method == "DELETE" {
				status = 204
			}
			if in, ok := transport.Body[app.SubscriptionInput](c, false); ok {
				command(s, c, status, id, in, func(team app.Commands) (any, error) {
					return team.WriteSubscription(transport.Actor(c), id, in, method == "DELETE")
				})
			}
		})
	}
}

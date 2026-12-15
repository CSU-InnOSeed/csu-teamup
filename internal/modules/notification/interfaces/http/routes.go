package http

import (
	app "csu-teamup/internal/modules/notification/application"
	"csu-teamup/internal/modules/notification/domain"
	transport "csu-teamup/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(u *gin.RouterGroup, s *app.Service) {
	u.GET("/me/notification-preferences", func(c *gin.Context) {
		v, err := s.Preferences(s.DB.WithContext(transport.Context(c)), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.PUT("/me/notification-preferences", func(c *gin.Context) {
		v, ok := transport.Body[domain.Preferences](c, false)
		if ok {
			transport.Done(c, s.SetPreferences(transport.Context(c), transport.Actor(c), v))
		}
	})
	u.GET("/notifications", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Notifications(transport.Context(c), transport.Actor(c), c.Query("filter"), l, o)
		transport.Reply(c, 200, v, err)
	})
	u.GET("/notifications/unread-count", func(c *gin.Context) {
		v, err := s.Unread(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, gin.H{"count": v}, err)
	})
	u.POST("/notifications/:id/read", transport.ParameterIDs("id"), func(c *gin.Context) {
		transport.Done(c, s.ReadNotifications(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id")))
	})
	u.POST("/notifications/read-all", func(c *gin.Context) {
		transport.Done(c, s.ReadNotifications(transport.Context(c), transport.Actor(c), 0))
	})
}

package http

import (
	app "csu-teamup/internal/modules/chat/application"
	"csu-teamup/internal/modules/chat/realtime"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

// RegisterWebSocket mounts the ticket-authenticated push channel. It must be
// registered on a group that permits an empty Authorization header, because
// browsers cannot set custom headers on a WebSocket handshake.
func RegisterWebSocket(r *gin.RouterGroup, s *app.Service, hub *realtime.Hub, origins []string) {
	r.GET("/chat/ws", func(c *gin.Context) {
		if hub == nil {
			transport.Fail(c, shared.ErrUnavailable)
			return
		}
		user, err := s.ConsumeTicket(transport.Context(c), c.Query("ticket"))
		if err != nil {
			transport.Fail(c, err)
			return
		}
		hub.Serve(c.Writer, c.Request, user, origins)
	})
}

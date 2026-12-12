package http

import (
	"strconv"

	app "csu-teamup/internal/modules/chat/application"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(u *gin.RouterGroup, s *app.Service) {
	u.POST("/recruitments/:id/conversations", transport.ParameterIDs("id"), func(c *gin.Context) {
		view, created, err := s.Start(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		if err != nil {
			transport.Fail(c, err)
			return
		}
		status := 200
		if created {
			status = 201
		}
		c.JSON(status, view)
	})
	u.GET("/me/conversations", func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.Conversations(transport.Context(c), transport.Actor(c), l, o)
		transport.Reply(c, 200, v, err)
	})
	u.GET("/me/conversations/unread-count", func(c *gin.Context) {
		v, err := s.Unread(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/conversations/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Conversation(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/conversations/:id/messages", transport.ParameterIDs("id"), func(c *gin.Context) {
		before, ok := queryID(c, "before_id")
		if !ok {
			return
		}
		after, ok := queryID(c, "after_id")
		if !ok {
			return
		}
		limit, _ := strconv.Atoi(c.Query("limit"))
		v, err := s.Messages(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), before, after, limit)
		transport.Reply(c, 200, v, err)
	})
	u.POST("/conversations/:id/messages", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[app.SendInput](c, false)
		if !ok {
			return
		}
		v, err := s.Send(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in)
		transport.Reply(c, 201, v, err)
	})
	u.POST("/conversations/:id/read", transport.ParameterIDs("id"), func(c *gin.Context) {
		in, ok := transport.Body[app.ReadInput](c, true)
		if !ok {
			return
		}
		transport.Done(c, s.Read(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), in.MessageID))
	})
	u.POST("/chat/ws-ticket", func(c *gin.Context) {
		ticket, ttl, err := s.Ticket(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 201, gin.H{"ticket": ticket, "expires_in": ttl}, err)
	})
}

func queryID(c *gin.Context, key string) (shared.ID, bool) {
	raw := c.Query(key)
	if raw == "" {
		return 0, true
	}
	id, err := shared.ParseID(raw)
	if err != nil {
		transport.Fail(c, shared.ErrInvalid)
		return 0, false
	}
	return id, true
}

package http

import (
	app "csu-teamup/internal/modules/recruitment/application"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func registerTemplates(u *gin.RouterGroup, s *app.Service) {
	u.GET("/recruitments/:id/reuse", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Reuse(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.POST("/me/recruitment-preview", func(c *gin.Context) {
		in, ok := transport.Body[app.RecruitInput](c, false)
		if ok {
			v, err := s.Preview(transport.Context(c), transport.Actor(c), in)
			transport.Reply(c, 200, v, err)
		}
	})
	u.GET("/me/templates", func(c *gin.Context) {
		v, err := s.Templates(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	write := func(c *gin.Context) {
		in, ok := transport.Body[app.TemplateInput](c, false)
		if !ok {
			return
		}
		var id shared.ID
		status := 201
		if c.Request.Method != "POST" {
			id = transport.IDParam(c, "id")
			status = 200
		}
		remove := c.Request.Method == "DELETE"
		v, err := s.WriteTemplate(transport.Context(c), transport.Actor(c), id, in, remove)
		if remove {
			transport.Done(c, err)
			return
		}
		transport.Reply(c, status, v, err)
	}
	u.POST("/me/templates", write)
	u.PATCH("/me/templates/:id", transport.ParameterIDs("id"), write)
	u.DELETE("/me/templates/:id", transport.ParameterIDs("id"), write)
}

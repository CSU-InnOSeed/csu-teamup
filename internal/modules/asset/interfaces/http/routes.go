package http

import (
	"net/http"

	app "csu-teamup/internal/modules/asset/application"
	"csu-teamup/internal/modules/asset/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service) {
	r.GET("/assets/:id/content", transport.ParameterIDs("id"), func(c *gin.Context) {
		file, err := s.Asset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), transport.IDQuery(c, "context"))
		transport.SendFile(c, file, err)
	})
	u.POST("/assets", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 11<<20)
		reader, err := c.Request.MultipartReader()
		if err != nil {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		part, err := reader.NextPart()
		if err != nil || part.FormName() != "file" {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		defer part.Close()
		v, err := s.Upload(transport.Context(c), transport.Actor(c), c.Query("purpose"), part)
		transport.Reply(c, 201, v, err)
	})
}

func RegisterAdmin(g *gin.RouterGroup, s *app.Service, middleware transport.Middleware) {
	g.GET("/jobs/assets", middleware.Permission("jobs:manage"), func(c *gin.Context) {
		l, o := transport.Page(c)
		v, err := s.FailedAssets(transport.Context(c), l, o)
		transport.Reply(c, 200, v, err)
	})
	g.POST("/jobs/assets/:id/retry", transport.ParameterIDs("id"), middleware.Permission("jobs:manage"), func(c *gin.Context) {
		transport.Done(c, s.RetryAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id")))
	})
	g.GET("/verification-requests/:id/assets/:asset_id", transport.ParameterIDs("id", "asset_id"), middleware.Permission("verification:material"), func(c *gin.Context) {
		f, err := s.ReviewAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "asset_id"), transport.IDParam(c, "id"), domain.AssetVerification)
		transport.SendFile(c, f, err)
	})
	g.GET("/recruitments/:id/assets/:asset_id", transport.ParameterIDs("id", "asset_id"), middleware.Permission("recruitment:moderate"), func(c *gin.Context) {
		f, err := s.ReviewAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "asset_id"), transport.IDParam(c, "id"), domain.AssetRecruitment)
		transport.SendFile(c, f, err)
	})
	g.GET("/reports/:id/assets/:asset_id", transport.ParameterIDs("id", "asset_id"), middleware.Permission("report:manage"), func(c *gin.Context) {
		f, err := s.ReviewAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "asset_id"), transport.IDParam(c, "id"), domain.AssetReport)
		transport.SendFile(c, f, err)
	})
}

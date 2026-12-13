package http

import (
	"net/http"
	"strings"

	app "csu-teamup/internal/modules/asset/application"
	"csu-teamup/internal/modules/asset/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func RegisterStudent(r, u *gin.RouterGroup, s *app.Service) {
	r.GET("/assets/:id/content", transport.ParameterIDs("id"), func(c *gin.Context) {
		asset, err := s.ReadableAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), transport.IDQuery(c, "context"))
		if err != nil {
			transport.Fail(c, err)
			return
		}
		// Uploaded bytes are immutable. Always check current access before validating a cached copy.
		cacheable := asset.ParentID != 0 && (asset.Purpose == domain.AssetAvatar || asset.Purpose == domain.AssetRecruitment)
		if cacheable {
			tag := `"asset-` + shared.Number(asset.ID) + `"`
			c.Header("Cache-Control", "private, no-cache, must-revalidate")
			c.Header("ETag", tag)
			for _, candidate := range strings.Split(c.GetHeader("If-None-Match"), ",") {
				candidate = strings.TrimSpace(candidate)
				if candidate == "*" || strings.TrimPrefix(candidate, "W/") == tag {
					c.Status(http.StatusNotModified)
					return
				}
			}
		}
		file, err := s.FetchAsset(transport.Context(c), asset)
		if err != nil && cacheable {
			c.Header("Cache-Control", "private, no-store")
			c.Header("ETag", "")
		}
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
	g.GET("/feedback/:id/assets/:asset_id", transport.ParameterIDs("id", "asset_id"), middleware.Permission("feedback:manage"), func(c *gin.Context) {
		f, err := s.ReviewAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "asset_id"), transport.IDParam(c, "id"), domain.AssetFeedback)
		transport.SendFile(c, f, err)
	})
	g.GET("/reports/:id/assets/:asset_id", transport.ParameterIDs("id", "asset_id"), middleware.Permission("report:manage"), func(c *gin.Context) {
		f, err := s.ReviewAsset(transport.Context(c), transport.Actor(c), transport.IDParam(c, "asset_id"), transport.IDParam(c, "id"), domain.AssetReport)
		transport.SendFile(c, f, err)
	})
}

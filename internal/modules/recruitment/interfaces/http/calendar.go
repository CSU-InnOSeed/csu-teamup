package http

import (
	app "csu-teamup/internal/modules/recruitment/application"
	"csu-teamup/internal/modules/recruitment/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

func registerCalendar(u *gin.RouterGroup, s *app.Service) {
	u.GET("/me/calendar", func(c *gin.Context) {
		team := transport.IDQuery(c, "team_id")
		if c.Query("team_id") != "" && team == 0 {
			transport.Fail(c, shared.ErrInvalid)
			return
		}
		v, err := s.Calendar(transport.Context(c), transport.Actor(c), team, c.Query("date"))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/me/calendar-preferences", func(c *gin.Context) {
		v, err := s.CalendarPreferences(transport.Context(c), transport.Actor(c))
		transport.Reply(c, 200, v, err)
	})
	u.PUT("/me/calendar-preferences", func(c *gin.Context) {
		if in, ok := transport.Body[domain.CalendarPreferences](c, false); ok {
			command(s, c, 200, 0, in, func(team app.Commands) (any, error) { return team.SetCalendarPreferences(transport.Actor(c), in) })
		}
	})
	u.GET("/recruitments/:id/conflicts", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Conflicts(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/occurrences/:id", transport.ParameterIDs("id"), func(c *gin.Context) {
		v, err := s.Occurrence(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"))
		transport.Reply(c, 200, v, err)
	})
	u.GET("/occurrences/:id/export", transport.ParameterIDs("id"), func(c *gin.Context) {
		body, err := s.ExportCalendar(transport.Context(c), transport.Actor(c), transport.IDParam(c, "id"), c.Query("remaining") == "1")
		if err != nil {
			transport.Fail(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.Header("Content-Disposition", `attachment; filename="luban.ics"`)
		c.Data(200, "text/calendar; charset=utf-8", body)
	})
	u.POST("/occurrences/:id/attendance", transport.ParameterIDs("id"), func(c *gin.Context) {
		id := transport.IDParam(c, "id")
		if in, ok := transport.Body[app.AttendanceInput](c, false); ok {
			command(s, c, 204, id, in, func(team app.Commands) (any, error) { return nil, team.Attendance(transport.Actor(c), id, in) })
		}
	})
	for _, action := range []string{"preview-location", "location"} {
		u.POST("/occurrences/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			if in, ok := transport.Body[app.PlaceInput](c, false); ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) {
					return team.ChangePlace(transport.Actor(c), id, in, action == "preview-location")
				})
			}
		})
	}
	for _, action := range []string{"cancel", "reschedule"} {
		u.POST("/occurrences/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			if in, ok := transport.Body[app.ChangeInput](c, false); ok {
				command(s, c, 204, id, in, func(team app.Commands) (any, error) {
					return nil, team.ChangeOccurrence(transport.Actor(c), id, action == "cancel", in)
				})
			}
		})
	}
}

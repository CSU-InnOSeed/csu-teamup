package http

import (
	"time"

	app "csu-teamup/internal/modules/recruitment/application"
	"csu-teamup/internal/modules/recruitment/domain"
	transport "csu-teamup/internal/platform/http"
	"csu-teamup/internal/shared"
	"github.com/gin-gonic/gin"
)

// Only persist the command receipt for retries. Names, skills and the
// captain's note are read from an authorized, live view of the offer.
type roleReceipt struct {
	ID           shared.ID `json:"id,string"`
	ToID         string    `json:"to_id"`
	TermsVersion int       `json:"terms_version"`
	Status       string    `json:"status"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func roleResult(o domain.RoleOffer, err error) (any, error) {
	return roleReceipt{ID: o.ID, ToID: o.ToID, TermsVersion: o.TermsVersion, Status: o.Status, ExpiresAt: o.ExpiresAt}, err
}

func registerRoles(u *gin.RouterGroup, s *app.Service) {
	u.POST("/applications/:id/flexibility", transport.ParameterIDs("id"), func(c *gin.Context) {
		id := transport.IDParam(c, "id")
		if in, ok := transport.Body[struct {
			Flexible bool `json:"flexible"`
		}](c, false); ok {
			command(s, c, 204, id, in, func(team app.Commands) (any, error) {
				return nil, team.SetFlexibility(transport.Actor(c), id, in.Flexible)
			})
		}
	})
	u.POST("/recruitments/:id/role-offers", transport.ParameterIDs("id"), func(c *gin.Context) {
		id := transport.IDParam(c, "id")
		if in, ok := transport.Body[app.RoleProposal](c, false); ok {
			command(s, c, 201, id, in, func(team app.Commands) (any, error) { return roleResult(team.ProposeRole(transport.Actor(c), id, in)) })
		}
	})
	for _, action := range []string{"accept", "decline", "withdraw"} {
		u.POST("/role-offers/:id/"+action, transport.ParameterIDs("id"), func(c *gin.Context) {
			id := transport.IDParam(c, "id")
			if in, ok := transport.Body[app.RoleDecision](c, true); ok {
				command(s, c, 200, id, in, func(team app.Commands) (any, error) {
					return roleResult(team.DecideRole(transport.Actor(c), id, action, in))
				})
			}
		})
	}
}

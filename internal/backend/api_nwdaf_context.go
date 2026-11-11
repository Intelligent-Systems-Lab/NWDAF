package backend

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/pkg/factory"
)

// nwdafContextResponse is the local information a backend reads once at
// startup (architecture section 9.2). Go answers from its configuration and
// does not ask the backends whether they are ready (D24).
type nwdafContextResponse struct {
	NFInstanceID string                        `json:"nfInstanceId"`
	APIRoot      string                        `json:"apiRoot"`
	Roles        map[factory.Role]roleEndpoint `json:"roles"`
}

type roleEndpoint struct {
	Endpoint string `json:"endpoint"`
}

// HandleGetNwdafContext serves GET /internal/nwdaf-context.
func (s *Server) HandleGetNwdafContext(c *gin.Context) {
	cfg := s.cfg
	roles := make(map[factory.Role]roleEndpoint)
	for _, role := range []factory.Role{factory.RoleAnLF, factory.RoleMTLF} {
		if endpoint, configured := cfg.RoleEndpoint(role); configured {
			roles[role] = roleEndpoint{Endpoint: endpoint}
		}
	}
	c.Header(ResponseSourceHeader, ResponseSourceGo)
	c.JSON(http.StatusOK, nwdafContextResponse{
		NFInstanceID: s.nfInstanceID,
		APIRoot:      cfg.GetSbiUri(),
		Roles:        roles,
	})
}

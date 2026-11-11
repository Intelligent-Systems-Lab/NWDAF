package sbi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/util"
)

// getCallbackRoutes lists the callback URIs that Go writes for backends,
// "/{role}/{apiName}{rest}" under factory.NwdafCallbackResURIPrefix
// (architecture section 9.4).
func (s *Server) getCallbackRoutes() []Route {
	return []Route{
		{
			Name:    "ReceiveBackendCallback",
			Method:  http.MethodPost,
			Pattern: "/:role/:apiName/*rest",
			APIFunc: s.HandleCallback,
		},
	}
}

// HandleCallback receives a notification on a callback URI that Go wrote and
// forwards it to the backend of the role in the path.
func (s *Server) HandleCallback(c *gin.Context) {
	body, ok := readMLModelBody(c, "application/json")
	if !ok {
		return
	}
	if problem := s.processor.ForwardCallback(c, body); problem != nil {
		util.GinProblemJson(c, problem)
	}
}

package sbi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/util"
)

// getCallbackRoutes lists the callback URIs that Go writes for backends,
// "/{role}/{apiName}{rest}" under factory.NwdafCallbackResURIPrefix
// (architecture section 9.4), and the callback of the UPF notifications of
// the subscriptions that Go shares at SMFs (section 9.5).
func (s *Server) getCallbackRoutes() []Route {
	return []Route{
		{
			Name:    "ReceiveUPFNotification",
			Method:  http.MethodPost,
			Pattern: "/upf-event-exposure",
			APIFunc: s.HandleUPFNotification,
		},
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
	body, problem := readBody(c, jsonMediaType)
	if problem == nil {
		problem = s.Processor().ForwardCallback(c, body)
	}
	if problem != nil {
		util.GinProblemJson(c, problem)
	}
}

// HandleUPFNotification receives a UPF notification and distributes it to the
// local references of the shared subscription.
func (s *Server) HandleUPFNotification(c *gin.Context) {
	body, problem := readBody(c, jsonMediaType)
	if problem == nil {
		problem = s.Processor().DistributeUPFNotification(c, body)
	}
	if problem != nil {
		util.GinProblemJson(c, problem)
	}
}

package anlf

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/openapi/models"
)

type Route struct {
	Name    string
	Method  string
	Pattern string
	APIFunc gin.HandlerFunc
}

func applyRoutes(router gin.IRoutes, routes []Route) {
	for _, route := range routes {
		router.Handle(route.Method, route.Pattern, route.APIFunc)
	}
}

type mlModelGateway interface {
	HandleCreateMLModelProvisionFromBackend(
		context.Context,
		[]byte,
		*backend.SelectedTarget,
	) (*backend.StandardResponse, *models.ProblemDetails)
	HandleReplaceMLModelProvisionFromBackend(
		context.Context,
		string,
		[]byte,
	) (*backend.StandardResponse, *models.ProblemDetails)
	HandleDeleteMLModelProvisionFromBackend(
		context.Context,
		string,
	) (*backend.StandardResponse, *models.ProblemDetails)
	HandleCreateMLModelMonitorRegistrationFromBackend(
		context.Context,
		[]byte,
		*backend.SelectedTarget,
	) (*backend.StandardResponse, *models.ProblemDetails)
	HandleDeleteMLModelMonitorRegistrationFromBackend(
		context.Context,
		string,
	) (*backend.StandardResponse, *models.ProblemDetails)
	HandleMLModelMonitorNotification(
		context.Context,
		string,
		[]byte,
	) (*backend.StandardResponse, *models.ProblemDetails)
}

// Server holds the AnLF backend routes served on the single internal API
// listener of internal/backend. The collection routes shared with MTLF
// backends are registered by internal/mtlf.
type Server struct {
	processor any
	mlModel   mlModelGateway
}

func NewServer(processor any, mlModel mlModelGateway) *Server {
	return &Server{processor: processor, mlModel: mlModel}
}

func (s *Server) AddRoutes(router gin.IRoutes) {
	routes := s.eventsSubscriptionNotificationRoutes()
	routes = append(routes, s.trainingDataDescriptorRoutes()...)
	routes = append(routes, s.anlfMLModelRoutes()...)
	applyRoutes(router, routes)
}

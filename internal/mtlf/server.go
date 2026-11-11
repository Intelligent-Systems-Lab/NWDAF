package mtlf

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/pkg/factory"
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

// Server holds the MTLF backend routes served on the single internal API
// listener of internal/backend.
type Server struct {
	processor             any
	publicCallbackBaseURI string
}

func NewServer(cfg *factory.Config, processor any) *Server {
	return &Server{
		processor:             processor,
		publicCallbackBaseURI: strings.TrimRight(cfg.GetSbiUri(), "/"),
	}
}

// AddRoutes registers the MTLF backend routes, including the collection
// routes that AnLF backends use as well.
func (s *Server) AddRoutes(router gin.IRoutes) {
	routes := s.adrfRetrievalRoutes()
	routes = append(routes, s.adrfMLModelRoutes()...)
	routes = append(routes, s.nfDiscoveryRoutes()...)
	routes = append(routes, s.udmCollectionRoutes()...)
	routes = append(routes, s.smfEventExposureRoutes()...)
	routes = append(routes, s.adrfStorageRoutes()...)
	routes = append(routes, s.mtlfMLModelRoutes()...)
	applyRoutes(router, routes)
}

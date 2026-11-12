package backend

import (
	"context"
	"net"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
	"github.com/free5gc/util/httpwrapper"
	logger_util "github.com/free5gc/util/logger"
)

// Internal headers (architecture section 9.1). TargetAPIRootHeader carries
// the apiRoot of the NF a request goes to and TargetURIHeader the URI of a
// notification to send; ResponseSourceHeader marks every internal API response
// with its origin.
const (
	TargetAPIRootHeader       = "X-NWDAF-Target-Api-Root"
	TargetURIHeader           = "X-NWDAF-Target-Uri"
	ResponseSourceHeader      = "X-NWDAF-Response-Source"
	ResponseSourcePeer        = "PEER"
	ResponseSourcePeerInvalid = "PEER_INVALID"
	ResponseSourceGo          = "GO"
)

// Server is the single backend-facing internal API: one listener on
// backend.bindingIPv4 and backend.port for every role.
type Server struct {
	cfg              *factory.Config
	nfInstanceID     string
	consumer         *consumer.Consumer
	smfSubscriptions *nwdaf_context.SMFSubscriptions
	httpServer       *http.Server
	listener         net.Listener
	router           *gin.Engine
}

// NewServer builds the internal API. nfInstanceID is the NF instance ID that
// the NWDAF context holds, consumer sends the requests that backends ask Go
// to send, and smfSubscriptions holds the subscriptions that Go shares at
// SMFs.
func NewServer(
	cfg *factory.Config,
	nfInstanceID string,
	consumer *consumer.Consumer,
	smfSubscriptions *nwdaf_context.SMFSubscriptions,
) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)

	s := &Server{
		cfg:              cfg,
		nfInstanceID:     nfInstanceID,
		consumer:         consumer,
		smfSubscriptions: smfSubscriptions,
		router:           logger_util.NewGinWithLogrus(logger.GinLog),
	}
	// Paths outside architecture section 9.2 answer 404, also with a
	// trailing slash, instead of a redirect.
	s.router.RedirectTrailingSlash = false
	s.router.Use(gin.Recovery())
	s.router.GET("/internal/nwdaf-context", s.HandleGetNwdafContext)
	s.router.POST("/internal/notifications/:apiName", s.HandleSendNotification)
	s.router.POST(smfSubscriptionsPath, s.HandleCreateSMFSubscription)
	s.router.PUT(smfSubscriptionsPath+"/:id", s.HandleRenewSMFSubscription)
	s.router.DELETE(smfSubscriptionsPath+"/:id", s.HandleDeleteSMFSubscription)
	for _, operation := range standardOperations() {
		s.router.Handle(operation.method, operation.path, s.handleStandard(operation))
	}
	s.router.NoRoute(func(c *gin.Context) {
		writeGoProblem(c, &models.ProblemDetails{Status: http.StatusNotFound})
	})

	httpServer, err := httpwrapper.NewHttp2Server(cfg.GetBackendBindingAddr(), "", s.router)
	if err != nil {
		return nil, err
	}
	s.httpServer = httpServer
	return s, nil
}

// Run binds the listener before returning so that a bind failure fails
// startup, then serves in the background.
func (s *Server) Run(wg *sync.WaitGroup) error {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", s.httpServer.Addr)
	if err != nil {
		return err
	}
	s.listener = listener

	wg.Add(1)
	go s.startServer(wg)
	return nil
}

func (s *Server) Shutdown() {
	const shutdownTimeout = 2 * time.Second

	logger.BackendLog.Infof("Stop backend server (listen on %s)", s.httpServer.Addr)
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.httpServer.Shutdown(ctx); err != nil {
		logger.BackendLog.Errorf("Could not close backend server: %v", err)
	}
}

func (s *Server) startServer(wg *sync.WaitGroup) {
	defer func() {
		if p := recover(); p != nil {
			logger.BackendLog.Fatalf("panic: %v\n%s", p, string(debug.Stack()))
		}
		wg.Done()
	}()

	logger.BackendLog.Infof("Start backend server (listen on %s)", s.httpServer.Addr)
	if err := s.httpServer.Serve(s.listener); err != nil && err != http.ErrServerClosed {
		logger.BackendLog.Errorf("Backend server error: %v", err)
	}
	logger.BackendLog.Infof("Backend server (listen on %s) stopped", s.httpServer.Addr)
}

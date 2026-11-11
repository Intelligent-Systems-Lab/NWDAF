package backend

import (
	"context"
	"net"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/util/httpwrapper"
	logger_util "github.com/free5gc/util/logger"
)

// ResponseSourceHeader marks every internal API response with its origin
// (architecture section 9.1).
const (
	ResponseSourceHeader = "X-NWDAF-Response-Source"
	ResponseSourceGo     = "GO"
)

// Server is the single backend-facing internal API: one listener on
// backend.bindingIPv4 and backend.port for every role.
type Server struct {
	cfg          *factory.Config
	nfInstanceID string
	httpServer   *http.Server
	listener     net.Listener
	router       *gin.Engine
}

// NewServer builds the internal API. nfInstanceID is the NF instance ID that
// the NWDAF context holds. legacyRoutes registers the per-role backend routes
// that remain until the standard internal API replaces them.
func NewServer(cfg *factory.Config, nfInstanceID string, legacyRoutes func(gin.IRoutes)) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)

	s := &Server{
		cfg:          cfg,
		nfInstanceID: nfInstanceID,
		router:       logger_util.NewGinWithLogrus(logger.GinLog),
	}
	s.router.Use(gin.Recovery())
	s.router.GET("/internal/nwdaf-context", s.HandleGetNwdafContext)
	legacyRoutes(s.router)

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

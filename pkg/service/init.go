package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"github.com/free5gc/nwdaf/internal/anlf"
	anlfclient "github.com/free5gc/nwdaf/internal/anlf/client"
	anlfprocessor "github.com/free5gc/nwdaf/internal/anlf/processor"
	"github.com/free5gc/nwdaf/internal/backend"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/mtlf"
	mtlfclient "github.com/free5gc/nwdaf/internal/mtlf/client"
	mtlfprocessor "github.com/free5gc/nwdaf/internal/mtlf/processor"
	"github.com/free5gc/nwdaf/internal/sbi"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/internal/sbi/notifier"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/oauth"
)

var _ app.App = &NwdafApp{}

const nrfDeregistrationTimeout = 5 * time.Second

type NwdafApp struct {
	cfg               *factory.Config
	nwdafCtx          *nwdaf_context.NWDAFContext
	ctx               context.Context
	cancel            context.CancelFunc
	consumer          *consumer.Consumer
	nrfManagement     consumer.NFManagementService
	processor         *processor.Processor
	sbiServer         *sbi.Server
	backendServer     *backend.Server
	wg                sync.WaitGroup
	deregisterTimeout time.Duration
}

func NewApp(ctx context.Context, cfg *factory.Config) (*NwdafApp, error) {
	nwdaf := &NwdafApp{
		cfg:               cfg,
		deregisterTimeout: nrfDeregistrationTimeout,
	}

	// Set log settings
	if cfg.Logger != nil {
		nwdaf.SetLogEnable(cfg.Logger.Enable)
		nwdaf.SetLogLevel(cfg.Logger.Level)
		nwdaf.SetReportCaller(cfg.Logger.ReportCaller)
	}

	nwdaf.ctx, nwdaf.cancel = context.WithCancel(ctx)

	if err := nwdaf.initContext(); err != nil {
		return nil, err
	}

	var err error
	nwdaf.consumer, err = consumer.NewConsumer(nwdaf)
	if err != nil {
		return nil, err
	}
	nwdaf.nrfManagement = nwdaf.consumer

	nwdaf.processor = processor.NewProcessor(nwdaf)
	nwdaf.processor.SetMLModelPeerConsumer(nwdaf.consumer)
	mtlfClient, err := nwdaf.connectBackends()
	if err != nil {
		return nil, err
	}

	nwdaf.sbiServer, err = sbi.NewServer(nwdaf, "")
	if err != nil {
		return nil, err
	}
	nwdaf.backendServer, err = backend.NewServer(cfg, nwdaf.nwdafCtx.NfId, nwdaf.legacyBackendRoutes(mtlfClient))
	if err != nil {
		return nil, err
	}
	return nwdaf, nil
}

func (a *NwdafApp) initContext() error {
	nwdaf_context.InitWithNFInstanceID(a.cfg.GetNFInstanceID())
	a.nwdafCtx = nwdaf_context.GetSelf()
	nwdafInfo, err := nwdaf_context.NwdafInfoFromConfig(a.cfg.Configuration.NwdafInfo, a.cfg.GetServiceNameList())
	if err == nil {
		err = a.nwdafCtx.ConfigureNFManagement(nwdaf_context.NFManagementConfig{
			NrfURI:       a.cfg.GetNrfUri(),
			NrfCertPEM:   a.cfg.GetNrfCertPem(),
			NwdafName:    a.cfg.GetNwdafName(),
			SBIURI:       a.cfg.GetSbiUri(),
			SBIScheme:    a.cfg.GetSbiScheme(),
			RegisterIPv4: a.cfg.GetSbiRegisterIP(),
			SBIPort:      a.cfg.GetSbiPort(),
			ServiceNames: a.cfg.GetServiceNameList(),
			NwdafInfo:    nwdafInfo,
		})
	}
	if err != nil {
		return fmt.Errorf("configure NRF NFManagement context: %w", err)
	}
	return nil
}

// connectBackends creates a client for each configured role and returns the
// MTLF client, or nil when MTLF is not configured.
func (a *NwdafApp) connectBackends() (*mtlfclient.BackendClient, error) {
	timeout := a.cfg.GetRequestTimeout()
	if endpoint, configured := a.cfg.RoleEndpoint(factory.RoleAnLF); configured {
		client := anlfclient.NewClient(endpoint, timeout)
		a.processor.SetAnLFBackend(client, client)
	}
	endpoint, configured := a.cfg.RoleEndpoint(factory.RoleMTLF)
	if !configured {
		return nil, nil
	}
	client, err := mtlfclient.NewBackendClient(endpoint, timeout, nil)
	if err != nil {
		return nil, fmt.Errorf("create MTLF backend client: %w", err)
	}
	a.processor.SetMTLFBackend(client)
	return client, nil
}

// legacyBackendRoutes serves the AnLF and MTLF backend routes on the single
// internal API until the standard internal API replaces them.
func (a *NwdafApp) legacyBackendRoutes(mtlfClient *mtlfclient.BackendClient) func(gin.IRoutes) {
	anlfProcessor := anlfprocessor.NewProcessor(notifier.NewReportDispatcher(a.ctx))
	if mtlfClient != nil {
		anlfProcessor.SetTrainingDataDescriptorRelay(mtlfClient)
	}
	var discoveryProxy interface {
		DiscoverNFInstances(context.Context, backend.NFDiscoveryQuery) (*consumer.NFDiscoveryResult, error)
	}
	if a.cfg.NrfRegistrationEnabled() {
		discoveryProxy = a.consumer
	}
	mtlfProcessor := mtlfprocessor.New(a.processor, discoveryProxy, a.consumer, a.consumer)

	anlfRoutes := anlf.NewServer(anlfProcessor, a.processor)
	mtlfRoutes := mtlf.NewServer(a.cfg, mtlfProcessor)
	return func(router gin.IRoutes) {
		anlfRoutes.AddRoutes(router)
		mtlfRoutes.AddRoutes(router)
	}
}

func (a *NwdafApp) Config() *factory.Config {
	return a.cfg
}

func (a *NwdafApp) Context() *nwdaf_context.NWDAFContext {
	return a.nwdafCtx
}

func (a *NwdafApp) CancelContext() context.Context {
	return a.ctx
}

func (a *NwdafApp) Processor() *processor.Processor {
	return a.processor
}

func (a *NwdafApp) SetLogEnable(enable bool) {
	logger.MainLog.Infof("Log enable is set to [%v]", enable)
	if enable {
		logger.Log.SetOutput(os.Stderr)
	} else {
		logger.Log.SetOutput(io.Discard)
	}
}

func (a *NwdafApp) SetLogLevel(level string) {
	lvl, err := logrus.ParseLevel(level)
	if err != nil {
		logger.MainLog.Warnf("Log level [%s] is invalid", level)
		return
	}
	logger.MainLog.Infof("Log level is set to [%s]", level)
	logger.Log.SetLevel(lvl)
}

func (a *NwdafApp) SetReportCaller(reportCaller bool) {
	logger.MainLog.Infof("Report Caller is set to [%v]", reportCaller)
	logger.Log.SetReportCaller(reportCaller)
}

func (a *NwdafApp) Start() {
	if err := a.Run(); err != nil {
		logger.InitLog.Fatalf("Run NWDAF failed: %+v", err)
	}
}

func (a *NwdafApp) Run() error {
	logger.InitLog.Infoln("NWDAF starting")

	if err := a.startRuntime(); err != nil {
		a.cancel()
		if errors.Is(err, context.Canceled) && a.ctx.Err() != nil {
			logger.InitLog.Infoln("NWDAF startup canceled by shutdown signal")
			return nil
		}
		return err
	}

	a.WaitRoutineStopped()
	return nil
}

func (a *NwdafApp) startRuntime() error {
	if a.cfg.NrfRegistrationEnabled() {
		result, registrationErr := a.nrfManagement.RegisterNFInstance(a.ctx)
		a.nwdafCtx.RecordHeartBeatTimer(result.HeartBeatTimer)
		if registrationErr != nil {
			if result.RemoteRegistered {
				if result.OAuth2Required {
					a.nwdafCtx.RecordOAuth2Required(result.ResourceURI)
				} else {
					a.nwdafCtx.MarkRegistered(result.ResourceURI)
				}
				a.deregisterFromNrf()
			}
			return fmt.Errorf("register NWDAF with NRF: %w", registrationErr)
		}
		if result.OAuth2Required {
			a.nwdafCtx.RecordOAuth2Required(result.ResourceURI)
			a.logOAuthCertificateState()
		} else {
			a.nwdafCtx.MarkRegistered(result.ResourceURI)
		}
		logger.InitLog.Infof(
			"Registered NWDAF with NRF: nfInstanceId=%s oauth2Required=%t",
			a.nwdafCtx.NfId,
			result.OAuth2Required,
		)
	} else {
		logger.InitLog.Info("NRF registration is disabled for configured-endpoint deployment")
	}

	if ctxErr := a.ctx.Err(); ctxErr != nil {
		a.deregisterFromNrf()
		return fmt.Errorf("startup canceled after NRF registration: %w", ctxErr)
	}
	if serverErr := a.startOwnedServers(); serverErr != nil {
		a.deregisterFromNrf()
		a.stopOwnedServers()
		a.wg.Wait()
		return fmt.Errorf("start NWDAF listeners after NRF registration: %w", serverErr)
	}
	if ctxErr := a.ctx.Err(); ctxErr != nil {
		a.deregisterFromNrf()
		a.stopOwnedServers()
		a.wg.Wait()
		return fmt.Errorf("startup canceled after listener startup: %w", ctxErr)
	}

	a.wg.Add(1)
	go a.listenShutdownEvent()
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.processor.RunMLModelPeerCleanup(a.ctx)
	}()
	logger.InitLog.Infoln("NWDAF startup complete")
	return nil
}

func (a *NwdafApp) logOAuthCertificateState() {
	certPath := a.nwdafCtx.NrfCertPem()
	if certPath == "" {
		logger.InitLog.Error(
			"NRF requires OAuth2 but nrfCertPem is not configured; " +
				"protected inbound SBI requests will be rejected",
		)
		return
	}
	if _, err := oauth.ParsePublicKeyFromPEM(certPath); err != nil {
		logger.InitLog.Errorf(
			"NRF requires OAuth2 but nrfCertPem is unusable; "+
				"protected inbound SBI requests will be rejected: path=%s err=%v",
			certPath,
			err,
		)
	}
}

func (a *NwdafApp) listenShutdownEvent() {
	defer func() {
		if p := recover(); p != nil {
			logger.InitLog.Fatalf("panic: %v\n%s", p, string(debug.Stack()))
		}
		a.wg.Done()
	}()

	<-a.ctx.Done()
	a.terminateProcedure()
}

func (a *NwdafApp) Terminate() {
	a.cancel()
}

// startOwnedServers leaves already-started listeners running on error so the
// lifecycle owner can deregister from NRF before listener cleanup.
func (a *NwdafApp) startOwnedServers() error {
	if err := a.sbiServer.Run(&a.wg); err != nil {
		return err
	}
	return a.backendServer.Run(&a.wg)
}

func (a *NwdafApp) stopOwnedServers() {
	if a.backendServer != nil {
		a.backendServer.Shutdown()
	}
	if a.sbiServer != nil {
		a.sbiServer.Shutdown()
	}
}

func (a *NwdafApp) terminateProcedure() {
	logger.MainLog.Infof("Terminating NWDAF...")

	a.deregisterFromNrf()

	a.stopOwnedServers()

	logger.InitLog.Infof("NWDAF terminated")
}

func (a *NwdafApp) deregisterFromNrf() {
	if a.nrfManagement == nil || !a.nwdafCtx.RegistrationState().Registered {
		return
	}

	timeout := a.deregisterTimeout
	if timeout <= 0 {
		timeout = nrfDeregistrationTimeout
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := a.nrfManagement.DeregisterNFInstance(cleanupCtx); err != nil {
		logger.InitLog.Errorf(
			"Deregister NWDAF from NRF failed: nfInstanceId=%s err=%v",
			a.nwdafCtx.NfId,
			err,
		)
		return
	}
	a.nwdafCtx.MarkDeregistered()
	logger.InitLog.Infof("Deregistered NWDAF from NRF: nfInstanceId=%s", a.nwdafCtx.NfId)
}

func (a *NwdafApp) WaitRoutineStopped() {
	a.wg.Wait()
	logger.MainLog.Infof("NWDAF App is terminated")
}

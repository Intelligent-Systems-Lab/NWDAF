package processor

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

type NwdafApp interface {
	app.App
	CancelContext() context.Context
}

type eventsSubscriptionBackend interface {
	CreateEventsSubscription(
		context.Context,
		*models.NnwdafEventsSubscription,
	) (*models.NnwdafEventsSubscription, string, error)
	ReplaceEventsSubscription(
		context.Context,
		string,
		*models.NnwdafEventsSubscription,
	) (*models.NnwdafEventsSubscription, error)
	DeleteEventsSubscription(context.Context, string) error
}

type mtlfMLModelBackend interface {
	CreateMLModelProvisionSubscription(context.Context, []byte) (*backend.StandardResponse, error)
	ReplaceMLModelProvisionSubscription(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeleteMLModelProvisionSubscription(context.Context, string) (*backend.StandardResponse, error)
	CreateMLModelMonitorRegistration(context.Context, []byte) (*backend.StandardResponse, error)
	DeleteMLModelMonitorRegistration(context.Context, string) (*backend.StandardResponse, error)
	DeliverMLModelMonitorNotification(context.Context, []byte) (*backend.StandardResponse, error)
	DeliverAdrfRetrievalNotification(context.Context, []byte) (*backend.StandardResponse, error)
	CreateMLModelTrainingSubscription(context.Context, []byte, string) (*backend.StandardResponse, error)
	ReplaceMLModelTrainingSubscription(context.Context, string, []byte) (*backend.StandardResponse, error)
	PatchMLModelTrainingSubscription(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeleteMLModelTrainingSubscription(context.Context, string) (*backend.StandardResponse, error)
	DeliverMLModelTrainingNotification(context.Context, []byte) (*backend.StandardResponse, error)
}

type anlfMLModelBackend interface {
	DeliverMLModelProvisionNotification(context.Context, string, []byte) (*backend.StandardResponse, error)
	CreateMLModelMonitorSubscription(context.Context, []byte) (*backend.StandardResponse, error)
	ReplaceMLModelMonitorSubscription(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeleteMLModelMonitorSubscription(context.Context, string) (*backend.StandardResponse, error)
}

type mlModelPeerConsumer interface {
	CreatePeerMLModelProvision(
		context.Context,
		backend.SelectedTarget,
		[]byte,
	) (*backend.StandardResponse, error)
	ReplacePeerMLModelProvision(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeletePeerMLModelProvision(context.Context, string) (*backend.StandardResponse, error)
	CreatePeerMLModelMonitorRegistration(
		context.Context,
		backend.SelectedTarget,
		[]byte,
	) (*backend.StandardResponse, error)
	DeletePeerMLModelMonitorRegistration(context.Context, string) (*backend.StandardResponse, error)
	CreatePeerMLModelMonitorSubscription(
		context.Context,
		backend.SelectedTarget,
		[]byte,
	) (*backend.StandardResponse, error)
	ReplacePeerMLModelMonitorSubscription(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeletePeerMLModelMonitorSubscription(context.Context, string) (*backend.StandardResponse, error)
	CreatePeerMLModelTraining(
		context.Context,
		backend.SelectedTarget,
		[]byte,
	) (*backend.StandardResponse, error)
	ReplacePeerMLModelTraining(context.Context, string, []byte) (*backend.StandardResponse, error)
	PatchPeerMLModelTraining(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeletePeerMLModelTraining(context.Context, string) (*backend.StandardResponse, error)
}

type Processor struct {
	nwdaf         NwdafApp
	eventsBackend eventsSubscriptionBackend
	eventsMu      sync.Mutex
	// mlModelMu protects only in-memory ML model route transitions. Peer,
	// backend, and callback I/O must run after releasing it.
	mlModelMu                sync.Mutex
	mlModelOperationRevision uint64
	mtlfMLModelBackend       mtlfMLModelBackend
	anlfMLModelBackend       anlfMLModelBackend
	mlModelHTTPClient        *http.Client
	mlModelPeerConsumer      mlModelPeerConsumer
}

func (p *Processor) config() *factory.Config {
	if p == nil || p.nwdaf == nil {
		return nil
	}
	return p.nwdaf.Config()
}

func NewProcessor(nwdaf NwdafApp) *Processor {
	p := &Processor{
		nwdaf:             nwdaf,
		mlModelHTTPClient: http.DefaultClient,
	}

	logger.ProcLog.Info("Processor initialized")
	return p
}

func (p *Processor) SetMLModelHTTPClient(client *http.Client) {
	if client != nil {
		p.mlModelHTTPClient = client
	}
}

func (p *Processor) SetMLModelPeerConsumer(consumer mlModelPeerConsumer) {
	p.mlModelPeerConsumer = consumer
}

// SetAnLFBackend is called only when the AnLF role is configured.
func (p *Processor) SetAnLFBackend(
	eventsBackend eventsSubscriptionBackend,
	mlModelBackend anlfMLModelBackend,
) {
	p.eventsBackend = eventsBackend
	p.anlfMLModelBackend = mlModelBackend
}

// SetMTLFBackend is called only when the MTLF role is configured.
func (p *Processor) SetMTLFBackend(mlModelBackend mtlfMLModelBackend) {
	p.mtlfMLModelBackend = mlModelBackend
}

// HandleAdrfRetrievalNotify forwards a standard ADRF callback to the MTLF backend.
func (p *Processor) HandleAdrfRetrievalNotify(
	ctx context.Context,
	body []byte,
) (*backend.StandardResponse, error) {
	if p.mtlfMLModelBackend == nil {
		return nil, errors.New("MTLF backend is unavailable")
	}
	return p.mtlfMLModelBackend.DeliverAdrfRetrievalNotification(ctx, body)
}

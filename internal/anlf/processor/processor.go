package processor

import (
	"context"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/openapi/models"
)

type eventsSubscriptionNotificationDispatcher interface {
	DispatchEventsSubscriptionNotifications(
		[]models.NnwdafEventsSubscriptionNotification,
		[]byte,
	) error
}

type trainingDataDescriptorRelay interface {
	PutTrainingDataDescriptor(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeleteTrainingDataDescriptor(context.Context, string) (*backend.StandardResponse, error)
}

type Processor struct {
	notificationDispatcher eventsSubscriptionNotificationDispatcher
	trainingDataRelay      trainingDataDescriptorRelay
}

// SetTrainingDataDescriptorRelay is called only when the MTLF role is configured.
func (p *Processor) SetTrainingDataDescriptorRelay(relay trainingDataDescriptorRelay) {
	p.trainingDataRelay = relay
}

func NewProcessor(dispatchers ...eventsSubscriptionNotificationDispatcher) *Processor {
	processor := &Processor{}
	if len(dispatchers) > 0 {
		processor.notificationDispatcher = dispatchers[0]
	}
	return processor
}

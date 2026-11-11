package processor

import (
	"context"

	"github.com/free5gc/nwdaf/internal/backend"
)

type trainingDataDescriptorRelay interface {
	PutTrainingDataDescriptor(context.Context, string, []byte) (*backend.StandardResponse, error)
	DeleteTrainingDataDescriptor(context.Context, string) (*backend.StandardResponse, error)
}

type Processor struct {
	trainingDataRelay trainingDataDescriptorRelay
}

// SetTrainingDataDescriptorRelay is called only when the MTLF role is configured.
func (p *Processor) SetTrainingDataDescriptorRelay(relay trainingDataDescriptorRelay) {
	p.trainingDataRelay = relay
}

func NewProcessor() *Processor {
	return &Processor{}
}

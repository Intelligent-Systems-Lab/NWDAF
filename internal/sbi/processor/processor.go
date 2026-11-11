package processor

import (
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
)

type Processor struct {
	nwdaf            app.App
	smfSubscriptions *nwdaf_context.SMFSubscriptions
}

func (p *Processor) config() *factory.Config {
	return p.nwdaf.Config()
}

// NewProcessor builds the processor; smfSubscriptions holds the
// subscriptions that Go shares at SMFs, whose notifications it distributes.
func NewProcessor(nwdaf app.App, smfSubscriptions *nwdaf_context.SMFSubscriptions) *Processor {
	p := &Processor{nwdaf: nwdaf, smfSubscriptions: smfSubscriptions}

	logger.ProcLog.Info("Processor initialized")
	return p
}

package processor

import (
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
)

type Processor struct {
	nwdaf app.App
}

func (p *Processor) config() *factory.Config {
	return p.nwdaf.Config()
}

func NewProcessor(nwdaf app.App) *Processor {
	p := &Processor{nwdaf: nwdaf}

	logger.ProcLog.Info("Processor initialized")
	return p
}

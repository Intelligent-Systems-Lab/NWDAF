package consumer

import (
	"testing"

	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/pkg/factory"
)

type testConsumerApp struct {
	cfg *factory.Config
	ctx *nwdaf_context.NWDAFContext
}

func newTestConsumerApp(cfg *factory.Config) *testConsumerApp {
	nwdaf_context.InitWithNFInstanceID("")
	return &testConsumerApp{
		cfg: cfg,
		ctx: nwdaf_context.GetSelf(),
	}
}

func (a *testConsumerApp) SetLogEnable(bool) {}

func (a *testConsumerApp) SetLogLevel(string) {}

func (a *testConsumerApp) SetReportCaller(bool) {}

func (a *testConsumerApp) Start() {}

func (a *testConsumerApp) Terminate() {}

func (a *testConsumerApp) Config() *factory.Config {
	return a.cfg
}

func (a *testConsumerApp) Context() *nwdaf_context.NWDAFContext {
	return a.ctx
}

// TestConsumerContext tests Consumer.Context() method
func TestConsumerContext(t *testing.T) {
	app := newTestConsumerApp(&factory.Config{Configuration: &factory.Configuration{
		Backend: &factory.Backend{RequestTimeout: factory.NwdafBackendDefaultRequestTimeout},
	}})
	c, err := NewConsumer(app)
	if err != nil {
		t.Fatalf("NewConsumer failed: %v", err)
	}

	ctx := c.Context()
	if ctx == nil {
		t.Error("Context() returned nil")
	} else if ctx != app.ctx {
		t.Error("Context() should return the app-owned NWDAF context")
	}
}

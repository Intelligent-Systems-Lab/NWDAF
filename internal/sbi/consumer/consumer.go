// Package consumer provides client services for consuming external NF APIs
// Following free5gc consumer pattern for modular NF client management
package consumer

import (
	"context"
	"net/http"

	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/app"
)

var consumerLog = logger.ConsLog

type nwdaf interface {
	app.App
}

// Consumer aggregates all external NF service clients.
type Consumer struct {
	nwdaf

	nrfService *NrfService
	// client sends the requests of the internal API; it does not follow
	// redirects so that the backend sees the NF response as is.
	client *http.Client
}

// NewConsumer creates a new Consumer with all service clients initialized.
func NewConsumer(nwdaf nwdaf) (*Consumer, error) {
	timeout := nwdaf.Config().GetRequestTimeout()
	c := &Consumer{
		nwdaf:      nwdaf,
		nrfService: newNrfService(timeout),
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}

	consumerLog.Info("Consumer initialized")
	return c, nil
}

// Context returns the NWDAF context
func (c *Consumer) Context() *nwdaf_context.NWDAFContext {
	if c.nwdaf != nil {
		return c.nwdaf.Context()
	}
	return nwdaf_context.GetSelf()
}

func (c *Consumer) RegisterNFInstance(ctx context.Context) (RegistrationResult, error) {
	return c.nrfService.RegisterNFInstance(ctx, c.Context())
}

func (c *Consumer) DeregisterNFInstance(ctx context.Context) error {
	return c.nrfService.DeregisterNFInstance(ctx, c.Context())
}

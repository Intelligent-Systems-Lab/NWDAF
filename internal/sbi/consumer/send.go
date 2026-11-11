package consumer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
)

// Request is a request that Go sends to another NF for a backend
// (architecture section 9.2): the method, Content-Type and body go to URI as
// given.
type Request struct {
	Method      string
	URI         string
	ContentType string
	Body        []byte
}

// Response is the part of an NF response that Go passes back to the backend:
// the status, Content-Type, Location and body.
type Response struct {
	StatusCode  int
	ContentType string
	Location    string
	Body        []byte
}

// Send sends request and returns the NF response as is, without following
// redirects. An error means that no response arrived within
// backend.requestTimeout.
func (c *Consumer) Send(ctx context.Context, request Request) (*Response, error) {
	outbound, err := http.NewRequestWithContext(ctx, request.Method, request.URI, bytes.NewReader(request.Body))
	if err != nil {
		return nil, err
	}
	if request.ContentType != "" {
		outbound.Header.Set("Content-Type", request.ContentType)
	}
	response, err := c.client.Do(outbound)
	if err != nil {
		return nil, err
	}
	body, readErr := io.ReadAll(response.Body)
	if err = errors.Join(readErr, response.Body.Close()); err != nil {
		return nil, err
	}
	return &Response{
		StatusCode:  response.StatusCode,
		ContentType: response.Header.Get("Content-Type"),
		Location:    response.Header.Get("Location"),
		Body:        body,
	}, nil
}

// DeleteSMFSubscription deletes the subscription that Go shared at an SMF,
// at uri, once its last local reference is gone. A 2xx or 404 completes it
// (N7); any other result is only logged and not retried (architecture
// section 9.5).
func (c *Consumer) DeleteSMFSubscription(uri string) {
	response, err := c.Send(context.Background(), Request{Method: http.MethodDelete, URI: uri})
	switch {
	case err != nil:
		consumerLog.Warnf("DELETE %s got no response: %v", uri, err)
	case response.StatusCode == http.StatusNotFound || response.StatusCode/100 == 2:
		consumerLog.Infof("Deleted the SMF subscription %s (status %d)", uri, response.StatusCode)
	default:
		consumerLog.Warnf("DELETE %s answered %d; the subscription is forgotten", uri, response.StatusCode)
	}
}

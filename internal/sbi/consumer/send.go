package consumer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// Request is a request that Go sends to another NF for a backend
// (architecture section 9.2) or forwards to a backend (section 9.3): the
// method, Content-Type and body go to URI as given.
type Request struct {
	Method      string
	URI         string
	ContentType string
	Body        []byte
}

// Response is the part of a response that Go passes back: the status,
// Content-Type, Location and body.
type Response struct {
	StatusCode  int
	ContentType string
	Location    string
	Body        []byte
}

// Send sends request, to another NF or to a backend, and returns the
// response as is, without following redirects. An error means that no
// response arrived within timeout.
func Send(ctx context.Context, timeout time.Duration, request Request) (*Response, error) {
	outbound, err := http.NewRequestWithContext(ctx, request.Method, request.URI, bytes.NewReader(request.Body))
	if err != nil {
		return nil, err
	}
	if request.ContentType != "" {
		outbound.Header.Set("Content-Type", request.ContentType)
	}
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(outbound)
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
	response, err := Send(context.Background(), c.Config().GetRequestTimeout(),
		Request{Method: http.MethodDelete, URI: uri})
	switch {
	case err != nil:
		consumerLog.Warnf("DELETE %s got no response: %v", uri, err)
	case response.StatusCode == http.StatusNotFound || response.StatusCode/100 == 2:
		consumerLog.Infof("Deleted the SMF subscription %s (status %d)", uri, response.StatusCode)
	default:
		consumerLog.Warnf("DELETE %s answered %d; the subscription is forgotten", uri, response.StatusCode)
	}
}

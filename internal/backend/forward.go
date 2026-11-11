package backend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

// ForwardRequest is the part of a request that Go passes to a backend
// unchanged (architecture section 9.3). Path is appended to the role's
// endpoint and starts with "/".
type ForwardRequest struct {
	Method      string
	Path        string
	RawQuery    string
	ContentType string
	Body        []byte
}

// ForwardResponse is the part of a backend response that Go passes back.
type ForwardResponse struct {
	StatusCode  int
	ContentType string
	Location    string
	Body        []byte
}

// Forward sends request to the endpoint configured for role and returns the
// backend's response as is. It answers 501 when role is not configured, 503
// when the backend cannot be reached and 504 when the backend does not answer
// within backend.requestTimeout (D22-1).
func Forward(
	ctx context.Context,
	cfg *factory.Config,
	role factory.Role,
	request ForwardRequest,
) (*ForwardResponse, *models.ProblemDetails) {
	endpoint, configured := cfg.RoleEndpoint(role)
	if !configured {
		return nil, RoleNotConfiguredProblem(role)
	}
	target := endpoint + request.Path
	if request.RawQuery != "" {
		target += "?" + request.RawQuery
	}
	outbound, err := http.NewRequestWithContext(ctx, request.Method, target, bytes.NewReader(request.Body))
	if err != nil {
		return nil, unreachableProblem(role, err)
	}
	if request.ContentType != "" {
		outbound.Header.Set("Content-Type", request.ContentType)
	}

	client := &http.Client{
		Timeout: cfg.GetRequestTimeout(),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(outbound)
	if err != nil {
		return nil, transportProblem(role, err)
	}
	body, readErr := io.ReadAll(response.Body)
	if err = errors.Join(readErr, response.Body.Close()); err != nil {
		return nil, transportProblem(role, err)
	}
	return &ForwardResponse{
		StatusCode:  response.StatusCode,
		ContentType: response.Header.Get("Content-Type"),
		Location:    response.Header.Get("Location"),
		Body:        body,
	}, nil
}

// ForwardNotification posts a notification to uri, a callback that starts
// with the endpoint of a configured role followed by "/", and returns the
// backend's response as Forward does.
func ForwardNotification(
	ctx context.Context,
	cfg *factory.Config,
	uri, contentType string,
	body []byte,
) (*ForwardResponse, *models.ProblemDetails) {
	role, rest, found := callbackRole(cfg, uri)
	if !found {
		return nil, &models.ProblemDetails{
			Status: http.StatusNotFound,
			Title:  http.StatusText(http.StatusNotFound),
			Detail: uri + " " + notARoleCallback,
		}
	}
	path, query, _ := strings.Cut(rest, "?")
	return Forward(ctx, cfg, role, ForwardRequest{
		Method:      http.MethodPost,
		Path:        path,
		RawQuery:    query,
		ContentType: contentType,
		Body:        body,
	})
}

func transportProblem(role factory.Role, err error) *models.ProblemDetails {
	if timedOut(err) {
		return &models.ProblemDetails{
			Status: http.StatusGatewayTimeout,
			Title:  http.StatusText(http.StatusGatewayTimeout),
			Detail: fmt.Sprintf("the %s backend did not answer in time", role),
			Cause:  causeTimedOutRequest,
		}
	}
	return unreachableProblem(role, err)
}

// timedOut reports whether a request failed because no response arrived in
// time.
func timedOut(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func unreachableProblem(role factory.Role, err error) *models.ProblemDetails {
	return &models.ProblemDetails{
		Status: http.StatusServiceUnavailable,
		Title:  http.StatusText(http.StatusServiceUnavailable),
		Detail: fmt.Sprintf("the %s backend cannot be reached: %v", role, err),
	}
}

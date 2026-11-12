package backend

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

// Forward sends request to the endpoint configured for role, with
// request.URI being the path and query after the endpoint, and returns the
// backend's response as is (architecture section 9.3). It answers 501 when
// role is not configured, 503 when the backend cannot be reached and 504 when
// the backend does not answer within backend.requestTimeout (D22-1).
func Forward(
	ctx context.Context,
	cfg *factory.Config,
	role factory.Role,
	request consumer.Request,
) (*consumer.Response, *models.ProblemDetails) {
	endpoint, configured := cfg.RoleEndpoint(role)
	if !configured {
		return nil, RoleNotConfiguredProblem(role)
	}
	request.URI = endpoint + request.URI
	response, err := consumer.Send(ctx, cfg.GetRequestTimeout(), request)
	if err != nil {
		return nil, transportProblem(role, err)
	}
	return response, nil
}

// ForwardNotification posts a notification to request.URI, a callback that
// starts with the endpoint of a configured role followed by "/", and returns
// the backend's response as Forward does.
func ForwardNotification(
	ctx context.Context,
	cfg *factory.Config,
	request consumer.Request,
) (*consumer.Response, *models.ProblemDetails) {
	role, rest, found := callbackRole(cfg, request.URI)
	if !found {
		return nil, &models.ProblemDetails{
			Status: http.StatusNotFound,
			Title:  http.StatusText(http.StatusNotFound),
			Detail: request.URI + " " + notARoleCallback,
		}
	}
	request.URI = rest
	return Forward(ctx, cfg, role, request)
}

// WriteResponse writes response, from a backend or another NF, to c as is:
// its status, Location, Content-Type and body.
func WriteResponse(c *gin.Context, response *consumer.Response) {
	if response.Location != "" {
		c.Header("Location", response.Location)
	}
	if len(response.Body) == 0 {
		c.Status(response.StatusCode)
		return
	}
	c.Data(response.StatusCode, response.ContentType, response.Body)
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
	return &models.ProblemDetails{
		Status: http.StatusServiceUnavailable,
		Title:  http.StatusText(http.StatusServiceUnavailable),
		Detail: fmt.Sprintf("the %s backend cannot be reached: %v", role, err),
	}
}

// timedOut reports whether a request failed because no response arrived in
// time.
func timedOut(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

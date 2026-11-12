package processor

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

// ForwardCallback forwards a notification that arrives on a callback URI
// "{apiRoot}/nnwdaf-callback/v1/{role}/{apiName}{rest}" that Go wrote for a
// backend to "POST {endpoint of role}{rest}", without a lookup (architecture
// section 9.4). body is the notification as received. It answers 404 when
// role is not configured or Go writes no callback for apiName, and 400 when
// the notification does not conform to apiName.
func (p *Processor) ForwardCallback(c *gin.Context, body []byte) *models.ProblemDetails {
	role := factory.Role(c.Param("role"))
	apiName := c.Param("apiName")
	check, known := backend.CallbackNotificationCheck(apiName)
	if _, configured := p.config().RoleEndpoint(role); !configured || !known {
		return &models.ProblemDetails{
			Status: http.StatusNotFound,
			Title:  http.StatusText(http.StatusNotFound),
			Detail: "the path is not a callback of a configured role",
		}
	}
	if err := check(body); err != nil {
		return message.Problem(err)
	}
	prefix := factory.NwdafCallbackResURIPrefix + "/" + string(role) + "/" + apiName
	uri := strings.TrimPrefix(c.Request.URL.EscapedPath(), prefix)
	if c.Request.URL.RawQuery != "" {
		uri += "?" + c.Request.URL.RawQuery
	}
	return p.forward(c, role, consumer.Request{
		Method:      http.MethodPost,
		URI:         uri,
		ContentType: c.GetHeader("Content-Type"),
		Body:        body,
	}, backend.NoContent())
}

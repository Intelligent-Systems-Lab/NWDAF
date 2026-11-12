package processor

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
)

// DistributeUPFNotification posts a UPF notification on Go's UPF callback to
// every local reference of the subscription whose notifId is its
// correlationId, with correlationId replaced by the notifId of the reference
// and the rest as received (architecture section 9.5). A reference whose
// backend answers 404 is removed; other failures are only logged. It answers
// 204 once every reference is tried, 404 when no subscription has the
// correlationId, and 400 when the notification does not decode or lacks a
// required member. The UPF waits only a few seconds for the answer, so a
// reference is not posted on the UPF request's context: a slow backend or a
// UPF that stops waiting does not cancel the posts to the other references,
// each of which backend.requestTimeout still bounds.
func (p *Processor) DistributeUPFNotification(c *gin.Context, body []byte) *models.ProblemDetails {
	members, problem := message.Decode[map[string]json.RawMessage](body)
	var notification message.NotificationData
	if problem == nil {
		notification, problem = message.UPFNotification.Decode(body)
	}
	if problem != nil {
		return problem
	}
	references, found := p.smfSubscriptions.References(notification.CorrelationId)
	if !found {
		return &models.ProblemDetails{
			Status: http.StatusNotFound,
			Title:  http.StatusText(http.StatusNotFound),
			Detail: "no subscription has the correlationId",
		}
	}
	ctx := context.WithoutCancel(c.Request.Context())
	for _, reference := range references {
		notifID, err := json.Marshal(reference.NotifID)
		if err == nil {
			members["correlationId"] = notifID
			body, err = json.Marshal(members)
		}
		if err != nil {
			logger.ProcLog.Errorf("encode the UPF notification for %s: %v", reference.NotifURI, err)
			return openapi.ProblemDetailsSystemFailure(err.Error())
		}
		response, forwardProblem := backend.ForwardNotification(ctx, p.config(), consumer.Request{
			Method: http.MethodPost, URI: reference.NotifURI, ContentType: c.GetHeader("Content-Type"), Body: body,
		})
		switch {
		case forwardProblem != nil:
			logger.ProcLog.Warnf("UPF notification to %s: %s", reference.NotifURI, forwardProblem.Detail)
		case response.StatusCode == http.StatusNotFound:
			logger.ProcLog.Infof("%s answered 404; removing the local reference %s", reference.NotifURI, reference.ID)
			p.smfSubscriptions.Delete(reference.ID)
		case response.StatusCode/100 != 2:
			logger.ProcLog.Warnf("UPF notification to %s answered %d", reference.NotifURI, response.StatusCode)
		}
	}
	c.Status(http.StatusNoContent)
	return nil
}

package processor

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/openapi/models"
)

// DistributeUPFNotification posts a UPF notification on Go's UPF callback to
// every local reference of the subscription whose notifId is its
// correlationId, with correlationId replaced by the notifId of the reference
// and the rest as received (architecture section 9.5). A reference whose
// backend answers 404 is removed; other failures are only logged. It answers
// 204 once every reference is tried, 404 when no subscription has the
// correlationId, and 400 when the notification does not conform.
func (p *Processor) DistributeUPFNotification(c *gin.Context, body []byte) *models.ProblemDetails {
	if err := message.UPFNotification.Check(body); err != nil {
		return message.Problem(err)
	}
	var notification map[string]json.RawMessage
	var correlation struct {
		CorrelationID string `json:"correlationId"`
	}
	for _, target := range []any{&notification, &correlation} {
		if err := json.Unmarshal(body, target); err != nil {
			return message.Problem(err)
		}
	}
	references, found := p.smfSubscriptions.References(correlation.CorrelationID)
	if !found {
		return &models.ProblemDetails{
			Status: http.StatusNotFound,
			Title:  http.StatusText(http.StatusNotFound),
			Detail: "no subscription has the correlationId",
		}
	}
	for _, reference := range references {
		notifID, err := json.Marshal(reference.NotifID)
		if err == nil {
			notification["correlationId"] = notifID
			body, err = json.Marshal(notification)
		}
		if err != nil {
			logger.ProcLog.Errorf("encode the UPF notification for %s: %v", reference.NotifURI, err)
			continue
		}
		response, problem := backend.ForwardNotification(c.Request.Context(), p.config(), consumer.Request{
			Method: http.MethodPost, URI: reference.NotifURI, ContentType: c.GetHeader("Content-Type"), Body: body,
		})
		switch {
		case problem != nil:
			logger.ProcLog.Warnf("UPF notification to %s: %s", reference.NotifURI, problem.Detail)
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

package backend

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

const (
	smfSubscriptionsPath = "/nsmf-event-exposure/v1/subscriptions"
	// UPFNotificationPath is the callback on the SBI where UPFs send the
	// notifications of the subscriptions that Go shares at SMFs.
	UPFNotificationPath = factory.NwdafCallbackResURIPrefix + "/upf-event-exposure"
)

// HandleCreateSMFSubscription serves POST /nsmf-event-exposure/v1/subscriptions:
// Go is the producer of a local reference and shares one subscription at the
// SMF in X-NWDAF-Target-Api-Root among the references with the same match
// key (architecture section 9.5).
func (s *Server) HandleCreateSMFSubscription(c *gin.Context) {
	apiRoot, problem := s.targetAPIRoot(c, false)
	var request nwdaf_context.SMFReferenceRequest
	if problem == nil {
		request, problem = s.smfReferenceRequest(c)
	}
	if _, _, found := callbackRole(s.cfg, request.NotifURI); problem == nil && !found {
		problem = invalidRequest(causeMandatoryIEIncorrect, "/notifUri", notARoleCallback)
	}
	if problem != nil {
		writeGoProblem(c, problem)
		return
	}
	var (
		smfRequest  consumer.Request
		smfResponse *consumer.Response
		smfErr      error
	)
	reference, created := s.smfSubscriptions.Create(apiRoot, request, func(notifID string) (string, bool) {
		smfRequest = consumer.Request{
			Method:      http.MethodPost,
			URI:         apiRoot + smfSubscriptionsPath,
			ContentType: jsonMediaType,
			Body:        s.smfSubscription(request.Members, notifID),
		}
		smfResponse, smfErr = consumer.Send(c.Request.Context(), s.cfg.GetRequestTimeout(), smfRequest)
		if smfErr != nil || smfResponse.StatusCode != http.StatusCreated || smfResponse.Location == "" {
			return "", false
		}
		return smfResponse.Location, true
	})
	if !created {
		writeNFResponse(c, smfRequest, smfResponse, smfErr, Created(message.EventExposure.Check))
		return
	}
	c.Header("Location", factory.NwdafSbiDefaultScheme+"://"+c.Request.Host+smfSubscriptionsPath+"/"+reference.ID)
	writeSMFReference(c, http.StatusCreated, request.Members, reference.ID)
}

// HandleRenewSMFSubscription serves PUT .../subscriptions/{subId}: it sets a
// new expiry when every other member is the one the reference was created
// with.
func (s *Server) HandleRenewSMFSubscription(c *gin.Context) {
	id := c.Param("id")
	request, problem := s.smfReferenceRequest(c)
	if problem != nil {
		writeGoProblem(c, problem)
		return
	}
	differing, found := s.smfSubscriptions.Renew(id, request)
	if !found {
		writeGoProblem(c, &models.ProblemDetails{Status: http.StatusNotFound})
		return
	}
	if len(differing) > 0 {
		problem = &models.ProblemDetails{
			Status: http.StatusBadRequest,
			Cause:  causeMandatoryIEIncorrect,
			Detail: "a renewal changes only the expiry",
		}
		for _, name := range differing {
			problem.InvalidParams = append(problem.InvalidParams, models.InvalidParam{
				Param: "/" + name, Reason: "differs from the subscription as created",
			})
		}
		writeGoProblem(c, problem)
		return
	}
	writeSMFReference(c, http.StatusOK, request.Members, id)
}

// HandleDeleteSMFSubscription serves DELETE .../subscriptions/{subId}.
func (s *Server) HandleDeleteSMFSubscription(c *gin.Context) {
	if !s.smfSubscriptions.Delete(c.Param("id")) {
		writeGoProblem(c, &models.ProblemDetails{Status: http.StatusNotFound})
		return
	}
	c.Header(ResponseSourceHeader, ResponseSourceGo)
	c.Status(http.StatusNoContent)
}

// smfReferenceRequest reads an NsmfEventExposure whose expiry is present and
// later than now.
func (s *Server) smfReferenceRequest(c *gin.Context) (nwdaf_context.SMFReferenceRequest, *models.ProblemDetails) {
	var request nwdaf_context.SMFReferenceRequest
	body, problem := s.requestBody(c, jsonMediaType, message.EventExposure.Check, nil)
	if problem != nil {
		return request, problem
	}
	var values struct {
		NotifURI string `json:"notifUri"`
		NotifID  string `json:"notifId"`
		Expiry   string `json:"expiry"`
	}
	for _, target := range []any{&request.Members, &values} {
		if err := json.Unmarshal(body, target); err != nil {
			return request, invalidRequest(message.CauseInvalidMsgFormat, "", err.Error())
		}
	}
	if values.Expiry == "" {
		return request, invalidRequest(message.CauseMandatoryIEMissing, "/expiry", invalidParamReasonNotFound)
	}
	// The schema asserts the date-time format of expiry.
	expiry, err := time.Parse(time.RFC3339, values.Expiry)
	if err != nil || !expiry.After(time.Now()) {
		return request, invalidRequest(causeMandatoryIEIncorrect, "/expiry", "is not later than now")
	}
	request.NotifURI, request.NotifID, request.Expiry = values.NotifURI, values.NotifID, expiry
	return request, nil
}

// smfSubscription is the subscription that Go creates at the SMF for the
// members of a local reference: notifUri is Go's UPF callback, notifId is
// notifID, and there is no expiry or subId.
func (s *Server) smfSubscription(members map[string]json.RawMessage, notifID string) []byte {
	subscription := make(map[string]any, len(members))
	for name, value := range members {
		subscription[name] = value
	}
	subscription["notifUri"] = s.cfg.GetSbiUri() + UPFNotificationPath
	subscription["notifId"] = notifID
	delete(subscription, "expiry")
	delete(subscription, "subId")
	return encode(subscription)
}

// writeSMFReference answers status with the representation of the local
// reference id: the members the backend sent and the subId.
func writeSMFReference(c *gin.Context, status int, members map[string]json.RawMessage, id string) {
	representation := make(map[string]any, len(members)+1)
	for name, value := range members {
		representation[name] = value
	}
	representation["subId"] = id
	c.Header(ResponseSourceHeader, ResponseSourceGo)
	c.Data(status, jsonMediaType, encode(representation))
}

// encode encodes members whose values are JSON values or strings.
func encode(members map[string]any) []byte {
	encoded, err := json.Marshal(members)
	if err != nil {
		// Decoded JSON values and strings always encode.
		return nil
	}
	return encoded
}

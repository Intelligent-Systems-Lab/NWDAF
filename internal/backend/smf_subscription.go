package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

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
		request, problem = smfReferenceRequest(c)
	}
	if _, _, found := callbackRole(s.cfg, request.NotifURI); problem == nil && !found {
		problem = invalidRequest(causeMandatoryIEIncorrect, "/notifUri", notARoleCallback)
	}
	notifID := uuid.New().String()
	var key string
	var body []byte
	if problem == nil {
		key, body, problem = s.smfSubscription(apiRoot, request.Members, notifID)
	}
	if problem != nil {
		writeGoProblem(c, problem)
		return
	}
	smfRequest := consumer.Request{
		Method: http.MethodPost, URI: apiRoot + smfSubscriptionsPath, ContentType: jsonMediaType, Body: body,
	}
	var (
		smfResponse *consumer.Response
		smfErr      error
	)
	// A backend that stops waiting does not cancel the subscription at the SMF,
	// which would otherwise be left there without a reference.
	ctx := context.WithoutCancel(c.Request.Context())
	reference, created := s.smfSubscriptions.Create(key, request, notifID, func() (string, bool) {
		smfResponse, smfErr = consumer.Send(ctx, s.cfg.GetRequestTimeout(), smfRequest)
		if smfErr != nil || smfResponse.StatusCode != http.StatusCreated || smfResponse.Location == "" {
			return "", false
		}
		// A relative Location is resolved against the request URI (RFC 9110
		// section 10.2.2), so that the later DELETE has an absolute URI.
		location, err := resolveLocation(smfRequest.URI, smfResponse.Location)
		if err != nil {
			return "", false
		}
		return location, true
	})
	if !created {
		writeNFResponse(c, smfRequest, smfResponse, smfErr, message.EventExposure.DecodeResponse)
		return
	}
	c.Header("Location", factory.NwdafSbiDefaultScheme+"://"+c.Request.Host+smfSubscriptionsPath+"/"+reference.ID)
	writeSMFReference(c, http.StatusCreated, request.Members, reference.ID)
}

func resolveLocation(requestURI, location string) (string, error) {
	base, err := url.Parse(requestURI)
	if err != nil {
		return "", err
	}
	reference, err := url.Parse(location)
	if err != nil {
		return "", err
	}
	return base.ResolveReference(reference).String(), nil
}

// HandleRenewSMFSubscription serves PUT .../subscriptions/{subId}: it sets a
// new expiry when every other member is the one the reference was created
// with.
func (s *Server) HandleRenewSMFSubscription(c *gin.Context) {
	id := c.Param("id")
	request, problem := smfReferenceRequest(c)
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
// later than now. Its members are kept as decoded, so that the subscription
// at the SMF and the answers carry the members Go does not know.
func smfReferenceRequest(c *gin.Context) (nwdaf_context.SMFReferenceRequest, *models.ProblemDetails) {
	var request nwdaf_context.SMFReferenceRequest
	var subscription models.NsmfEventExposure
	body, problem := readBody(c, jsonMediaType)
	if problem == nil {
		request.Members, problem = message.Decode[map[string]any](body)
	}
	if problem == nil {
		subscription, problem = message.EventExposure.Decode(body)
	}
	if problem != nil {
		return request, problem
	}
	if subscription.Expiry == nil {
		return request, invalidRequest(message.CauseMandatoryIEMissing, "/expiry", invalidParamReasonNotFound)
	}
	if !subscription.Expiry.After(time.Now()) {
		return request, invalidRequest(causeMandatoryIEIncorrect, "/expiry", "is not later than now")
	}
	request.NotifURI, request.NotifID, request.Expiry = subscription.NotifUri, subscription.NotifId, *subscription.Expiry
	return request, nil
}

// smfSubscription is the match key of a reference with members at the SMF of
// apiRoot, and the subscription that Go creates there when no subscription
// has the key: notifUri is Go's UPF callback, notifId is notifID, and there
// is no expiry or subId.
func (s *Server) smfSubscription(
	apiRoot string,
	members map[string]any,
	notifID string,
) (string, []byte, *models.ProblemDetails) {
	key, err := nwdaf_context.SMFMatchKey(apiRoot, members)
	if err != nil {
		return "", nil, systemFailure(err)
	}
	subscription := make(map[string]any, len(members))
	for name, value := range members {
		subscription[name] = value
	}
	subscription["notifUri"] = s.cfg.GetSbiUri() + UPFNotificationPath
	subscription["notifId"] = notifID
	delete(subscription, "expiry")
	delete(subscription, "subId")
	body, err := json.Marshal(subscription)
	return key, body, systemFailure(err)
}

// writeSMFReference answers status with the representation of the local
// reference id: the members the backend sent and the subId.
func writeSMFReference(c *gin.Context, status int, members map[string]any, id string) {
	representation := make(map[string]any, len(members)+1)
	for name, value := range members {
		representation[name] = value
	}
	representation["subId"] = id
	body, err := json.Marshal(representation)
	if err != nil {
		writeGoProblem(c, systemFailure(err))
		return
	}
	c.Header(ResponseSourceHeader, ResponseSourceGo)
	c.Data(status, jsonMediaType, body)
}

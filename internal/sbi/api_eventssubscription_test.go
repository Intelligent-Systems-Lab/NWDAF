package sbi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"

	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/openapi/models"
)

func TestHandleCreateSubscription_RejectsUnsupportedContentType(t *testing.T) {
	server := newHandlerTestServer(t, nil)
	c, recorder := newJSONRequestContext(
		http.MethodPost,
		"/nnwdaf-eventssubscription/v1/subscriptions",
		[]byte(`{"notificationURI":"http://consumer.example/callback"}`),
	)
	c.Request.Header.Set("Content-Type", "text/plain")

	server.HandleCreateSubscription(c)

	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnsupportedMediaType)
	}
	problem := decodeProblemDetailsResponse(t, recorder)
	if problem.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("ProblemDetails status = %d", problem.Status)
	}
}

func TestHandleCreateSubscription_RejectsMissingContentType(t *testing.T) {
	server := newHandlerTestServer(t, nil)
	c, recorder := newJSONRequestContext(
		http.MethodPost,
		"/nnwdaf-eventssubscription/v1/subscriptions",
		[]byte(`{"notificationURI":"http://consumer.example/callback"}`),
	)
	c.Request.Header.Del("Content-Type")

	server.HandleCreateSubscription(c)

	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnsupportedMediaType)
	}
}

func TestHandleCreateSubscription_RejectsOversizedBody(t *testing.T) {
	server := newHandlerTestServer(t, nil)
	body := []byte(`{"notificationURI":"http://consumer.example/callback","eventSubscriptions":[]}`)
	body = append(body, []byte(strings.Repeat("x", maxBodyBytes))...)
	c, recorder := newJSONRequestContext(
		http.MethodPost,
		"/nnwdaf-eventssubscription/v1/subscriptions",
		body,
	)

	server.HandleCreateSubscription(c)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusRequestEntityTooLarge)
	}
	problem := decodeProblemDetailsResponse(t, recorder)
	if problem.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("ProblemDetails status = %d", problem.Status)
	}
}

// The Events handlers forward the body as received under their operation and
// write the problem the processor returns.
func TestEventsSubscriptionHandlersForwardTheirOperation(t *testing.T) {
	body := `{"notificationURI":"http://consumer.example/callback",` +
		`"eventSubscriptions":[{"event":"UE_COMMUNICATION","tgtUe":{"supis":["imsi-466920000000001"]}}],` +
		`"evtReq":{"notifMethod":"PERIODIC","repPeriod":1},"supportedFeatures":"0","futureField":1}`
	tests := []struct {
		name      string
		method    string
		body      string
		handle    func(*Server, *gin.Context)
		operation processor.Operation
		problem   *models.ProblemDetails
	}{
		{"subscribe", http.MethodPost, body, (*Server).HandleCreateSubscription, processor.EventsSubscribe, nil},
		{"update", http.MethodPut, body, (*Server).HandleUpdateSubscription, processor.EventsUpdate, nil},
		{"unsubscribe", http.MethodDelete, "", (*Server).HandleDeleteSubscription, processor.EventsUnsubscribe, nil},
		{
			"unsubscribe without AnLF", http.MethodDelete, "", (*Server).HandleDeleteSubscription,
			processor.EventsUnsubscribe, &models.ProblemDetails{Status: http.StatusNotImplemented},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockProcessor := NewMockprocessorAPI(ctrl)
			var forwarded []byte
			mockProcessor.EXPECT().ForwardOperation(gomock.Any(), test.operation, gomock.Any()).
				DoAndReturn(func(c *gin.Context, _ processor.Operation, body []byte) *models.ProblemDetails {
					forwarded = body
					if test.problem == nil {
						c.Status(http.StatusNoContent)
					}
					return test.problem
				})
			server := newHandlerTestServer(t, mockProcessor)
			c, recorder := newJSONRequestContext(test.method,
				"/nnwdaf-eventssubscription/v1/subscriptions/sub-123", []byte(test.body))
			test.handle(server, c)
			c.Writer.WriteHeaderNow()
			if string(forwarded) != test.body {
				t.Fatalf("forwarded body = %s", forwarded)
			}
			if test.problem != nil && (recorder.Code != int(test.problem.Status) ||
				recorder.Header().Get("Content-Type") != util.ProblemJSONContentType) {
				t.Fatalf("status = %d Content-Type = %q", recorder.Code, recorder.Header().Get("Content-Type"))
			}
		})
	}
}

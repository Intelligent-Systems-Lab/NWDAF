package anlf

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/sbi/notifier"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/openapi/models"
)

type standardContractProcessorStub struct {
	notificationErr error
	notifications   []models.NnwdafEventsSubscriptionNotification
	rawNotification []byte
}

func (p *standardContractProcessorStub) HandleEventsSubscriptionNotification(
	notifications []models.NnwdafEventsSubscriptionNotification,
	rawBody []byte,
) error {
	p.notifications = notifications
	p.rawNotification = rawBody
	return p.notificationErr
}

func TestEventsSubscriptionNotificationHTTPContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	validBody := `[{"subscriptionId":"sub-a","notifCorrId":"corr-a",` +
		`"eventNotifications":[{"event":"UE_COMMUNICATION"}]}]`
	tests := []struct {
		name         string
		contentType  string
		body         string
		error        error
		wantStatus   int
		wantLocation string
	}{
		{
			name: "JSON media parameters", contentType: "application/json; charset=utf-8",
			body: validBody, wantStatus: http.StatusNoContent,
		},
		{name: "missing media type", body: validBody, wantStatus: http.StatusUnsupportedMediaType},
		{
			name: "unsupported media type", contentType: "text/plain",
			body: validBody, wantStatus: http.StatusUnsupportedMediaType,
		},
		{name: "malformed JSON", contentType: "application/json", body: `{`, wantStatus: http.StatusBadRequest},
		{
			name:        "oversized body",
			contentType: "application/json",
			body:        strings.Repeat(" ", maxEventsSubscriptionNotificationBodyBytes+1),
			wantStatus:  http.StatusRequestEntityTooLarge,
		},
		{
			name:        "redirect response",
			contentType: "application/json",
			body:        validBody,
			error: &notifier.CallbackDeliveryError{
				StatusCode: http.StatusTemporaryRedirect,
				Location:   "http://consumer.example/redirected",
			},
			wantStatus:   http.StatusTemporaryRedirect,
			wantLocation: "http://consumer.example/redirected",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Request = httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				"/",
				strings.NewReader(test.body),
			)
			if test.contentType != "" {
				context.Request.Header.Set("Content-Type", test.contentType)
			}
			processor := &standardContractProcessorStub{notificationErr: test.error}
			(&Server{processor: processor}).HandleEventsSubscriptionNotification(context)
			context.Writer.WriteHeaderNow()
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if recorder.Header().Get("Location") != test.wantLocation {
				t.Fatalf("Location = %q, want %q", recorder.Header().Get("Location"), test.wantLocation)
			}
			if test.wantStatus >= http.StatusBadRequest &&
				recorder.Header().Get("Content-Type") != util.ProblemJSONContentType {
				t.Fatalf("Content-Type = %q", recorder.Header().Get("Content-Type"))
			}
		})
	}
}

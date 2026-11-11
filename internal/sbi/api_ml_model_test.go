package sbi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/openapi/models"
)

// apiMLModelProcessorStub records the operation and body a handler forwards.
type apiMLModelProcessorStub struct {
	called    bool
	operation processor.Operation
	body      []byte
	problem   *models.ProblemDetails
}

func (s *apiMLModelProcessorStub) ForwardOperation(
	_ *gin.Context, operation processor.Operation, body []byte,
) *models.ProblemDetails {
	s.called, s.operation, s.body = true, operation, append([]byte(nil), body...)
	return s.problem
}

func (*apiMLModelProcessorStub) ForwardCallback(*gin.Context, []byte) *models.ProblemDetails {
	return nil
}

func (*apiMLModelProcessorStub) DistributeUPFNotification(*gin.Context, []byte) *models.ProblemDetails {
	return nil
}

func TestMLModelRouteMatricesMatchRelease18Methods(t *testing.T) {
	t.Parallel()

	server := &Server{}
	assertRoutes := func(routes []Route, expected map[string]string) {
		t.Helper()
		if len(routes) != len(expected) {
			t.Fatalf("route count = %d, want %d", len(routes), len(expected))
		}
		for _, route := range routes {
			key := route.Method + " " + route.Pattern
			if _, found := expected[key]; !found {
				t.Fatalf("unexpected route %s", key)
			}
			delete(expected, key)
		}
	}
	assertRoutes(server.getMLModelProvisionRoutes(), map[string]string{
		"POST /subscriptions":                   "create",
		"PUT /subscriptions/:subscriptionId":    "replace",
		"DELETE /subscriptions/:subscriptionId": "delete",
	})
	assertRoutes(server.getMLModelMonitorRoutes(), map[string]string{
		"POST /registrations":                   "create registration",
		"DELETE /registrations/:registrationId": "delete registration",
		"POST /subscriptions":                   "create subscription",
		"PUT /subscriptions/:subscriptionId":    "replace subscription",
		"DELETE /subscriptions/:subscriptionId": "delete subscription",
	})
}

const (
	apiProvisionBody = `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
		`"notifUri":"http://consumer.example/callback","suppFeats":"0","futureField":{"release":18}}`
	apiProvisionUpdateBody = `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
		`"notifUri":"http://consumer.example/callback"}`
	apiRegistrationBody = `{"modelId":7,"consumerId":"44444444-4444-4444-8444-444444444444"}`
	apiMonitorBody      = `{"modelIds":[1],"notificationUri":"http://consumer.example/callback",` +
		`"notifCorrId":"corr-1"}`
)

// Each handler forwards the request body as received under its operation;
// the operation decides the role (processor tests cover the role mapping).
func TestMLModelHandlersForwardTheirOperation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name      string
		method    string
		body      string
		mediaType string
		handle    func(*Server, *gin.Context)
		want      processor.Operation
	}{
		{
			"provision create", http.MethodPost, apiProvisionBody, "application/json",
			(*Server).HandleCreateMLModelProvision, processor.ProvisionSubscribe,
		},
		{
			"provision replace", http.MethodPut, apiProvisionBody, "application/json",
			(*Server).HandleReplaceMLModelProvision, processor.ProvisionUpdate,
		},
		{
			"provision delete", http.MethodDelete, "", "",
			(*Server).HandleDeleteMLModelProvision, processor.ProvisionUnsubscribe,
		},
		{
			"monitor register", http.MethodPost, apiRegistrationBody, "application/json",
			(*Server).HandleCreateMLModelMonitorRegistration, processor.MonitorRegister,
		},
		{
			"monitor deregister", http.MethodDelete, "", "",
			(*Server).HandleDeleteMLModelMonitorRegistration, processor.MonitorDeregister,
		},
		{
			"monitor subscribe", http.MethodPost, apiMonitorBody, "application/json; charset=utf-8",
			(*Server).HandleCreateMLModelMonitorSubscription, processor.MonitorSubscribe,
		},
		{
			"monitor replace", http.MethodPut, apiMonitorBody, "application/json",
			(*Server).HandleReplaceMLModelMonitorSubscription, processor.MonitorUpdate,
		},
		{
			"monitor unsubscribe", http.MethodDelete, "", "",
			(*Server).HandleDeleteMLModelMonitorSubscription, processor.MonitorUnsubscribe,
		},
		{
			"training create", http.MethodPost, apiCandidateTrainingBody(), "application/json",
			(*Server).HandleCreateMLModelTraining, processor.TrainingSubscribe,
		},
		{
			"training replace", http.MethodPut, apiCandidateTrainingBody(), "application/json",
			(*Server).HandleReplaceMLModelTraining, processor.TrainingUpdate,
		},
		{
			"training patch", http.MethodPatch, `{"flTopology":{"policy":{}}}`, "application/merge-patch+json",
			(*Server).HandlePatchMLModelTraining, processor.TrainingModify,
		},
		{
			"training delete", http.MethodDelete, "", "",
			(*Server).HandleDeleteMLModelTraining, processor.TrainingUnsubscribe,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := &apiMLModelProcessorStub{}
			recorder := httptest.NewRecorder()
			ginContext, _ := gin.CreateTestContext(recorder)
			ginContext.Request = httptest.NewRequestWithContext(
				t.Context(), test.method, "/subscriptions/sub-1", strings.NewReader(test.body),
			)
			if test.mediaType != "" {
				ginContext.Request.Header.Set("Content-Type", test.mediaType)
			}
			test.handle(&Server{processor: stub}, ginContext)
			if !stub.called || stub.operation != test.want || string(stub.body) != test.body {
				t.Fatalf("forwarded=%v operation=%d body=%s; response %d %s",
					stub.called, stub.operation, stub.body, recorder.Code, recorder.Body)
			}
		})
	}
}

func TestMLModelHandlersValidateMediaTypeSizeAndMandatoryFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	valid := `{"modelIds":[1],"notificationUri":"http://consumer.example/callback","notifCorrId":"corr-1"}`
	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{name: "missing media type", body: valid, wantStatus: http.StatusUnsupportedMediaType},
		{name: "wrong media type", contentType: "text/plain", body: valid, wantStatus: http.StatusUnsupportedMediaType},
		{name: "malformed JSON", contentType: "application/json", body: `{`, wantStatus: http.StatusBadRequest},
		{
			name: "missing mandatory field", contentType: "application/json",
			body:       `{"modelIds":[1],"notificationUri":"http://consumer.example/callback"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "oversized", contentType: "application/json",
			body:       strings.Repeat(" ", maxBodyBytes+1),
			wantStatus: http.StatusRequestEntityTooLarge,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ginContext, _ := gin.CreateTestContext(recorder)
			ginContext.Request = httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost, "/subscriptions", strings.NewReader(test.body),
			)
			if test.contentType != "" {
				ginContext.Request.Header.Set("Content-Type", test.contentType)
			}
			stub := &apiMLModelProcessorStub{}
			(&Server{processor: stub}).HandleCreateMLModelMonitorSubscription(ginContext)
			ginContext.Writer.WriteHeaderNow()
			if recorder.Code != test.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if recorder.Header().Get("Content-Type") != util.ProblemJSONContentType || stub.called {
				t.Fatalf("Content-Type=%q forwarded=%v", recorder.Header().Get("Content-Type"), stub.called)
			}
		})
	}
}

func TestMLModelHandlerWritesProcessorProblemDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &apiMLModelProcessorStub{problem: &models.ProblemDetails{
		Status: http.StatusNotImplemented,
		Title:  http.StatusText(http.StatusNotImplemented),
	}}
	recorder := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(recorder)
	ginContext.Request = httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/registrations/reg-1", nil)
	(&Server{processor: stub}).HandleDeleteMLModelMonitorRegistration(ginContext)
	if recorder.Code != http.StatusNotImplemented ||
		recorder.Header().Get("Content-Type") != util.ProblemJSONContentType {
		t.Fatalf("status=%d Content-Type=%q", recorder.Code, recorder.Header().Get("Content-Type"))
	}
}

package processor

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

type testApp struct {
	cfg *factory.Config
}

func (*testApp) SetLogEnable(bool)         {}
func (*testApp) SetLogLevel(string)        {}
func (*testApp) SetReportCaller(bool)      {}
func (*testApp) Start()                    {}
func (*testApp) Terminate()                {}
func (a *testApp) Config() *factory.Config { return a.cfg }
func (*testApp) Context() *nwdaf_context.NWDAFContext {
	return nwdaf_context.GetSelf()
}

// backendRecorder is a role backend that records the request it receives and
// answers with a fixed response.
type backendRecorder struct {
	server      *httptest.Server
	method      string
	path        string
	query       string
	contentType string
	body        []byte
}

type backendAnswer struct {
	status      int
	contentType string
	location    string
	body        string
}

func newBackendRecorder(t *testing.T, answer backendAnswer) *backendRecorder {
	t.Helper()
	recorder := &backendRecorder{}
	recorder.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		recorder.method, recorder.path, recorder.query = r.Method, r.URL.Path, r.URL.RawQuery
		recorder.contentType = r.Header.Get("Content-Type")
		if recorder.body, err = io.ReadAll(r.Body); err != nil {
			t.Errorf("read forwarded body: %v", err)
		}
		if answer.contentType != "" {
			w.Header().Set("Content-Type", answer.contentType)
		}
		if answer.location != "" {
			w.Header().Set("Location", answer.location)
		}
		w.WriteHeader(answer.status)
		if _, err = w.Write([]byte(answer.body)); err != nil {
			t.Errorf("write backend answer: %v", err)
		}
	}))
	t.Cleanup(recorder.server.Close)
	return recorder
}

func forwardTestProcessor(anlfEndpoint, mtlfEndpoint string) *Processor {
	backendConfig := &factory.Backend{BindingIPv4: "127.0.0.1", Port: 8090, RequestTimeout: 1}
	if anlfEndpoint != "" {
		backendConfig.Anlf = &factory.RoleEndpoint{Endpoint: anlfEndpoint}
	}
	if mtlfEndpoint != "" {
		backendConfig.Mtlf = &factory.RoleEndpoint{Endpoint: mtlfEndpoint}
	}
	cfg := &factory.Config{Configuration: &factory.Configuration{
		Sbi:     &factory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.1", BindingIPv4: "127.0.0.1", Port: 8080},
		Backend: backendConfig,
	}}
	return NewProcessor(&testApp{cfg: cfg}, nil)
}

func forwardRequest(
	t *testing.T,
	processor *Processor,
	operation Operation,
	method, target, contentType, body string,
) (*httptest.ResponseRecorder, *models.ProblemDetails) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(t.Context(), method, target, bytes.NewBufferString(body))
	if contentType != "" {
		c.Request.Header.Set("Content-Type", contentType)
	}
	c.Request.Header.Set("Authorization", "Bearer consumer-token")
	problem := processor.ForwardOperation(c, operation, []byte(body))
	c.Writer.WriteHeaderNow()
	return recorder, problem
}

const (
	systemFailure           = "SYSTEM_FAILURE"
	jsonType                = "application/json"
	monitorRegistrationBody = `{"modelId":7,"consumerId":"44444444-4444-4444-8444-444444444444",` +
		`"futureField":{"kept":true}}`
	monitorSubscriptionBody = `{"modelIds":[7],"notificationUri":"http://consumer.example/accuracy",` +
		`"notifCorrId":"corr-1","futureField":{"kept":true}}`
)

// Monitor Register is provided by MTLF and Monitor Subscribe by AnLF; each
// request reaches only its role's endpoint with its method, path, query,
// Content-Type and body unchanged, and the response comes back unchanged.
func TestForwardOperationRoutesEachOperationToItsRole(t *testing.T) {
	cases := []struct {
		name      string
		operation Operation
		target    string
		body      string
		toMTLF    bool
		location  string
	}{
		{
			name: "Monitor Register to MTLF", operation: MonitorRegister, toMTLF: true,
			target:   "/nnwdaf-mlmodelmonitor/v1/registrations?trace=1",
			body:     monitorRegistrationBody,
			location: "http://127.0.0.1:8080/nnwdaf-mlmodelmonitor/v1/registrations/backend-generated-id",
		},
		{
			name: "Monitor Subscribe to AnLF", operation: MonitorSubscribe,
			target:   "/nnwdaf-mlmodelmonitor/v1/subscriptions?trace=1",
			body:     monitorSubscriptionBody,
			location: "http://127.0.0.1:8080/nnwdaf-mlmodelmonitor/v1/subscriptions/backend-generated-id",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := backendAnswer{
				status: http.StatusCreated, contentType: jsonType, location: tc.location, body: tc.body,
			}
			anlf, mtlf := newBackendRecorder(t, answer), newBackendRecorder(t, answer)
			processor := forwardTestProcessor(anlf.server.URL, mtlf.server.URL+"/mtlf")
			response, problem := forwardRequest(t, processor, tc.operation, http.MethodPost, tc.target,
				jsonType, tc.body)
			if problem != nil {
				t.Fatalf("ForwardOperation() problem = %+v", problem)
			}
			reached, idle, prefix := anlf, mtlf, ""
			if tc.toMTLF {
				reached, idle, prefix = mtlf, anlf, "/mtlf"
			}
			if idle.method != "" {
				t.Fatalf("the other role received %s %s", idle.method, idle.path)
			}
			wantPath, wantQuery := prefix+tc.target[:len(tc.target)-len("?trace=1")], "trace=1"
			if reached.method != http.MethodPost || reached.path != wantPath || reached.query != wantQuery ||
				reached.contentType != jsonType || string(reached.body) != tc.body {
				t.Fatalf("backend received %s %s?%s %q %s", reached.method, reached.path, reached.query,
					reached.contentType, reached.body)
			}
			if response.Code != http.StatusCreated || response.Header().Get("Location") != tc.location ||
				response.Header().Get("Content-Type") != jsonType || response.Body.String() != tc.body {
				t.Fatalf("response = %d %v %s", response.Code, response.Header(), response.Body)
			}
		})
	}
}

func TestForwardOperationAnswersSystemFailureForNonconformingResponse(t *testing.T) {
	location := "http://127.0.0.1:8080/nnwdaf-mlmodelmonitor/v1/registrations/1"
	cases := []struct {
		name   string
		answer backendAnswer
	}{
		{"201 without Location", backendAnswer{
			status: http.StatusCreated, contentType: jsonType, body: monitorRegistrationBody,
		}},
		{"status not declared for the operation", backendAnswer{
			status: http.StatusOK, contentType: jsonType, location: location, body: monitorRegistrationBody,
		}},
		{"body that is not the operation's type", backendAnswer{
			status: http.StatusCreated, contentType: jsonType, location: location, body: `{"modelId":-1}`,
		}},
		{"body that is not JSON", backendAnswer{
			status: http.StatusCreated, contentType: "text/plain", location: location, body: monitorRegistrationBody,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mtlf := newBackendRecorder(t, tc.answer)
			processor := forwardTestProcessor("", mtlf.server.URL)
			response, problem := forwardRequest(t, processor, MonitorRegister, http.MethodPost,
				"/nnwdaf-mlmodelmonitor/v1/registrations", jsonType, monitorRegistrationBody)
			if problem == nil || problem.Status != http.StatusInternalServerError || problem.Cause != "SYSTEM_FAILURE" {
				t.Fatalf("ForwardOperation() problem = %+v", problem)
			}
			if response.Header().Get("Location") != "" || response.Body.Len() != 0 {
				t.Fatalf("nonconforming response was written: %v %s", response.Header(), response.Body)
			}
		})
	}
}

// Error statuses fall under the default response and come back as they are.
func TestForwardOperationReturnsBackendErrorsUnchanged(t *testing.T) {
	problemBody := `{"status":403,"cause":"UNSPECIFIED_NF_FAILURE","futureField":1}`
	mtlf := newBackendRecorder(t, backendAnswer{
		status: http.StatusForbidden, contentType: "application/problem+json", body: problemBody,
	})
	processor := forwardTestProcessor("", mtlf.server.URL)
	response, problem := forwardRequest(t, processor, TrainingUnsubscribe, http.MethodDelete,
		"/nnwdaf-mlmodeltraining/v1/subscriptions/backend-generated-id", "", "")
	if problem != nil {
		t.Fatalf("ForwardOperation() problem = %+v", problem)
	}
	if mtlf.method != http.MethodDelete || mtlf.path != "/nnwdaf-mlmodeltraining/v1/subscriptions/backend-generated-id" {
		t.Fatalf("backend received %s %s", mtlf.method, mtlf.path)
	}
	if response.Code != http.StatusForbidden || response.Body.String() != problemBody ||
		response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("response = %d %v %s", response.Code, response.Header(), response.Body)
	}
}

func TestForwardOperationProblemsWhenTheBackendDoesNotAnswer(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	cases := []struct {
		name       string
		anlf, mtlf string
		wantStatus int32
		wantCause  string
	}{
		{name: "Monitor Subscribe without AnLF", mtlf: slow.URL, wantStatus: http.StatusNotImplemented},
		{name: "AnLF unreachable", anlf: closed.URL, wantStatus: http.StatusServiceUnavailable},
		{
			name: "AnLF timed out", anlf: slow.URL,
			wantStatus: http.StatusGatewayTimeout, wantCause: "TIMED_OUT_REQUEST",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			processor := forwardTestProcessor(tc.anlf, tc.mtlf)
			response, problem := forwardRequest(t, processor, MonitorSubscribe, http.MethodPost,
				"/nnwdaf-mlmodelmonitor/v1/subscriptions", jsonType, monitorSubscriptionBody)
			if problem == nil || problem.Status != tc.wantStatus || problem.Cause != tc.wantCause {
				t.Fatalf("ForwardOperation() problem = %+v, want %d %q", problem, tc.wantStatus, tc.wantCause)
			}
			if response.Body.Len() != 0 {
				t.Fatalf("response body written: %s", response.Body)
			}
		})
	}
}

// The checks of each operation's success body accept unknown fields, so a
// conforming backend body with extensions is returned as it is.
func TestForwardOperationKeepsUnknownFieldsOfEveryOperation(t *testing.T) {
	cases := []struct {
		name      string
		operation Operation
		body      string
	}{
		{"Events Subscribe", EventsSubscribe, `{"eventSubscriptions":[{"event":"UE_COMM"}],` +
			`"notificationURI":"http://consumer.example/events","supportedFeatures":"0","futureField":1}`},
		{"Provision Subscribe", ProvisionSubscribe, `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION",` +
			`"mLEventFilter":{},"futureNested":true}],"notifUri":"http://consumer.example/provision",` +
			`"suppFeats":"0","futureField":1}`},
		{"Monitor Subscribe", MonitorSubscribe, monitorSubscriptionBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !json.Valid([]byte(tc.body)) {
				t.Fatalf("invalid fixture %s", tc.body)
			}
			answer := backendAnswer{
				status: http.StatusCreated, contentType: jsonType,
				location: "http://127.0.0.1:8080/resource/1", body: tc.body,
			}
			backend := newBackendRecorder(t, answer)
			processor := forwardTestProcessor(backend.server.URL, backend.server.URL)
			response, problem := forwardRequest(t, processor, tc.operation, http.MethodPost, "/api/v1/subscriptions",
				jsonType, tc.body)
			if problem != nil {
				t.Fatalf("ForwardOperation() problem = %+v", problem)
			}
			if string(backend.body) != tc.body || response.Body.String() != tc.body {
				t.Fatalf("backend received %s, response %s", backend.body, response.Body)
			}
		})
	}
}

// TS 29.520 tables 5.1.6.2.2-1, 5.4.6.2.2-1 and 5.5.6.2.2-1: the NWDAF
// supplies the supported features in its reply to the creation of a
// subscription, so a backend reply without them is answered 500; the reply
// to an update need not carry them.
func TestBackendRepliesToCreationsCarryTheSupportedFeatures(t *testing.T) {
	const (
		provision = `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
			`"notifUri":"http://consumer.example/provision"}`
		training = `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{},"modelInterInfo":"b1"}],` +
			`"notifUri":"http://server.example/training","notifCorreId":"c1"}`
	)
	cases := []struct {
		name       string
		operation  Operation
		status     int
		body       string
		wantStatus int32
	}{
		{
			name: "Events Subscribe", operation: EventsSubscribe, status: http.StatusCreated,
			body:       `{"eventSubscriptions":[{"event":"NF_LOAD"}],"notificationURI":"http://consumer.example/events"}`,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "Provision Subscribe", operation: ProvisionSubscribe, status: http.StatusCreated, body: provision,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "Training Subscribe", operation: TrainingSubscribe, status: http.StatusCreated, body: training,
			wantStatus: http.StatusInternalServerError,
		},
		{name: "Provision Update", operation: ProvisionUpdate, status: http.StatusOK, body: provision},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := newBackendRecorder(t, backendAnswer{
				status: tc.status, contentType: jsonType, location: "http://127.0.0.1:8080/resource/1", body: tc.body,
			})
			processor := forwardTestProcessor(backend.server.URL, backend.server.URL)

			method := http.MethodPost
			if tc.operation == ProvisionUpdate {
				method = http.MethodPut
			}

			response, problem := forwardRequest(t, processor, tc.operation, method, "/api/v1/subscriptions/1",
				jsonType, tc.body)

			if tc.wantStatus == 0 {
				if problem != nil || response.Code != tc.status {
					t.Fatalf("response = %d, problem = %+v", response.Code, problem)
				}
				return
			}
			if problem == nil || problem.Status != tc.wantStatus || problem.Cause != systemFailure ||
				response.Body.Len() != 0 {
				t.Fatalf("problem = %+v, response body %s", problem, response.Body)
			}
		})
	}
}

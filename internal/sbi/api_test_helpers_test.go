package sbi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.uber.org/mock/gomock"

	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

type handlerTestApp struct {
	*app.MockApp
	processor *processor.Processor
}

func (a handlerTestApp) Processor() *processor.Processor {
	return a.processor
}

// testBackend is a role backend that records the requests it receives and
// answers each with status and body.
type testBackend struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []string
	bodies   []string
}

func newTestBackend(t *testing.T, status int, body string) *testBackend {
	t.Helper()
	b := &testBackend{}
	b.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read forwarded body: %v", err)
		}
		b.mu.Lock()
		b.requests = append(b.requests, r.Method+" "+r.URL.RequestURI())
		b.bodies = append(b.bodies, string(received))
		b.mu.Unlock()
		if body != "" {
			w.Header().Set("Content-Type", jsonMediaType)
		}
		w.WriteHeader(status)
		if _, err = w.Write([]byte(body)); err != nil {
			t.Errorf("write backend answer: %v", err)
		}
	}))
	t.Cleanup(b.server.Close)
	return b
}

// received returns the requests and bodies the backend has received.
func (b *testBackend) received() ([]string, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.requests...), append([]string(nil), b.bodies...)
}

// newTestSBI builds the SBI of an NWDAF that offers every NWDAF service with
// its AnLF and MTLF at anlfEndpoint and mtlfEndpoint; an empty endpoint is a
// role that is not configured.
func newTestSBI(t *testing.T, anlfEndpoint, mtlfEndpoint string) *Server {
	t.Helper()
	backend := &factory.Backend{BindingIPv4: "127.0.0.1", Port: 8290, RequestTimeout: 1}
	if anlfEndpoint != "" {
		backend.Anlf = &factory.RoleEndpoint{Endpoint: anlfEndpoint}
	}
	if mtlfEndpoint != "" {
		backend.Mtlf = &factory.RoleEndpoint{Endpoint: mtlfEndpoint}
	}
	cfg := &factory.Config{Configuration: &factory.Configuration{
		Sbi: &factory.Sbi{Scheme: "http", BindingIPv4: "127.0.0.1", RegisterIPv4: "127.0.0.1", Port: 8280},
		ServiceNameList: []models.ServiceName{
			models.ServiceName_NNWDAF_EVENTSSUBSCRIPTION,
			models.ServiceName_NNWDAF_MLMODELPROVISION,
			mlModelMonitorServiceName,
			models.ServiceName(factory.NwdafMLModelTrainingServiceName),
		},
		Backend: backend,
	}}
	mockApp := app.NewMockApp(gomock.NewController(t))
	mockApp.EXPECT().Config().Return(cfg).AnyTimes()
	mockApp.EXPECT().Context().Return(&nwdaf_context.NWDAFContext{}).AnyTimes()
	nwdafProcessor := processor.NewProcessor(mockApp, nwdaf_context.NewSMFSubscriptions(nil))
	server, err := NewServer(handlerTestApp{MockApp: mockApp, processor: nwdafProcessor}, "")
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server
}

// serve sends a request to the SBI routes.
func serve(t *testing.T, server *Server, method, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	recorder := httptest.NewRecorder()
	server.router.ServeHTTP(recorder, request)
	return recorder
}

func decodeProblemDetailsResponse(t *testing.T, recorder *httptest.ResponseRecorder) models.ProblemDetails {
	t.Helper()

	if contentType := recorder.Header().Get("Content-Type"); contentType != util.ProblemJSONContentType {
		t.Fatalf("Content-Type = %q, want %q", contentType, util.ProblemJSONContentType)
	}

	var problem models.ProblemDetails
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("failed to decode problem details: %v", err)
	}

	return problem
}

package sbi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
)

type callbackTestApp struct {
	*app.MockApp
	processor *processor.Processor
}

func (a callbackTestApp) Processor() *processor.Processor {
	return a.processor
}

// newCallbackSBI builds the SBI of an NWDAF whose only role is an MTLF at
// mtlfEndpoint.
func newCallbackSBI(t *testing.T, mtlfEndpoint string) *Server {
	t.Helper()
	cfg := &factory.Config{Configuration: &factory.Configuration{
		Sbi: &factory.Sbi{Scheme: "http", BindingIPv4: "127.0.0.1", RegisterIPv4: "127.0.0.1", Port: 8280},
		Backend: &factory.Backend{
			BindingIPv4: "127.0.0.1", Port: 8290, RequestTimeout: 1,
			Mtlf: &factory.RoleEndpoint{Endpoint: mtlfEndpoint},
		},
	}}
	mockApp := app.NewMockApp(gomock.NewController(t))
	mockApp.EXPECT().Config().Return(cfg).AnyTimes()
	nwdafProcessor := processor.NewProcessor(mockApp, nwdaf_context.NewSMFSubscriptions(nil))
	server, err := NewServer(callbackTestApp{MockApp: mockApp, processor: nwdafProcessor}, "")
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server
}

// Architecture section 9.8, B10: the Monitor notification on Go-C's callback
// reaches PyMTLF-C at POST {endpoint}{rest}; a callback of a role that is not
// configured is not found.
func TestCallbackRouteForwardsToTheRoleInThePath(t *testing.T) {
	const rest = "/callbacks/monitor/5f0c2a9e-7d1b-4c3a-9e2f-1a2b3c4d5e6f"
	notification := []byte(`{"notifCorrId":"5f0c2a9e-7d1b-4c3a-9e2f-1a2b3c4d5e6f",` +
		`"modelAccuInfos":[{"modelId":1,"deviation":0.12}]}`)
	var receivedPath string
	var receivedBody []byte
	mtlf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		receivedPath = r.URL.Path
		if receivedBody, err = io.ReadAll(r.Body); err != nil {
			t.Errorf("read notification: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer mtlf.Close()
	server := newCallbackSBI(t, mtlf.URL)

	for role, wantStatus := range map[string]int{"mtlf": http.StatusNoContent, "anlf": http.StatusNotFound} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/nnwdaf-callback/v1/"+role+"/nnwdaf-mlmodelmonitor"+rest, bytes.NewReader(notification))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		server.router.ServeHTTP(recorder, request)
		if recorder.Code != wantStatus {
			t.Fatalf("%s callback status = %d, want %d", role, recorder.Code, wantStatus)
		}
	}
	if receivedPath != rest || !bytes.Equal(receivedBody, notification) {
		t.Fatalf("MTLF received %s %s", receivedPath, receivedBody)
	}
}

// The UPF callback of architecture section 9.5 is routed beside the backend
// callbacks; a notification of no shared subscription is not found.
func TestUPFCallbackRouteReachesTheProcessor(t *testing.T) {
	server := newCallbackSBI(t, "http://127.0.0.1:9292")
	notification := `{"correlationId":"unknown","notificationItems":[{"eventType":"USER_DATA_USAGE_MEASURES",` +
		`"ueIpv4Addr":"10.60.0.1","timeStamp":"2026-11-11T10:00:30Z"}]}`
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"/nnwdaf-callback/v1/upf-event-exposure", bytes.NewBufferString(notification))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	server.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound || recorder.Header().Get("Content-Type") != util.ProblemJSONContentType {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Header().Get("Content-Type"))
	}
}

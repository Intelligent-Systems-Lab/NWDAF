package backend_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/pkg/factory"
)

func forwardConfig(mtlfEndpoint string) *factory.Config {
	cfg := testConfig()
	cfg.Configuration.Backend.RequestTimeout = 1
	cfg.Configuration.Backend.Mtlf.Endpoint = mtlfEndpoint
	return cfg
}

var provisionRequest = consumer.Request{
	Method:      http.MethodPost,
	URI:         "/nnwdaf-mlmodelprovision/v1/subscriptions?a=1",
	ContentType: "application/json",
	Body:        []byte(`{"notifUri":"http://consumer"}`),
}

func TestForwardPassesOnlyTheContractFields(t *testing.T) {
	var received *http.Request
	var receivedBody []byte
	backendServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r
		var err error
		if receivedBody, err = io.ReadAll(r.Body); err != nil {
			t.Errorf("read forwarded body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "http://127.0.0.1:9292/elsewhere")
		w.Header().Set("X-Backend-Private", "1")
		w.WriteHeader(http.StatusTemporaryRedirect)
		if _, err = w.Write([]byte(`{"subscriptionId":"1"}`)); err != nil {
			t.Errorf("write backend response: %v", err)
		}
	}))
	defer backendServer.Close()

	response, problem := backend.Forward(t.Context(), forwardConfig(backendServer.URL+"/mtlf"),
		factory.RoleMTLF, provisionRequest)
	if problem != nil {
		t.Fatalf("Forward() problem = %+v", problem)
	}
	if received.Method != http.MethodPost ||
		received.URL.Path != "/mtlf/nnwdaf-mlmodelprovision/v1/subscriptions" ||
		received.URL.RawQuery != "a=1" ||
		received.Header.Get("Content-Type") != "application/json" ||
		string(receivedBody) != `{"notifUri":"http://consumer"}` {
		t.Fatalf("backend received %s %s body=%s headers=%v",
			received.Method, received.URL, receivedBody, received.Header)
	}
	want := consumer.Response{
		StatusCode:  http.StatusTemporaryRedirect,
		ContentType: "application/json",
		Location:    "http://127.0.0.1:9292/elsewhere",
		Body:        []byte(`{"subscriptionId":"1"}`),
	}
	if response.StatusCode != want.StatusCode || response.ContentType != want.ContentType ||
		response.Location != want.Location || !bytes.Equal(response.Body, want.Body) {
		t.Fatalf("Forward() response = %+v, want %+v", response, want)
	}
}

func TestForwardMapsBackendFailures(t *testing.T) {
	release := make(chan struct{})
	slowBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slowBackend.Close()
	defer close(release)
	closedBackend := httptest.NewServer(http.NotFoundHandler())
	closedBackend.Close()

	cases := []struct {
		name       string
		role       factory.Role
		endpoint   string
		wantStatus int32
		wantCause  string
	}{
		{name: "role not configured", role: factory.RoleAnLF, endpoint: slowBackend.URL, wantStatus: 501},
		{name: "backend unreachable", role: factory.RoleMTLF, endpoint: closedBackend.URL, wantStatus: 503},
		{
			name: "backend timed out", role: factory.RoleMTLF, endpoint: slowBackend.URL,
			wantStatus: 504, wantCause: "TIMED_OUT_REQUEST",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response, problem := backend.Forward(t.Context(), forwardConfig(tc.endpoint), tc.role,
				provisionRequest)
			if response != nil || problem == nil || problem.Status != tc.wantStatus || problem.Cause != tc.wantCause {
				t.Fatalf("Forward() = %+v, %+v; want status %d cause %q", response, problem, tc.wantStatus, tc.wantCause)
			}
		})
	}
}

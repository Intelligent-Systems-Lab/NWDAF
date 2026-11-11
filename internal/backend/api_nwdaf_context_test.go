package backend_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/pkg/factory"
)

// testConfig is Go-C of experiment B as in architecture section 9.8: SBI on
// 127.0.0.1:8280, internal API on 127.0.0.1:8290, and only an MTLF.
func testConfig() *factory.Config {
	return &factory.Config{Configuration: &factory.Configuration{
		Sbi: &factory.Sbi{Scheme: "http", BindingIPv4: "127.0.0.1", Port: 8280},
		Backend: &factory.Backend{
			BindingIPv4:    "127.0.0.1",
			Port:           8290,
			RequestTimeout: factory.NwdafBackendDefaultRequestTimeout,
			Mtlf:           &factory.RoleEndpoint{Endpoint: "http://127.0.0.1:9292"},
		},
	}}
}

func TestGetNwdafContextReportsIdentityAPIRootAndConfiguredRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server, err := backend.NewServer(testConfig(), "33333333-3333-4333-8333-333333333333", func(gin.IRoutes) {})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	recorder := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(recorder)
	ginContext.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/nwdaf-context", nil)

	server.HandleGetNwdafContext(ginContext)

	if recorder.Code != http.StatusOK ||
		recorder.Header().Get("Content-Type") != "application/json; charset=utf-8" ||
		recorder.Header().Get(backend.ResponseSourceHeader) != "GO" {
		t.Fatalf("status=%d headers=%v", recorder.Code, recorder.Header())
	}
	want := map[string]any{
		"nfInstanceId": "33333333-3333-4333-8333-333333333333",
		"apiRoot":      "http://127.0.0.1:8280",
		"roles":        map[string]any{"mtlf": map[string]any{"endpoint": "http://127.0.0.1:9292"}},
	}
	var got map[string]any
	if err = json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v, want %v", got, want)
	}
}

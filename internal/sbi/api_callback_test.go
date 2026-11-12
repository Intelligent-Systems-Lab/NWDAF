package sbi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/free5gc/nwdaf/internal/util"
)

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
	server := newTestSBI(t, "", mtlf.URL)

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
	server := newTestSBI(t, "", "http://127.0.0.1:9292")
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

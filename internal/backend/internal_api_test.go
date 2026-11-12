package backend_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/free5gc/nwdaf/internal/backend"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/nwdaf/pkg/app"
	"github.com/free5gc/nwdaf/pkg/factory"
)

const (
	jsonType      = "application/json"
	problemType   = "application/problem+json"
	monitorCorrID = "5f0c2a9e-7d1b-4c3a-9e2f-1a2b3c4d5e6f"
)

// startInternalAPI runs the internal API of cfg on a free port and returns
// its URL.
func startInternalAPI(t *testing.T, cfg *factory.Config) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	cfg.Configuration.Backend.Port = listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	mockApp := app.NewMockApp(gomock.NewController(t))
	mockApp.EXPECT().Config().Return(cfg).AnyTimes()
	nfConsumer, err := consumer.NewConsumer(mockApp)
	if err != nil {
		t.Fatalf("NewConsumer() error = %v", err)
	}
	smfSubscriptions := nwdaf_context.NewSMFSubscriptions(nfConsumer.DeleteSMFSubscription)
	server, err := backend.NewServer(cfg, "33333333-3333-4333-8333-333333333333", nfConsumer, smfSubscriptions)
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	var wg sync.WaitGroup
	if err = server.Run(&wg); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	t.Cleanup(func() {
		server.Shutdown()
		wg.Wait()
	})
	return "http://" + cfg.GetBackendBindingAddr()
}

// peer is another NF that records the request Go sends it and answers with a
// fixed response.
type peer struct {
	server   *httptest.Server
	calls    int
	method   string
	uri      string
	mediaTyp string
	body     []byte
}

type answer struct {
	status      int
	contentType string
	location    string
	body        string
}

func newPeer(t *testing.T, reply answer) *peer {
	t.Helper()
	p := &peer{}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		p.calls++
		p.method, p.uri, p.mediaTyp = r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type")
		if p.body, err = io.ReadAll(r.Body); err != nil {
			t.Errorf("read request: %v", err)
		}
		if reply.contentType != "" {
			w.Header().Set("Content-Type", reply.contentType)
		}
		if reply.location != "" {
			w.Header().Set("Location", reply.location)
		}
		w.WriteHeader(reply.status)
		if _, err = w.Write([]byte(reply.body)); err != nil {
			t.Errorf("write answer: %v", err)
		}
	}))
	t.Cleanup(p.server.Close)
	return p
}

type internalRequest struct {
	method      string
	path        string
	contentType string
	headers     map[string]string
	body        string
}

type internalResponse struct {
	status      int
	source      string
	contentType string
	location    string
	body        []byte
}

func call(t *testing.T, apiURL string, request internalRequest) internalResponse {
	t.Helper()
	outbound, err := http.NewRequestWithContext(t.Context(), request.method, apiURL+request.path,
		bytes.NewBufferString(request.body))
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	if request.contentType != "" {
		outbound.Header.Set("Content-Type", request.contentType)
	}
	for name, value := range request.headers {
		outbound.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(outbound)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Errorf("close response: %v", closeErr)
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return internalResponse{
		status:      response.StatusCode,
		source:      response.Header.Get(backend.ResponseSourceHeader),
		contentType: response.Header.Get("Content-Type"),
		location:    response.Header.Get("Location"),
		body:        body,
	}
}

func assertSameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("decode %s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("decode %s: %v", want, err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

// Architecture section 9.8, B9: PyMTLF-C subscribes to Monitor at A through
// Go-C, which rewrites the callback and returns A's response as is.
func TestMonitorSubscribeRewritesCallbackAndReturnsPeerResponse(t *testing.T) {
	const location = "http://127.0.0.1:8080/nnwdaf-mlmodelmonitor/v1/subscriptions/" +
		"0d4e8b6a-3f2c-4a1e-8b7d-6c5e4f3a2b1c"
	sent := `{"modelIds": [1],
		"notificationUri": "http://127.0.0.1:9292/callbacks/monitor/` + monitorCorrID + `",
		"notifCorrId": "` + monitorCorrID + `"}`
	forwarded := `{"modelIds": [1],
		"notificationUri": "http://127.0.0.1:8280/nnwdaf-callback/v1/mtlf/nnwdaf-mlmodelmonitor` +
		`/callbacks/monitor/` + monitorCorrID + `",
		"notifCorrId": "` + monitorCorrID + `"}`
	nwdafA := newPeer(t, answer{
		status: http.StatusCreated, contentType: jsonType, location: location, body: forwarded,
	})
	apiURL := startInternalAPI(t, testConfig())

	response := call(t, apiURL, internalRequest{
		method: http.MethodPost, path: "/nnwdaf-mlmodelmonitor/v1/subscriptions", contentType: jsonType,
		headers: map[string]string{backend.TargetAPIRootHeader: nwdafA.server.URL}, body: sent,
	})

	if nwdafA.method != http.MethodPost || nwdafA.uri != "/nnwdaf-mlmodelmonitor/v1/subscriptions" ||
		nwdafA.mediaTyp != jsonType {
		t.Fatalf("peer received %s %s (%s)", nwdafA.method, nwdafA.uri, nwdafA.mediaTyp)
	}
	assertSameJSON(t, nwdafA.body, forwarded)
	if response.status != http.StatusCreated || response.source != backend.ResponseSourcePeer ||
		response.location != location {
		t.Fatalf("response = %d %s %q", response.status, response.source, response.location)
	}
	assertSameJSON(t, response.body, forwarded)
}

func TestCallbackRewriteUsesTheRoleWhoseEndpointPrefixesTheCallback(t *testing.T) {
	provision := func(notifURI string) string {
		return `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
			`"notifUri":"` + notifURI + `","suppFeats":"0"}`
	}
	cases := []struct {
		name     string
		anlf     string
		callback string
		want     string
	}{
		{
			name: "AnLF callback", anlf: "http://127.0.0.1:9093",
			callback: "http://127.0.0.1:9093/callbacks/provision/1?x=1",
			want:     "http://127.0.0.1:8280/nnwdaf-callback/v1/anlf/nnwdaf-mlmodelprovision/callbacks/provision/1?x=1",
		},
		{
			name: "both roles on one endpoint", anlf: "http://127.0.0.1:9292",
			callback: "http://127.0.0.1:9292/callbacks/provision/1",
			want:     "http://127.0.0.1:8280/nnwdaf-callback/v1/anlf/nnwdaf-mlmodelprovision/callbacks/provision/1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nwdafC := newPeer(t, answer{status: http.StatusBadRequest})
			cfg := testConfig()
			cfg.Configuration.Backend.Anlf = &factory.RoleEndpoint{Endpoint: tc.anlf}
			apiURL := startInternalAPI(t, cfg)

			call(t, apiURL, internalRequest{
				method: http.MethodPost, path: "/nnwdaf-mlmodelprovision/v1/subscriptions", contentType: jsonType,
				headers: map[string]string{backend.TargetAPIRootHeader: nwdafC.server.URL},
				body:    provision(tc.callback),
			})

			assertSameJSON(t, nwdafC.body, provision(tc.want))
		})
	}
}

// Architecture section 9.8, B10: PyAnLF-A sends the Monitor notification
// through Go-A to the callback that Go-C wrote.
func TestSendNotificationPostsTheBodyToTheTargetURI(t *testing.T) {
	const callbackPath = "/nnwdaf-callback/v1/mtlf/nnwdaf-mlmodelmonitor/callbacks/monitor/" + monitorCorrID
	notification := `{"notifCorrId": "` + monitorCorrID + `",
		"modelAccuInfos": [{"modelId": 1, "deviation": 0.12}]}`
	goC := newPeer(t, answer{status: http.StatusNoContent})
	apiURL := startInternalAPI(t, testConfig())

	response := call(t, apiURL, internalRequest{
		method: http.MethodPost, path: "/internal/notifications/nnwdaf-mlmodelmonitor", contentType: jsonType,
		headers: map[string]string{backend.TargetURIHeader: goC.server.URL + callbackPath},
		body:    notification,
	})

	if goC.method != http.MethodPost || goC.uri != callbackPath || goC.mediaTyp != jsonType ||
		string(goC.body) != notification {
		t.Fatalf("peer received %s %s (%s) %s", goC.method, goC.uri, goC.mediaTyp, goC.body)
	}
	if response.status != http.StatusNoContent || response.source != backend.ResponseSourcePeer ||
		len(response.body) != 0 {
		t.Fatalf("response = %d %s %s", response.status, response.source, response.body)
	}
}

// dataStoreRecord is a raw data record that PyAnLF stores in ADRF.
const dataStoreRecord = `{"dataSub":[{"smfDataSub":{"notifId":"n1","notifUri":"http://127.0.0.1:9093/cb",` +
	`"eventSubs":[{"event":"QFI_ALLOCATION"}]}}],"dataNotif":{"smfEventNotifs":[{"notifId":"n1",` +
	`"eventNotifs":[{"event":"QFI_ALLOCATION","timeStamp":"2026-11-11T00:00:00Z"}]}]}}`

// A hierarchical preparation notification passes the NOTE 1 of TS 29.520
// table 5.5.6.2.8-1 with mLModelInfos; flTopologyReport alone does not
// count (D19), so Go does not send it.
func TestTrainingNotificationsCountOnlyStandardMembers(t *testing.T) {
	const report = `"flTopologyReport":{"nfInstanceId":"10000000-0000-4000-8000-000000000001"}`
	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantSource string
	}{
		{
			name: "with mLModelInfos",
			body: `{"notifCorreId":"c1","mlCorreId":"p1","mLModelInfos":[{"event":"UE_COMMUNICATION",` +
				`"mLFileAddr":{"mLModelUrl":"http://root.example/models/base"}}],` + report + `}`,
			wantStatus: http.StatusNoContent, wantSource: backend.ResponseSourcePeer,
		},
		{
			name:       "with flTopologyReport only",
			body:       `{"notifCorreId":"c1","mlCorreId":"p1",` + report + `}`,
			wantStatus: http.StatusBadRequest, wantSource: backend.ResponseSourceGo,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newPeer(t, answer{status: http.StatusNoContent})
			apiURL := startInternalAPI(t, testConfig())

			response := call(t, apiURL, internalRequest{
				method: http.MethodPost, path: "/internal/notifications/nnwdaf-mlmodeltraining", contentType: jsonType,
				headers: map[string]string{backend.TargetURIHeader: root.server.URL + "/callbacks/training/c1"},
				body:    tc.body,
			})

			sent := root.calls == 1 && string(root.body) == tc.body
			if response.status != tc.wantStatus || response.source != tc.wantSource ||
				sent != (tc.wantStatus == http.StatusNoContent) {
				t.Fatalf("response = %d %s %s, sent = %v", response.status, response.source, response.body, sent)
			}
		})
	}
}

type standardOperationCase struct {
	name    string
	request internalRequest
	reply   answer
	// prefix is appended to the peer URL in X-NWDAF-Target-Api-Root.
	prefix  string
	wantURI string
}

// standardOperationCases holds one operation of each internal API category.
func standardOperationCases() []standardOperationCase {
	return []standardOperationCase{
		{
			name: "NRF discovery",
			request: internalRequest{method: http.MethodGet, path: "/nnrf-disc/v1/nf-instances" +
				"?target-nf-type=ADRF&requester-nf-type=NWDAF&service-names=nadrf-datamanagement"},
			reply: answer{status: http.StatusOK, contentType: jsonType, body: `{"validityPeriod":100,"nfInstances":[]}`},
		},
		{
			name: "Training PATCH to a stored Location with a path prefix", prefix: "/peer",
			request: internalRequest{
				method: http.MethodPatch, path: "/nnwdaf-mlmodeltraining/v1/subscriptions/sub-1",
				contentType: "application/merge-patch+json", body: `{"roundInd":2}`,
			},
			reply:   answer{status: http.StatusNoContent},
			wantURI: "/peer/nnwdaf-mlmodeltraining/v1/subscriptions/sub-1",
		},
		{
			name:    "Provision DELETE",
			request: internalRequest{method: http.MethodDelete, path: "/nnwdaf-mlmodelprovision/v1/subscriptions/sub-1"},
			reply:   answer{status: http.StatusNoContent},
		},
		{
			name: "UDM group members",
			request: internalRequest{
				method: http.MethodGet,
				path:   "/nudm-sdm/v2/group-data/group-identifiers?int-group-id=00000001-466-92-01&ue-id-ind=true",
			},
			reply: answer{
				status: http.StatusOK, contentType: jsonType,
				body: `{"intGroupId":"00000001-466-92-01","ueIdList":[{"supi":"imsi-466920000000001"}]}`,
			},
		},
		{
			name: "UDM serving SMF",
			request: internalRequest{
				method: http.MethodGet,
				path:   "/nudm-uecm/v1/imsi-466920000000001/registrations/smf-registrations",
			},
			reply: answer{
				status: http.StatusOK, contentType: jsonType,
				body: `{"smfRegistrationList":[{"smfInstanceId":"55555555-5555-4555-8555-555555555555",` +
					`"pduSessionId":1,"singleNssai":{"sst":1},"plmnId":{"mcc":"466","mnc":"92"}}]}`,
			},
		},
		{
			name: "ADRF data storage",
			request: internalRequest{
				method: http.MethodPost, path: "/nadrf-datamanagement/v1/data-store-records",
				contentType: jsonType, body: dataStoreRecord,
			},
			reply: answer{
				status: http.StatusCreated, contentType: jsonType, location: "http://adrf/r/1", body: dataStoreRecord,
			},
		},
		{
			name: "ADRF model retrieval",
			request: internalRequest{
				method: http.MethodGet,
				path:   "/nadrf-mlmodelmanagement/v1/mlmodel-store-records?store-trans-id=t1",
			},
			reply: answer{
				status: http.StatusOK, contentType: jsonType,
				body: `{"nfInstanceId":"55555555-5555-4555-8555-555555555555",` +
					`"mlModels":[{"modelUniqueId":1,"mlModel":"http://pymtlf/models/1"}]}`,
			},
		},
	}
}

func TestStandardOperationsSendToTheTargetAPIRoot(t *testing.T) {
	for _, tc := range standardOperationCases() {
		t.Run(tc.name, func(t *testing.T) {
			nf := newPeer(t, tc.reply)
			cfg := testConfig()
			cfg.Configuration.NrfUri = nf.server.URL
			apiURL := startInternalAPI(t, cfg)
			tc.request.headers = map[string]string{backend.TargetAPIRootHeader: nf.server.URL + tc.prefix}

			response := call(t, apiURL, tc.request)

			wantURI := tc.wantURI
			if wantURI == "" {
				wantURI = tc.request.path
			}
			if nf.method != tc.request.method || nf.uri != wantURI || string(nf.body) != tc.request.body {
				t.Fatalf("peer received %s %s %s", nf.method, nf.uri, nf.body)
			}
			if response.status != tc.reply.status || response.source != backend.ResponseSourcePeer ||
				response.location != tc.reply.location || string(response.body) != tc.reply.body {
				t.Fatalf("response = %+v", response)
			}
		})
	}
}

func TestPeerResponsesAreReturnedAsIsWithTheirCheckResult(t *testing.T) {
	registration := `{"modelId":1,"consumerId":"44444444-4444-4444-8444-444444444444"}`
	cases := []struct {
		name       string
		path       string
		body       string
		reply      answer
		wantSource string
	}{
		{
			name: "error status", path: "/nnwdaf-mlmodelmonitor/v1/registrations", body: registration,
			reply:      answer{status: http.StatusForbidden, contentType: problemType, body: `{"status":403}`},
			wantSource: backend.ResponseSourcePeer,
		},
		{
			name: "create without Location", path: "/nnwdaf-mlmodelmonitor/v1/registrations", body: registration,
			reply:      answer{status: http.StatusCreated, contentType: jsonType, body: registration},
			wantSource: backend.ResponseSourcePeerInvalid,
		},
		{
			name: "create with an invalid resource", path: "/nnwdaf-mlmodelmonitor/v1/registrations",
			body:       registration,
			reply:      answer{status: http.StatusCreated, contentType: jsonType, location: "http://a/r/1", body: `{}`},
			wantSource: backend.ResponseSourcePeerInvalid,
		},
		{
			name: "undeclared status", path: "/nadrf-datamanagement/v1/data-store-records", body: dataStoreRecord,
			reply:      answer{status: http.StatusAccepted},
			wantSource: backend.ResponseSourcePeerInvalid,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nf := newPeer(t, tc.reply)
			apiURL := startInternalAPI(t, testConfig())

			response := call(t, apiURL, internalRequest{
				method: http.MethodPost, path: tc.path, contentType: jsonType, body: tc.body,
				headers: map[string]string{backend.TargetAPIRootHeader: nf.server.URL},
			})

			if response.status != tc.reply.status || response.source != tc.wantSource ||
				response.location != tc.reply.location || string(response.body) != tc.reply.body {
				t.Fatalf("response = %d %s %q %s", response.status, response.source, response.location, response.body)
			}
		})
	}
}

func TestNoPeerResponseIsAnsweredByGo(t *testing.T) {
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
	cfg := testConfig()
	cfg.Configuration.Backend.RequestTimeout = 1
	apiURL := startInternalAPI(t, cfg)

	cases := []struct {
		name       string
		apiRoot    string
		wantStatus int
		wantBody   string
	}{
		// Architecture section 9.8: Go-B is not running.
		{name: "unreachable", apiRoot: closed.URL, wantStatus: http.StatusBadGateway, wantBody: `{"status":502}`},
		{
			name: "timed out", apiRoot: slow.URL, wantStatus: http.StatusGatewayTimeout,
			wantBody: `{"status":504,"cause":"TIMED_OUT_REQUEST"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := call(t, apiURL, internalRequest{
				method: http.MethodPatch, path: "/nnwdaf-mlmodeltraining/v1/subscriptions/sub-1",
				contentType: "application/merge-patch+json", body: `{"roundInd":2}`,
				headers: map[string]string{backend.TargetAPIRootHeader: tc.apiRoot},
			})

			decodeGoProblem(t, response, tc.wantStatus)
			assertSameJSON(t, response.body, tc.wantBody)
		})
	}
}

type unsendableCase struct {
	name      string
	request   internalRequest
	target    string
	wantParam string
	wantCause string
}

// unsendableCases are requests that Go does not send, with the member and
// cause of the 400 that answers them.
func unsendableCases() []unsendableCase {
	monitor := func(callback string) string {
		return `{"modelIds":[1],"notificationUri":"` + callback + `","notifCorrId":"c1"}`
	}
	return []unsendableCase{
		{
			name: "missing target API root", wantParam: backend.TargetAPIRootHeader, wantCause: "MANDATORY_IE_MISSING",
			request: internalRequest{method: http.MethodDelete, path: "/nnwdaf-mlmodelprovision/v1/subscriptions/1"},
		},
		{
			name: "target API root with a trailing slash", target: "/", wantParam: backend.TargetAPIRootHeader,
			wantCause: "MANDATORY_IE_INCORRECT",
			request:   internalRequest{method: http.MethodDelete, path: "/nnwdaf-mlmodelprovision/v1/subscriptions/1"},
		},
		{
			name: "missing target URI", wantParam: backend.TargetURIHeader, wantCause: "MANDATORY_IE_MISSING",
			request: internalRequest{
				method: http.MethodPost, path: "/internal/notifications/nnwdaf-mlmodelmonitor", contentType: jsonType,
				body: `{"notifCorrId":"c1","modelAccuInfos":[{"modelId":1,"deviation":0.1}]}`,
			},
		},
		{
			name: "callback outside every role endpoint", target: "", wantParam: "/notificationUri",
			wantCause: "MANDATORY_IE_INCORRECT",
			request: internalRequest{
				method: http.MethodPost, path: "/nnwdaf-mlmodelmonitor/v1/subscriptions", contentType: jsonType,
				body: monitor("http://127.0.0.1:9999/callbacks/monitor/1"),
			},
		},
		{
			name: "body without a mandatory member", wantParam: "/notifCorrId", wantCause: "MANDATORY_IE_MISSING",
			request: internalRequest{
				method: http.MethodPost, path: "/nnwdaf-mlmodelmonitor/v1/subscriptions", contentType: jsonType,
				body: `{"modelIds":[1],"notificationUri":"http://127.0.0.1:9292/callbacks/monitor/1"}`,
			},
		},
		{
			// TS 29.520 table 5.4.6.2.2-1.
			name: "provision subscription without suppFeats", wantParam: "/suppFeats", wantCause: "MANDATORY_IE_MISSING",
			request: internalRequest{
				method: http.MethodPost, path: "/nnwdaf-mlmodelprovision/v1/subscriptions", contentType: jsonType,
				body: `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
					`"notifUri":"http://127.0.0.1:9292/callbacks/provision/1"}`,
			},
		},
		{
			// TS 29.520 table 5.5.6.2.2-1.
			name: "training subscription without suppFeats", wantParam: "/suppFeats", wantCause: "MANDATORY_IE_MISSING",
			request: internalRequest{
				method: http.MethodPost, path: "/nnwdaf-mlmodeltraining/v1/subscriptions", contentType: jsonType,
				body: `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{},"modelInterInfo":"b1"}],` +
					`"notifUri":"http://127.0.0.1:9292/callbacks/training/1","notifCorreId":"c1"}`,
			},
		},
		{
			name: "discovery without requester-nf-type", wantParam: "requester-nf-type",
			wantCause: "MANDATORY_QUERY_PARAM_MISSING",
			request:   internalRequest{method: http.MethodGet, path: "/nnrf-disc/v1/nf-instances?target-nf-type=ADRF"},
		},
	}
}

func TestRequestsGoCannotSendAreAnswered400AndNotSent(t *testing.T) {
	for _, tc := range unsendableCases() {
		t.Run(tc.name, func(t *testing.T) {
			nf := newPeer(t, answer{status: http.StatusNoContent})
			cfg := testConfig()
			cfg.Configuration.NrfUri = nf.server.URL
			apiURL := startInternalAPI(t, cfg)
			if tc.request.headers == nil && tc.wantParam != backend.TargetAPIRootHeader &&
				tc.wantParam != backend.TargetURIHeader {
				tc.request.headers = map[string]string{backend.TargetAPIRootHeader: nf.server.URL}
			}
			if tc.target != "" {
				tc.request.headers = map[string]string{backend.TargetAPIRootHeader: nf.server.URL + tc.target}
			}

			response := call(t, apiURL, tc.request)

			problem := decodeGoProblem(t, response, http.StatusBadRequest)
			if problem.Cause != tc.wantCause || nf.calls != 0 ||
				(tc.wantParam != "" && (len(problem.InvalidParams) != 1 || problem.InvalidParams[0].Param != tc.wantParam)) {
				t.Fatalf("problem = %+v, peer calls = %d", problem, nf.calls)
			}
		})
	}
}

func TestPathsOutsideTheInternalAPIAnswer404(t *testing.T) {
	apiURL := startInternalAPI(t, testConfig())
	for _, request := range []internalRequest{
		{method: http.MethodGet, path: "/internal/v1/nrf/nf-instances"},
		{method: http.MethodPut, path: "/nnwdaf-mlmodelmonitor/v1/subscriptions/1", contentType: jsonType, body: `{}`},
		{method: http.MethodPost, path: "/internal/notifications/nnwdaf-analyticsinfo", contentType: jsonType},
		{method: http.MethodGet, path: "/internal/nwdaf-context/"},
	} {
		response := call(t, apiURL, request)
		decodeGoProblem(t, response, http.StatusNotFound)
	}
}

type problemDetails struct {
	Status        int    `json:"status"`
	Cause         string `json:"cause"`
	InvalidParams []struct {
		Param string `json:"param"`
	} `json:"invalidParams"`
}

func decodeGoProblem(t *testing.T, response internalResponse, wantStatus int) problemDetails {
	t.Helper()
	var problem problemDetails
	if err := json.Unmarshal(response.body, &problem); err != nil {
		t.Fatalf("decode problem %s: %v", response.body, err)
	}
	if response.status != wantStatus || problem.Status != wantStatus || response.source != backend.ResponseSourceGo ||
		response.contentType != problemType {
		t.Fatalf("response = %d %s %s, want %d from GO", response.status, response.source, response.body, wantStatus)
	}
	return problem
}

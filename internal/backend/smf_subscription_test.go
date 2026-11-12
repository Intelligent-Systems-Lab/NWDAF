package backend_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/pkg/factory"
)

const (
	smfSubscriptions = "/nsmf-event-exposure/v1/subscriptions"
	// pyAnLFA is the AnLF endpoint of Go-A (architecture section 9.8).
	pyAnLFA = "http://127.0.0.1:9093"
)

// relativeLocation makes the fake SMF answer with a Location that is a path.
const relativeLocation = "relative"

// smfReference is the local reference of architecture section 9.8 (B3) with
// expiry; notifUri, notifId and expiry are not part of the match key.
func smfReference(notifURI, notifID, expiry, repPeriod string) string {
	return `{"supi": "imsi-466920000000001", "pduSeId": 1, "dnn": "internet",
		"snssai": {"sst": 1, "sd": "010203"},
		"nfId": "11111111-1111-4111-8111-111111111111",
		"notifId": "` + notifID + `",
		"notifUri": "` + notifURI + `",
		"eventSubs": [{"event": "UPF_EVENT", "upfEvents": [{"type": "USER_DATA_USAGE_MEASURES",
			"measurementTypes": ["VOLUME_MEASUREMENT", "THROUGHPUT_MEASUREMENT"],
			"granularityOfMeasurement": "PER_SESSION"}]}],
		"notifMethod": "PERIODIC", "repPeriod": ` + repPeriod + `, "expiry": "` + expiry + `"}`
}

// exampleReference is the request body of architecture section 9.8 with an
// expiry an hour from now.
func exampleReference() string {
	return smfReference(pyAnLFA+"/callbacks/upf-event-exposure", "c3a1e5b2-9d4f-4e6a-a8b0-2f1e3d5c7b9a",
		expiryIn(time.Hour), "30")
}

func expiryIn(d time.Duration) string {
	return time.Now().Add(d).UTC().Format(time.RFC3339Nano)
}

// goA is the configuration of Go-A in architecture section 9.8.
func goA() *factory.Config {
	cfg := testConfig()
	cfg.Configuration.Sbi.Port = 8080
	cfg.Configuration.Backend.Anlf = &factory.RoleEndpoint{Endpoint: pyAnLFA}
	return cfg
}

type smfRequest struct {
	method string
	path   string
	body   []byte
}

// fakeSMF answers a subscription with create.status, Location
// {URL}/nsmf-event-exposure/v1/subscriptions/{n} and the body it received,
// and a DELETE with deleteStatus; it passes every request to requests.
type fakeSMF struct {
	server   *httptest.Server
	requests chan smfRequest
}

func newFakeSMF(t *testing.T, create answer, deleteStatus int) *fakeSMF {
	t.Helper()
	smf := &fakeSMF{requests: make(chan smfRequest, 16)}
	var mu sync.Mutex
	created := 0
	smf.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read SMF request: %v", err)
		}
		smf.requests <- smfRequest{method: r.Method, path: r.URL.Path, body: body}
		if r.Method == http.MethodDelete {
			w.WriteHeader(deleteStatus)
			return
		}
		mu.Lock()
		created++
		location := smf.server.URL + smfSubscriptions + "/" + strconv.Itoa(created)
		mu.Unlock()
		if create.location == relativeLocation {
			location = smfSubscriptions + "/" + strconv.Itoa(created)
		}
		if create.location != "" {
			w.Header().Set("Location", location)
		}
		w.Header().Set("Content-Type", jsonType)
		w.WriteHeader(create.status)
		if _, err = w.Write(body); err != nil {
			t.Errorf("write SMF answer: %v", err)
		}
	}))
	t.Cleanup(smf.server.Close)
	return smf
}

// subscribingSMF creates every subscription and answers DELETE with
// deleteStatus.
func subscribingSMF(t *testing.T, deleteStatus int) *fakeSMF {
	return newFakeSMF(t, answer{status: http.StatusCreated, location: "yes"}, deleteStatus)
}

// next waits for the next request the SMF receives.
func (s *fakeSMF) next(t *testing.T) smfRequest {
	t.Helper()
	select {
	case request := <-s.requests:
		return request
	case <-time.After(5 * time.Second):
		t.Fatal("the SMF received no request")
		return smfRequest{}
	}
}

// assertIdle fails when the SMF has received a request not yet taken.
func (s *fakeSMF) assertIdle(t *testing.T) {
	t.Helper()
	select {
	case request := <-s.requests:
		t.Fatalf("the SMF received %s %s %s", request.method, request.path, request.body)
	default:
	}
}

func createReference(t *testing.T, apiURL, smfAPIRoot, body string) internalResponse {
	t.Helper()
	return call(t, apiURL, internalRequest{
		method: http.MethodPost, path: smfSubscriptions, contentType: jsonType, body: body,
		headers: map[string]string{backend.TargetAPIRootHeader: smfAPIRoot},
	})
}

// subID is the subId at the end of the Location of a created reference.
func subID(t *testing.T, response internalResponse) string {
	t.Helper()
	if response.status != http.StatusCreated {
		t.Fatalf("create = %d %s", response.status, response.body)
	}
	return response.location[strings.LastIndex(response.location, "/")+1:]
}

func renewReference(t *testing.T, apiURL, id, body string) internalResponse {
	t.Helper()
	return call(t, apiURL, internalRequest{
		method: http.MethodPut, path: smfSubscriptions + "/" + id, contentType: jsonType, body: body,
	})
}

func withMembers(t *testing.T, body string, members map[string]any) string {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal([]byte(body), &object); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	for name, value := range members {
		if value == nil {
			delete(object, name)
			continue
		}
		object[name] = value
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(encoded)
}

// Architecture section 9.8, B3: the first reference subscribes at the SMF
// with Go's UPF callback and notifId and without expiry; Go answers with its
// own Location and the body plus subId.
func TestSMFReferenceSubscribesWithGosCallback(t *testing.T) {
	smf := subscribingSMF(t, http.StatusNoContent)
	apiURL := startInternalAPI(t, goA())
	reference := exampleReference()

	response := createReference(t, apiURL, smf.server.URL, reference)

	sent := smf.next(t)
	var subscription struct {
		NotifID string `json:"notifId"`
	}
	if err := json.Unmarshal(sent.body, &subscription); err != nil || sent.method != http.MethodPost ||
		sent.path != smfSubscriptions || subscription.NotifID == "c3a1e5b2-9d4f-4e6a-a8b0-2f1e3d5c7b9a" {
		t.Fatalf("SMF received %s %s %s", sent.method, sent.path, sent.body)
	}
	assertSameJSON(t, sent.body, withMembers(t, reference, map[string]any{
		"notifUri": "http://127.0.0.1:8080/nnwdaf-callback/v1/upf-event-exposure",
		"notifId":  subscription.NotifID, "expiry": nil,
	}))
	id := subID(t, response)
	if response.source != backend.ResponseSourceGo || response.location != apiURL+smfSubscriptions+"/"+id {
		t.Fatalf("response = %d %s %q", response.status, response.source, response.location)
	}
	assertSameJSON(t, response.body, withMembers(t, reference, map[string]any{"subId": id}))
}

func TestSMFReferencesShareASubscriptionWithTheSameMatchKey(t *testing.T) {
	cases := []struct {
		name string
		// second is the second reference, sent to the other SMF when
		// otherSMF is set.
		second        string
		otherSMF      bool
		wantSubscribe bool
	}{
		{
			name: "same SMF and members",
			second: smfReference("http://127.0.0.1:9292/callbacks/upf/2", "other-backend-id",
				expiryIn(2*time.Hour), "30"),
		},
		{name: "another SMF", second: exampleReference(), otherSMF: true, wantSubscribe: true},
		{
			name:   "another member value",
			second: smfReference(pyAnLFA+"/callbacks/upf-event-exposure", "n2", expiryIn(time.Hour), "60"),
			// repPeriod differs, so the match key does.
			wantSubscribe: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, second := subscribingSMF(t, http.StatusNoContent), subscribingSMF(t, http.StatusNoContent)
			apiURL := startInternalAPI(t, goA())
			subID(t, createReference(t, apiURL, first.server.URL, exampleReference()))
			first.next(t)
			target := first
			if tc.otherSMF {
				target = second
			}

			id := subID(t, createReference(t, apiURL, target.server.URL, tc.second))

			if tc.wantSubscribe {
				if request := target.next(t); request.method != http.MethodPost {
					t.Fatalf("SMF received %s %s", request.method, request.path)
				}
			}
			first.assertIdle(t)
			second.assertIdle(t)
			if id == "" {
				t.Fatal("the second reference has no subId")
			}
		})
	}
}

func TestSMFAnswersOtherThanCreatedWithLocationCreateNoReference(t *testing.T) {
	cases := []struct {
		name       string
		reply      answer
		wantSource string
	}{
		{name: "rejected", reply: answer{status: http.StatusForbidden}, wantSource: backend.ResponseSourcePeer},
		{
			name: "created without Location", reply: answer{status: http.StatusCreated},
			wantSource: backend.ResponseSourcePeer,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			smf := newFakeSMF(t, tc.reply, http.StatusNoContent)
			apiURL := startInternalAPI(t, goA())

			for range 2 {
				response := createReference(t, apiURL, smf.server.URL, exampleReference())

				// Without a reference, the next creation subscribes again.
				if request := smf.next(t); request.method != http.MethodPost {
					t.Fatalf("SMF received %s %s", request.method, request.path)
				}
				if response.status != tc.reply.status || response.source != tc.wantSource || response.location != "" {
					t.Fatalf("response = %d %s %q", response.status, response.source, response.location)
				}
			}
		})
	}
}

func TestSMFReferencesGoCannotCreateAreAnswered400(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		noTarget  bool
		wantParam string
		wantCause string
	}{
		{
			name: "missing expiry", body: withMembers(t, exampleReference(), map[string]any{"expiry": nil}),
			wantParam: "/expiry", wantCause: "MANDATORY_IE_MISSING",
		},
		{
			name: "past expiry", body: withMembers(t, exampleReference(), map[string]any{"expiry": expiryIn(-time.Minute)}),
			wantParam: "/expiry", wantCause: "MANDATORY_IE_INCORRECT",
		},
		{
			name: "notifUri outside every role endpoint", wantParam: "/notifUri", wantCause: "MANDATORY_IE_INCORRECT",
			body: withMembers(t, exampleReference(), map[string]any{"notifUri": "http://127.0.0.1:9999/callbacks/upf"}),
		},
		{
			name: "missing SMF", body: exampleReference(), noTarget: true,
			wantParam: backend.TargetAPIRootHeader, wantCause: "MANDATORY_IE_MISSING",
		},
		{
			name: "missing notifId", body: withMembers(t, exampleReference(), map[string]any{"notifId": nil}),
			wantParam: "/notifId", wantCause: "MANDATORY_IE_MISSING",
		},
		{
			name: "body that does not decode", body: withMembers(t, exampleReference(), map[string]any{"pduSeId": "one"}),
			wantCause: "INVALID_MSG_FORMAT",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			smf := subscribingSMF(t, http.StatusNoContent)
			apiURL := startInternalAPI(t, goA())
			request := internalRequest{method: http.MethodPost, path: smfSubscriptions, contentType: jsonType, body: tc.body}
			if !tc.noTarget {
				request.headers = map[string]string{backend.TargetAPIRootHeader: smf.server.URL}
			}

			problem := decodeGoProblem(t, call(t, apiURL, request), http.StatusBadRequest)

			if problem.Cause != tc.wantCause || (tc.wantParam == "" && len(problem.InvalidParams) != 0) ||
				(tc.wantParam != "" && (len(problem.InvalidParams) != 1 || problem.InvalidParams[0].Param != tc.wantParam)) {
				t.Fatalf("problem = %+v", problem)
			}
			smf.assertIdle(t)
		})
	}
}

func TestSMFReferenceRenewalChangesOnlyTheExpiry(t *testing.T) {
	smf := subscribingSMF(t, http.StatusNoContent)
	apiURL := startInternalAPI(t, goA())
	reference := exampleReference()
	id := subID(t, createReference(t, apiURL, smf.server.URL, reference))
	renewal := withMembers(t, reference, map[string]any{"expiry": expiryIn(2 * time.Hour), "subId": id})

	cases := []struct {
		name       string
		id         string
		body       string
		wantStatus int
		wantParams []string
	}{
		{name: "new expiry", id: id, body: renewal, wantStatus: http.StatusOK},
		{
			name: "another member value", id: id, wantStatus: http.StatusBadRequest, wantParams: []string{"/dnn", "/repPeriod"},
			body: withMembers(t, renewal, map[string]any{"repPeriod": 60, "dnn": "ims"}),
		},
		{
			name: "missing expiry", id: id, wantStatus: http.StatusBadRequest, wantParams: []string{"/expiry"},
			body: withMembers(t, renewal, map[string]any{"expiry": nil}),
		},
		{name: "unknown reference", id: "unknown", body: renewal, wantStatus: http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := renewReference(t, apiURL, tc.id, tc.body)

			if tc.wantStatus == http.StatusOK {
				if response.status != http.StatusOK || response.source != backend.ResponseSourceGo {
					t.Fatalf("response = %d %s %s", response.status, response.source, response.body)
				}
				assertSameJSON(t, response.body, renewal)
				return
			}
			problem := decodeGoProblem(t, response, tc.wantStatus)
			if len(problem.InvalidParams) != len(tc.wantParams) {
				t.Fatalf("problem = %+v", problem)
			}
			for i, param := range tc.wantParams {
				if problem.InvalidParams[i].Param != param {
					t.Fatalf("problem = %+v", problem)
				}
			}
		})
	}
	smf.next(t)
	smf.assertIdle(t)
}

// The SMF subscription is deleted with the last reference; 204 and 404 from
// the SMF complete it, and another answer is only logged. In every case Go
// forgets the subscription, so the next reference subscribes again.
func TestTheLastDeletedReferenceDeletesTheSMFSubscription(t *testing.T) {
	for _, deleteStatus := range []int{http.StatusNoContent, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(deleteStatus), func(t *testing.T) {
			smf := subscribingSMF(t, deleteStatus)
			apiURL := startInternalAPI(t, goA())
			first := subID(t, createReference(t, apiURL, smf.server.URL, exampleReference()))
			second := subID(t, createReference(t, apiURL, smf.server.URL, exampleReference()))
			created := smf.next(t)
			deleteReference := func(id string) internalResponse {
				return call(t, apiURL, internalRequest{method: http.MethodDelete, path: smfSubscriptions + "/" + id})
			}

			if response := deleteReference(first); response.status != http.StatusNoContent ||
				response.source != backend.ResponseSourceGo {
				t.Fatalf("delete = %d %s", response.status, response.source)
			}
			smf.assertIdle(t)
			if response := deleteReference(second); response.status != http.StatusNoContent {
				t.Fatalf("delete = %d", response.status)
			}
			if request := smf.next(t); request.method != http.MethodDelete ||
				request.path != smfSubscriptions+"/1" || created.method != http.MethodPost {
				t.Fatalf("SMF received %s %s", request.method, request.path)
			}
			decodeGoProblem(t, deleteReference(second), http.StatusNotFound)
			subID(t, createReference(t, apiURL, smf.server.URL, exampleReference()))
			if request := smf.next(t); request.method != http.MethodPost {
				t.Fatalf("SMF received %s %s", request.method, request.path)
			}
		})
	}
}

// A relative Location of the SMF is resolved against the subscription request,
// so the delete of the last reference reaches the SMF.
func TestTheLastDeletedReferenceDeletesTheSMFSubscriptionLocatedByAPath(t *testing.T) {
	smf := newFakeSMF(t, answer{status: http.StatusCreated, location: relativeLocation}, http.StatusNoContent)
	apiURL := startInternalAPI(t, goA())
	id := subID(t, createReference(t, apiURL, smf.server.URL, exampleReference()))
	smf.next(t)

	response := call(t, apiURL, internalRequest{method: http.MethodDelete, path: smfSubscriptions + "/" + id})

	if response.status != http.StatusNoContent {
		t.Fatalf("delete = %d", response.status)
	}
	if request := smf.next(t); request.method != http.MethodDelete || request.path != smfSubscriptions+"/1" {
		t.Fatalf("SMF received %s %s", request.method, request.path)
	}
}

// A reference expires at its expiry, which a renewal moves: the SMF
// subscription of a reference that expires after the original expiry of a
// renewed one is deleted first, and the renewed one at its new expiry. The
// expiries are a second apart, so the order does not depend on how fast the
// requests run.
func TestReferencesExpireAtTheirLatestExpiry(t *testing.T) {
	smf := subscribingSMF(t, http.StatusNoContent)
	apiURL := startInternalAPI(t, goA())
	renewed := smfReference(pyAnLFA+"/callbacks/upf/1", "n1", expiryIn(time.Second), "30")
	renewedID := subID(t, createReference(t, apiURL, smf.server.URL, renewed))
	renewal := withMembers(t, renewed, map[string]any{"expiry": expiryIn(3 * time.Second)})
	if response := renewReference(t, apiURL, renewedID, renewal); response.status != http.StatusOK {
		t.Fatalf("renew = %d %s", response.status, response.body)
	}
	expiring := smfReference(pyAnLFA+"/callbacks/upf/2", "n2", expiryIn(2*time.Second), "60")
	expiringID := subID(t, createReference(t, apiURL, smf.server.URL, expiring))
	smf.next(t)
	smf.next(t)

	first, second := smf.next(t), smf.next(t)

	if first.method != http.MethodDelete || first.path != smfSubscriptions+"/2" ||
		second.method != http.MethodDelete || second.path != smfSubscriptions+"/1" {
		t.Fatalf("SMF received %s %s, then %s %s", first.method, first.path, second.method, second.path)
	}
	for id, body := range map[string]string{renewedID: renewed, expiringID: expiring} {
		late := withMembers(t, body, map[string]any{"expiry": expiryIn(time.Hour)})
		decodeGoProblem(t, renewReference(t, apiURL, id, late), http.StatusNotFound)
	}
}

// endSignalingBody is a request body that closes read once it has been read
// to its end.
type endSignalingBody struct {
	*strings.Reader
	read chan struct{}
}

func (b endSignalingBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		close(b.read)
	}
	return n, err
}

// createReferenceWith calls the creation handler of server directly with
// body, so that the test knows when Go has read the request.
func createReferenceWith(t *testing.T, server *backend.Server, ctx context.Context, smfAPIRoot string,
	body io.Reader,
) int {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:8090"+smfSubscriptions, body)
	c.Request.Header.Set("Content-Type", jsonType)
	c.Request.Header.Set(backend.TargetAPIRootHeader, smfAPIRoot)
	server.HandleCreateSMFSubscription(c)
	return recorder.Code
}

// Creations with the same match key run one at a time: a reference created
// while the SMF answers the first waits for it and shares its subscription.
// The SMF answers only after Go has read the second request; reading it
// leaves only steps without I/O before the creation, so a second
// subscription would reach the SMF within the wait below.
func TestConcurrentReferencesWithTheSameMatchKeySubscribeOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	posts, release := make(chan struct{}, 2), make(chan struct{})
	smf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts <- struct{}{}
		<-release
		w.Header().Set("Location", "http://"+r.Host+smfSubscriptions+"/1")
		w.WriteHeader(http.StatusCreated)
	}))
	defer smf.Close()
	var releaseOnce sync.Once
	releaseSMF := func() { releaseOnce.Do(func() { close(release) }) }
	// A failure below must not leave the SMF waiting, or closing it hangs.
	defer releaseSMF()
	server, err := backend.NewServer(goA(), "33333333-3333-4333-8333-333333333333",
		nwdaf_context.NewSMFSubscriptions(func(string) {}))
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	statuses := make(chan int, 2)
	go func() {
		statuses <- createReferenceWith(t, server, t.Context(), smf.URL, strings.NewReader(exampleReference()))
	}()
	<-posts
	second := endSignalingBody{Reader: strings.NewReader(exampleReference()), read: make(chan struct{})}
	go func() { statuses <- createReferenceWith(t, server, t.Context(), smf.URL, second) }()
	<-second.read

	select {
	case <-posts:
		t.Fatal("the second reference subscribed while the first subscription was in progress")
	case <-time.After(200 * time.Millisecond):
	}
	releaseSMF()

	for range 2 {
		if status := <-statuses; status != http.StatusCreated {
			t.Fatalf("create = %d", status)
		}
	}
	if len(posts) != 0 {
		t.Fatalf("the SMF received %d more subscriptions", len(posts))
	}
}

// A backend that stops waiting for its reference does not cancel the
// subscription in progress at the SMF: Go keeps it, so the next reference
// with the same match key shares it instead of subscribing again.
func TestSMFSubscriptionSurvivesTheBackendStoppingToWait(t *testing.T) {
	gin.SetMode(gin.TestMode)
	arrived, release := make(chan struct{}, 2), make(chan struct{})
	smf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-release
		w.Header().Set("Location", "http://"+r.Host+smfSubscriptions+"/1")
		w.WriteHeader(http.StatusCreated)
	}))
	defer smf.Close()
	server, err := backend.NewServer(goA(), "33333333-3333-4333-8333-333333333333",
		nwdaf_context.NewSMFSubscriptions(func(string) {}))
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	create := func(ctx context.Context) int {
		return createReferenceWith(t, server, ctx, smf.URL, strings.NewReader(exampleReference()))
	}
	ctx, stopWaiting := context.WithCancel(t.Context())
	first := make(chan int, 1)
	go func() { first <- create(ctx) }()

	<-arrived
	stopWaiting()
	close(release)

	if status := <-first; status != http.StatusCreated {
		t.Fatalf("first create = %d", status)
	}
	if status := create(t.Context()); status != http.StatusCreated || len(arrived) != 0 {
		t.Fatalf("second create = %d; the SMF received %d more subscriptions", status, len(arrived))
	}
}

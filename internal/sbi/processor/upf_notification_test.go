package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
)

const smfSubscriptionsPath = "/nsmf-event-exposure/v1/subscriptions"

// upfNotification is the UPF notification of architecture section 9.8 (B4)
// with correlationID. The UE address and the TrafficVolume strings that
// TS 29.564 requires are added; the example in section 9.8 lacks them.
func upfNotification(correlationID string) string {
	return `{"correlationId": "` + correlationID + `",
		"notificationItems": [{"eventType": "USER_DATA_USAGE_MEASURES", "supi": "imsi-466920000000001",
			"ueIpv4Addr": "10.60.0.1",
			"timeStamp": "2026-11-11T10:00:30Z", "startTime": "2026-11-11T10:00:00Z",
			"userDataUsageMeasurements": [{"volumeMeasurement":
				{"totalVolume": "13000 B", "ulVolume": "5000 B", "dlVolume": "8000 B"}}]}]}`
}

// upfReference is the local reference of architecture section 9.8 (B3) with
// the notifUri and notifId of a backend.
func upfReference(notifURI, notifID string) string {
	return `{"supi": "imsi-466920000000001", "pduSeId": 1, "dnn": "internet",
		"snssai": {"sst": 1, "sd": "010203"}, "nfId": "11111111-1111-4111-8111-111111111111",
		"notifId": "` + notifID + `", "notifUri": "` + notifURI + `",
		"eventSubs": [{"event": "UPF_EVENT", "upfEvents": [{"type": "USER_DATA_USAGE_MEASURES",
			"measurementTypes": ["VOLUME_MEASUREMENT"], "granularityOfMeasurement": "PER_SESSION"}]}],
		"notifMethod": "PERIODIC", "repPeriod": 30, "expiry": "` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`
}

// upfTestNWDAF is an NWDAF whose AnLF and MTLF backends each hold a local
// reference to one subscription at an SMF.
type upfTestNWDAF struct {
	processor   *Processor
	internalAPI *backend.Server
	anlf, mtlf  *backendRecorder
	smfRequests chan string
	// goNotifID is the notifId that Go gave the SMF.
	goNotifID string
	// references maps the notifId of each backend to its subId and body.
	references map[string][2]string
}

func newUPFTestNWDAF(t *testing.T, anlf, mtlf backendAnswer) *upfTestNWDAF {
	t.Helper()
	n := &upfTestNWDAF{
		anlf:        newBackendRecorder(t, anlf),
		mtlf:        newBackendRecorder(t, mtlf),
		smfRequests: make(chan string, 4),
		references:  map[string][2]string{},
	}
	smf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var subscription struct {
			NotifID string `json:"notifId"`
		}
		if r.Method == http.MethodPost && json.NewDecoder(r.Body).Decode(&subscription) == nil {
			n.goNotifID = subscription.NotifID
			w.Header().Set("Location", "http://"+r.Host+smfSubscriptionsPath+"/1")
			w.WriteHeader(http.StatusCreated)
		}
		n.smfRequests <- r.Method + " " + r.URL.Path
	}))
	t.Cleanup(smf.Close)
	cfg := forwardTestProcessor(n.anlf.server.URL, n.mtlf.server.URL).config()
	nfConsumer, err := consumer.NewConsumer(&testApp{cfg: cfg})
	if err != nil {
		t.Fatalf("NewConsumer() error = %v", err)
	}
	// The App gives the processor and the internal API the same SMF
	// subscriptions.
	store := nwdaf_context.NewSMFSubscriptions(nfConsumer.DeleteSMFSubscription)
	n.processor = NewProcessor(&testApp{cfg: cfg}, store)
	if n.internalAPI, err = backend.NewServer(cfg, "33333333-3333-4333-8333-333333333333", store); err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	for notifID, notifURI := range map[string]string{
		"anlf-notif": n.anlf.server.URL + "/callbacks/upf-event-exposure",
		"mtlf-notif": n.mtlf.server.URL + "/callbacks/upf/1?x=1",
	} {
		body := upfReference(notifURI, notifID)
		response := n.callInternalAPI(t, http.MethodPost, "", body, smf.URL)
		if response.Code != http.StatusCreated {
			t.Fatalf("create = %d %s", response.Code, response.Body)
		}
		location := response.Header().Get("Location")
		n.references[notifID] = [2]string{location[strings.LastIndex(location, "/")+1:], body}
	}
	if request := <-n.smfRequests; request != http.MethodPost+" "+smfSubscriptionsPath {
		t.Fatalf("SMF received %s", request)
	}
	return n
}

// callInternalAPI calls the internal API handler of an SMF reference request:
// a creation at the SMF smfAPIRoot without id, or a renewal of id.
func (n *upfTestNWDAF) callInternalAPI(
	t *testing.T,
	method, id, body, smfAPIRoot string,
) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(t.Context(), method, "http://127.0.0.1:8090"+smfSubscriptionsPath,
		bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", jsonType)
	if method == http.MethodPost {
		c.Request.Header.Set(backend.TargetAPIRootHeader, smfAPIRoot)
		n.internalAPI.HandleCreateSMFSubscription(c)
	} else {
		c.Params = gin.Params{{Key: "id", Value: id}}
		n.internalAPI.HandleRenewSMFSubscription(c)
	}
	c.Writer.WriteHeaderNow()
	return recorder
}

// distribute calls DistributeUPFNotification as the SBI route
// "/nnwdaf-callback/v1/upf-event-exposure" does for a UPF request whose
// context is ctx.
func (n *upfTestNWDAF) distribute(ctx context.Context, notification string) (int, int32) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, backend.UPFNotificationPath,
		bytes.NewBufferString(notification))
	c.Request.Header.Set("Content-Type", jsonType)
	problem := n.processor.DistributeUPFNotification(c, []byte(notification))
	c.Writer.WriteHeaderNow()
	if problem != nil {
		return recorder.Code, problem.Status
	}
	return recorder.Code, 0
}

// referenceExists renews the reference of the backend notifID.
func (n *upfTestNWDAF) referenceExists(t *testing.T, notifID string) bool {
	t.Helper()
	reference := n.references[notifID]
	status := n.callInternalAPI(t, http.MethodPut, reference[0], reference[1], "").Code
	if status != http.StatusOK && status != http.StatusNotFound {
		t.Fatalf("renew %s = %d", notifID, status)
	}
	return status == http.StatusOK
}

// smfSubscriptionDeleted reports whether the SMF has received the DELETE of
// the subscription and nothing else since its creation.
func (n *upfTestNWDAF) smfSubscriptionDeleted(t *testing.T) bool {
	t.Helper()
	select {
	case request := <-n.smfRequests:
		if request != http.MethodDelete+" "+smfSubscriptionsPath+"/1" {
			t.Fatalf("SMF received %s", request)
		}
		return true
	default:
		return false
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

// Architecture section 9.5: each reference receives the notification with
// its own notifId as correlationId; a backend that answers 404 loses its
// reference, another failure is only logged, and the SMF subscription is
// deleted with the last reference.
func TestUPFNotificationReachesEveryReferenceWithItsNotifID(t *testing.T) {
	cases := []struct {
		name                   string
		anlfStatus, mtlfStatus int
		wantAnLF, wantMTLF     bool
	}{
		{name: "both accept", anlfStatus: 204, mtlfStatus: 204, wantAnLF: true, wantMTLF: true},
		{name: "AnLF does not know it", anlfStatus: 404, mtlfStatus: 204, wantMTLF: true},
		{name: "AnLF fails", anlfStatus: 500, mtlfStatus: 204, wantAnLF: true, wantMTLF: true},
		{name: "neither knows it", anlfStatus: 404, mtlfStatus: 404},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := newUPFTestNWDAF(t, backendAnswer{status: tc.anlfStatus}, backendAnswer{status: tc.mtlfStatus})

			status, problem := n.distribute(t.Context(), upfNotification(n.goNotifID))

			if status != http.StatusNoContent || problem != 0 {
				t.Fatalf("response = %d, problem %d", status, problem)
			}
			if n.anlf.path != "/callbacks/upf-event-exposure" || n.mtlf.path != "/callbacks/upf/1" ||
				n.mtlf.query != "x=1" || n.anlf.contentType != jsonType {
				t.Fatalf("backends received %s and %s?%s", n.anlf.path, n.mtlf.path, n.mtlf.query)
			}
			assertSameJSON(t, n.anlf.body, upfNotification("anlf-notif"))
			assertSameJSON(t, n.mtlf.body, upfNotification("mtlf-notif"))
			anlf, mtlf := n.referenceExists(t, "anlf-notif"), n.referenceExists(t, "mtlf-notif")
			if anlf != tc.wantAnLF || mtlf != tc.wantMTLF || n.smfSubscriptionDeleted(t) != (!anlf && !mtlf) {
				t.Fatalf("references: AnLF %v, MTLF %v", anlf, mtlf)
			}
		})
	}
}

// A notification of no shared subscription is not found, and one that does
// not decode or lacks notificationItems is answered 400; none is distributed.
func TestUPFNotificationsGoDoesNotDistribute(t *testing.T) {
	cases := []struct {
		name         string
		notification func(goNotifID string) string
		wantStatus   int32
	}{
		{
			name:         "unknown correlationId",
			notification: func(string) string { return upfNotification("unknown") },
			wantStatus:   http.StatusNotFound,
		},
		{
			name:         "without notificationItems",
			notification: func(id string) string { return `{"correlationId":"` + id + `"}` },
			wantStatus:   http.StatusBadRequest,
		},
		{name: "not an object", notification: func(string) string { return `[]` }, wantStatus: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			accept := backendAnswer{status: http.StatusNoContent}
			n := newUPFTestNWDAF(t, accept, accept)

			status, problem := n.distribute(t.Context(), tc.notification(n.goNotifID))

			if problem != tc.wantStatus || n.anlf.body != nil || n.mtlf.body != nil {
				t.Fatalf("response = %d, problem %d; backends received %s and %s", status, problem, n.anlf.body,
					n.mtlf.body)
			}
		})
	}
}

// The UPF waits only a few seconds for the answer (architecture section
// 9.5): once the first backend has the notification, the UPF stops waiting,
// and the other reference still receives it.
func TestUPFNotificationReachesEveryReferenceAfterTheUPFStopsWaiting(t *testing.T) {
	arrived, release := make(chan struct{}, 2), make(chan struct{})
	slow := backendAnswer{status: http.StatusNoContent, arrived: arrived, release: release}
	n := newUPFTestNWDAF(t, slow, slow)
	ctx, stopWaiting := context.WithCancel(t.Context())
	distributed := make(chan int, 1)
	go func() {
		status, _ := n.distribute(ctx, upfNotification(n.goNotifID))
		distributed <- status
	}()

	<-arrived
	stopWaiting()
	close(release)

	if status := <-distributed; status != http.StatusNoContent || n.anlf.body == nil || n.mtlf.body == nil {
		t.Fatalf("response = %d; backends received %s and %s", status, n.anlf.body, n.mtlf.body)
	}
}

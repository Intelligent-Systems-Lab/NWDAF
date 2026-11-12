package message_test

import (
	"testing"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/openapi/models"
)

type requestCase struct {
	name  string
	check func([]byte) *models.ProblemDetails
	body  string
	// wantCause is empty when the body is accepted.
	wantCause  string
	wantParams []string
}

// D25: a request or notification is decoded and checked for the members
// that its OpenAPI marks required, and for nothing else.
func requestCases() []requestCase {
	missing, invalid := message.CauseMandatoryIEMissing, message.CauseInvalidMsgFormat
	return []requestCase{
		{
			name: "unknown members and enumeration values", check: message.EventsSubscription.Check,
			body: `{"eventSubscriptions":[{"event":"FUTURE_EVENT","futureMember":[1]}],` +
				`"evtReq":{"notifMethod":"FUTURE_METHOD"},"futureMember":{}}`,
		},
		{name: "not JSON", check: message.MonitorNotification.Check, body: `{`, wantCause: invalid},
		{name: "not an object", check: message.TrainingSubscriptionPatch.Check, body: `[]`, wantCause: invalid},
		{
			name: "member of the wrong type", check: message.MonitorSubscription.Check,
			body: `{"modelIds":["1"],"notificationUri":"http://c.example/cb","notifCorrId":"c1"}`, wantCause: invalid,
		},
		{
			name: "every missing member is listed", check: message.TrainingSubscription.Check,
			body: `{"notifUri":"http://c.example/cb"}`, wantCause: missing,
			wantParams: []string{"/mLEventSubscs", "/notifCorreId"},
		},
		{
			name: "missing member of an item", check: message.ProvisionNotifications.Check,
			body:      `[{"subscriptionId":"s1","eventNotifs":[]},{"eventNotifs":[]}]`,
			wantCause: missing, wantParams: []string{"/1/subscriptionId"},
		},
		{
			// Neither the NOTE 1 of TS 29.520 table 5.5.6.2.8-1 nor a
			// candidate member is checked (D19, D25).
			name: "training notification with only candidate members", check: message.TrainingNotification.Check,
			body: `{"notifCorreId":"c1","flTopologyReport":{"nfInstanceId":"10000000-0000-4000-8000-000000000001"}}`,
		},
		{
			// suppFeats is conditional in TS 29.520 table 5.4.6.2.2-1.
			name: "provision subscription without suppFeats", check: message.ProvisionSubscription.Check,
			body: `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],"notifUri":"not a URI"}`,
		},
		{
			name: "UPF notification without notificationItems", check: message.UPFNotification.Check,
			body: `{"correlationId":"c1"}`, wantCause: missing, wantParams: []string{"/notificationItems"},
		},
	}
}

func TestRequestsAreDecodedAndCheckedForRequiredMembers(t *testing.T) {
	for _, tc := range requestCases() {
		t.Run(tc.name, func(t *testing.T) {
			problem := tc.check([]byte(tc.body))

			if tc.wantCause == "" {
				if problem != nil {
					t.Fatalf("Check() = %+v", problem)
				}
				return
			}
			if problem == nil || problem.Status != 400 || problem.Cause != tc.wantCause ||
				len(problem.InvalidParams) != len(tc.wantParams) {
				t.Fatalf("Check() = %+v, want %s %v", problem, tc.wantCause, tc.wantParams)
			}
			for i, param := range tc.wantParams {
				if problem.InvalidParams[i].Param != param {
					t.Fatalf("invalidParams = %+v, want %v", problem.InvalidParams, tc.wantParams)
				}
			}
		})
	}
}

// A response is only decoded: a missing required member is accepted.
func TestResponsesAreOnlyDecoded(t *testing.T) {
	registration := message.MonitorRegistration
	if err := registration.DecodeResponse("application/json", []byte(`{"consumerId":"c"}`)); err != nil {
		t.Fatalf("DecodeResponse() of a body without modelId = %v", err)
	}
	if registration.DecodeResponse("application/json", []byte(`{"modelId":"1"}`)) == nil {
		t.Fatal("DecodeResponse() of a body that does not decode = nil")
	}
	if registration.DecodeResponse("text/plain", []byte(`{"modelId":1}`)) == nil {
		t.Fatal("DecodeResponse() of a text/plain body = nil")
	}
}

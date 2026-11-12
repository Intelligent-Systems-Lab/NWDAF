package sbi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/free5gc/nwdaf/pkg/factory"
)

type inboundCase struct {
	name      string
	method    string
	path      string
	mediaType string
	body      string
	// wantStatus is 0 when the request is forwarded as received.
	wantStatus int
	wantCause  string
	wantParam  string
}

// inboundCases are external requests against D25 and TS 29.500 section
// 5.2.7.2: Go decodes them and checks the members that their OpenAPI marks
// required, and nothing else.
func inboundCases() []inboundCase {
	trainings := factory.NwdafMLModelTrainingResURIPrefix + "/subscriptions"
	events := factory.NwdafEventsSubResUriPrefix + "/subscriptions"
	return []inboundCase{
		{
			name: "candidate members and an unknown member are forwarded", method: http.MethodPost, path: trainings,
			body: strings.Replace(apiCandidateTrainingBody(), `"mlCorreId"`, `"futureField":{"a":1},"mlCorreId"`, 1),
		},
		{
			// C-04: a missing mandatory member is MANDATORY_IE_MISSING.
			name: "missing notifCorreId", method: http.MethodPost, path: trainings,
			body:       strings.Replace(apiCandidateTrainingBody(), `"notifCorreId":"candidate-client-a",`, "", 1),
			wantStatus: http.StatusBadRequest, wantCause: "MANDATORY_IE_MISSING", wantParam: "/notifCorreId",
		},
		{
			name: "member of the wrong type", method: http.MethodPost, path: trainings,
			body: strings.Replace(apiCandidateTrainingBody(), `"notifCorreId":"candidate-client-a"`,
				`"notifCorreId":1`, 1),
			wantStatus: http.StatusBadRequest, wantCause: "INVALID_MSG_FORMAT",
		},
		{
			name: "patch that is not an object", method: http.MethodPatch, path: trainings + "/s1",
			mediaType: mergePatchMediaType, body: `[{"roundInd":1}]`,
			wantStatus: http.StatusBadRequest, wantCause: "INVALID_MSG_FORMAT",
		},
		{
			name: "patch with application/json", method: http.MethodPatch, path: trainings + "/s1",
			body: `{"roundInd":1}`, wantStatus: http.StatusUnsupportedMediaType,
		},
		{
			// Conditional members, such as evtReq and supportedFeatures, are
			// not checked (D25).
			name: "Events subscription with only its required member", method: http.MethodPost, path: events,
			body: `{"eventSubscriptions":[{"event":"FUTURE_EVENT"}]}`,
		},
		{
			name: "Events subscription without eventSubscriptions", method: http.MethodPost, path: events,
			body:       `{"notificationURI":"http://consumer.example/cb","supportedFeatures":"0"}`,
			wantStatus: http.StatusBadRequest, wantCause: "MANDATORY_IE_MISSING", wantParam: "/eventSubscriptions",
		},
		{
			name: "provision without suppFeats", method: http.MethodPost, body: apiProvisionUpdateBody,
			path: factory.NwdafMLModelProvisionResURIPrefix + "/subscriptions",
		},
	}
}

// External requests that do not decode or lack a required member are
// answered 400 with the cause of TS 29.500 table 5.2.7.2-1 and are not
// forwarded; the others are forwarded as received (D10, D25).
func TestExternalRequestsAreDecodedAndCheckedForRequiredMembers(t *testing.T) {
	for _, test := range inboundCases() {
		t.Run(test.name, func(t *testing.T) {
			anlf, mtlf := newTestBackend(t, http.StatusNoContent, ""), newTestBackend(t, http.StatusNoContent, "")
			server := newTestSBI(t, anlf.server.URL, mtlf.server.URL)
			mediaType := test.mediaType
			if mediaType == "" {
				mediaType = jsonMediaType
			}

			response := serve(t, server, test.method, test.path, mediaType, test.body)

			anlfRequests, anlfBodies := anlf.received()
			mtlfRequests, mtlfBodies := mtlf.received()
			forwarded := append(append([]string(nil), anlfBodies...), mtlfBodies...)
			if test.wantStatus == 0 {
				if len(forwarded) != 1 || forwarded[0] != test.body {
					t.Fatalf("forwarded %v; response %d %s", forwarded, response.Code, response.Body)
				}
				return
			}
			problem := decodeProblemDetailsResponse(t, response)
			if len(anlfRequests)+len(mtlfRequests) != 0 || response.Code != test.wantStatus ||
				problem.Cause != test.wantCause {
				t.Fatalf("forwarded %v; status=%d problem=%+v", forwarded, response.Code, problem)
			}
			if test.wantParam != "" && (len(problem.InvalidParams) == 0 || problem.InvalidParams[0].Param != test.wantParam) {
				t.Fatalf("invalidParams = %+v, want %s first", problem.InvalidParams, test.wantParam)
			}
			acceptPatch := response.Header().Get("Accept-Patch")
			if test.wantStatus == http.StatusUnsupportedMediaType && acceptPatch != mergePatchMediaType {
				t.Fatalf("Accept-Patch = %q", acceptPatch)
			}
		})
	}
}

func apiCandidateTrainingBody() string {
	return `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{},"modelInterInfo":"bundle-v1"}],` +
		`"notifUri":"http://server.example/training-callback","notifCorreId":"candidate-client-a",` +
		`"suppFeats":"4","mlCorreId":"hierarchical-fl-001","mLPreFlag":true,` +
		`"mLModelTrainInfos":[{"dataAvReq":{"inpEvents":[{"upfEvent":"USER_DATA_USAGE_TRENDS"}]},` +
		`"timeAvReq":"PT5M"}],"mLTrainRepInfo":{"maxResTime":60},` +
		`"flTopology":{"nfInstanceId":"10000000-0000-4000-8000-000000000001","children":[]}}`
}

package sbi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/openapi/models"
)

type inboundCase struct {
	name      string
	method    string
	mediaType string
	body      string
	handle    func(*Server, *gin.Context)
	// wantStatus is 0 when the request is forwarded as received.
	wantStatus int
	wantCause  string
	wantParam  string
}

// inboundCases are external requests against TS 29.520 and TS 29.500
// section 5.2.7.2 (architecture section 5).
func inboundCases() []inboundCase {
	create := (*Server).HandleCreateMLModelTraining
	patch := (*Server).HandlePatchMLModelTraining
	periodic := strings.Replace(apiCandidateTrainingBody(), `"mLPreFlag":true,`,
		`"mLPreFlag":true,"eventReq":{"notifMethod":"PERIODIC","repPeriod":10},`, 1)
	return []inboundCase{
		{
			name: "candidate members and an unknown member are forwarded", method: http.MethodPost,
			body:   strings.Replace(apiCandidateTrainingBody(), `"mlCorreId"`, `"futureField":{"a":1},"mlCorreId"`, 1),
			handle: create,
		},
		{
			// C-01: without eventReq, notifMethod is ON_EVENT_DETECTION.
			name: "report information without eventReq", method: http.MethodPost, body: apiCandidateTrainingBody(),
			handle: create,
		},
		{
			name: "report information with a periodic notifMethod", method: http.MethodPost, body: periodic,
			handle: create, wantStatus: http.StatusBadRequest, wantCause: "INVALID_MSG_FORMAT",
			wantParam: "/mLTrainRepInfo",
		},
		{
			// C-04: a missing mandatory member is MANDATORY_IE_MISSING.
			name: "missing notifCorreId", method: http.MethodPost,
			body:   strings.Replace(apiCandidateTrainingBody(), `"notifCorreId":"candidate-client-a",`, "", 1),
			handle: create, wantStatus: http.StatusBadRequest, wantCause: "MANDATORY_IE_MISSING",
			wantParam: "/notifCorreId",
		},
		{
			name: "negative roundInd", method: http.MethodPatch, mediaType: mergePatchMediaType,
			body: `{"roundInd":-1}`, handle: patch,
			wantStatus: http.StatusBadRequest, wantCause: "INVALID_MSG_FORMAT", wantParam: "/roundInd",
		},
		{
			name: "patch of report information with eventReq unchanged", method: http.MethodPatch,
			mediaType: mergePatchMediaType, body: `{"mLTrainRepInfo":{"maxResTime":60}}`, handle: patch,
		},
		{
			name: "Events subscription with an unknown event", method: http.MethodPost,
			body: `{"notificationURI":"http://consumer.example/cb","evtReq":{"notifMethod":"ONE_TIME"},` +
				`"eventSubscriptions":[{"event":"FUTURE_EVENT"}],"supportedFeatures":"0"}`,
			handle: (*Server).HandleCreateSubscription,
		},
		{
			name: "Events subscription without evtReq", method: http.MethodPost,
			body:   `{"notificationURI":"http://consumer.example/cb","eventSubscriptions":[{"event":"NF_LOAD"}]}`,
			handle: (*Server).HandleCreateSubscription, wantStatus: http.StatusBadRequest,
			wantCause: "MANDATORY_IE_MISSING", wantParam: "/evtReq",
		},
		{
			name: "provision with a malformed model address", method: http.MethodPost,
			body: `{"mLEventSubscs":[{"mLEvent":"NF_LOAD","mLEventFilter":{}}],"notifUri":"http://c/cb",` +
				`"mLEventNotifs":[{"event":"NF_LOAD","mLFileAddr":{}}]}`,
			handle: (*Server).HandleCreateMLModelProvision, wantStatus: http.StatusBadRequest,
			wantCause: "MANDATORY_IE_MISSING", wantParam: "/mLEventNotifs/0/mLFileAddr",
		},
		{
			name: "patch with application/json", method: http.MethodPatch, body: `{"roundInd":1}`, handle: patch,
			wantStatus: http.StatusUnsupportedMediaType,
		},
		// TS 29.520 tables 5.1.6.2.2-1, 5.4.6.2.2-1 and 5.5.6.2.2-1: the POST
		// that creates a subscription supplies its supported features; an
		// update need not.
		{
			name: "Events subscription without supportedFeatures", method: http.MethodPost,
			body: `{"notificationURI":"http://consumer.example/cb","evtReq":{"notifMethod":"ONE_TIME"},` +
				`"eventSubscriptions":[{"event":"NF_LOAD"}]}`,
			handle: (*Server).HandleCreateSubscription, wantStatus: http.StatusBadRequest,
			wantCause: "MANDATORY_IE_MISSING", wantParam: "/supportedFeatures",
		},
		{
			name: "provision without suppFeats", method: http.MethodPost, body: apiProvisionUpdateBody,
			handle: (*Server).HandleCreateMLModelProvision, wantStatus: http.StatusBadRequest,
			wantCause: "MANDATORY_IE_MISSING", wantParam: "/suppFeats",
		},
		{
			name: "provision update without suppFeats", method: http.MethodPut, body: apiProvisionUpdateBody,
			handle: (*Server).HandleReplaceMLModelProvision,
		},
		{
			name: "training without suppFeats", method: http.MethodPost,
			body:   strings.Replace(apiCandidateTrainingBody(), `"suppFeats":"4",`, "", 1),
			handle: create, wantStatus: http.StatusBadRequest, wantCause: "MANDATORY_IE_MISSING", wantParam: "/suppFeats",
		},
	}
}

// External requests that do not conform are answered 400 with the cause and
// the member of TS 29.500 table 5.2.7.2-1 and are not forwarded; conforming
// requests are forwarded as received (D10).
func TestExternalRequestsAreCheckedAgainstTheirSpecification(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range inboundCases() {
		t.Run(test.name, func(t *testing.T) {
			mediaType := test.mediaType
			if mediaType == "" {
				mediaType = jsonMediaType
			}
			stub := &apiMLModelProcessorStub{}
			recorder := httptest.NewRecorder()
			ginContext, _ := gin.CreateTestContext(recorder)
			ginContext.Request = httptest.NewRequestWithContext(t.Context(), test.method, "/subscriptions",
				strings.NewReader(test.body))
			ginContext.Request.Header.Set("Content-Type", mediaType)
			test.handle(&Server{processor: stub}, ginContext)
			ginContext.Writer.WriteHeaderNow()

			if test.wantStatus == 0 {
				if !stub.called || string(stub.body) != test.body {
					t.Fatalf("forwarded=%v body=%s; response %d %s", stub.called, stub.body, recorder.Code, recorder.Body)
				}
				return
			}
			assertInboundProblem(t, recorder, stub, test)
		})
	}
}

func assertInboundProblem(
	t *testing.T, recorder *httptest.ResponseRecorder, stub *apiMLModelProcessorStub, test inboundCase,
) {
	t.Helper()
	var problem models.ProblemDetails
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if stub.called || recorder.Code != test.wantStatus ||
		recorder.Header().Get("Content-Type") != util.ProblemJSONContentType || problem.Cause != test.wantCause {
		t.Fatalf("forwarded=%v status=%d problem=%+v", stub.called, recorder.Code, problem)
	}
	if test.wantParam != "" && (len(problem.InvalidParams) == 0 || problem.InvalidParams[0].Param != test.wantParam) {
		t.Fatalf("invalidParams = %+v, want %s first", problem.InvalidParams, test.wantParam)
	}
	if test.wantStatus == http.StatusUnsupportedMediaType && recorder.Header().Get("Accept-Patch") != mergePatchMediaType {
		t.Fatalf("Accept-Patch = %q", recorder.Header().Get("Accept-Patch"))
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

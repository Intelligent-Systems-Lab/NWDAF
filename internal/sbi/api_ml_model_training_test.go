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

// inboundCases are external requests against D25 and TS 29.500 section
// 5.2.7.2: Go decodes them and checks the members that their OpenAPI marks
// required, and nothing else.
func inboundCases() []inboundCase {
	create := (*Server).HandleCreateMLModelTraining
	patch := (*Server).HandlePatchMLModelTraining
	return []inboundCase{
		{
			name: "candidate members and an unknown member are forwarded", method: http.MethodPost,
			body:   strings.Replace(apiCandidateTrainingBody(), `"mlCorreId"`, `"futureField":{"a":1},"mlCorreId"`, 1),
			handle: create,
		},
		{
			// C-04: a missing mandatory member is MANDATORY_IE_MISSING.
			name: "missing notifCorreId", method: http.MethodPost,
			body:   strings.Replace(apiCandidateTrainingBody(), `"notifCorreId":"candidate-client-a",`, "", 1),
			handle: create, wantStatus: http.StatusBadRequest, wantCause: "MANDATORY_IE_MISSING",
			wantParam: "/notifCorreId",
		},
		{
			name: "member of the wrong type", method: http.MethodPost,
			body:   strings.Replace(apiCandidateTrainingBody(), `"notifCorreId":"candidate-client-a"`, `"notifCorreId":1`, 1),
			handle: create, wantStatus: http.StatusBadRequest, wantCause: "INVALID_MSG_FORMAT",
		},
		{
			name: "patch that is not an object", method: http.MethodPatch, mediaType: mergePatchMediaType,
			body: `[{"roundInd":1}]`, handle: patch, wantStatus: http.StatusBadRequest, wantCause: "INVALID_MSG_FORMAT",
		},
		{
			name: "patch with application/json", method: http.MethodPatch, body: `{"roundInd":1}`, handle: patch,
			wantStatus: http.StatusUnsupportedMediaType,
		},
		{
			// Conditional members, such as evtReq and supportedFeatures, are
			// not checked (D25).
			name: "Events subscription with only its required member", method: http.MethodPost,
			body:   `{"eventSubscriptions":[{"event":"FUTURE_EVENT"}]}`,
			handle: (*Server).HandleCreateSubscription,
		},
		{
			name: "Events subscription without eventSubscriptions", method: http.MethodPost,
			body:   `{"notificationURI":"http://consumer.example/cb","supportedFeatures":"0"}`,
			handle: (*Server).HandleCreateSubscription, wantStatus: http.StatusBadRequest,
			wantCause: "MANDATORY_IE_MISSING", wantParam: "/eventSubscriptions",
		},
		{
			name: "provision without suppFeats", method: http.MethodPost, body: apiProvisionUpdateBody,
			handle: (*Server).HandleCreateMLModelProvision,
		},
	}
}

// External requests that do not decode or lack a required member are
// answered 400 with the cause of TS 29.500 table 5.2.7.2-1 and are not
// forwarded; the others are forwarded as received (D10, D25).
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

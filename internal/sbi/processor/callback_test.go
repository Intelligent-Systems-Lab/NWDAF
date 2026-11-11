package processor

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/openapi/models"
)

const (
	monitorCallbackPath = "/nnwdaf-callback/v1/mtlf/nnwdaf-mlmodelmonitor/callbacks/monitor/" +
		"5f0c2a9e-7d1b-4c3a-9e2f-1a2b3c4d5e6f"
	monitorNotification = `{"notifCorrId": "5f0c2a9e-7d1b-4c3a-9e2f-1a2b3c4d5e6f",
		"modelAccuInfos": [{"modelId": 1, "deviation": 0.12}]}`
)

// forwardCallback calls ForwardCallback as the SBI route
// "/nnwdaf-callback/v1/:role/:apiName/*rest" does for target.
func forwardCallback(
	t *testing.T,
	processor *Processor,
	role, apiName, target, body string,
) (*httptest.ResponseRecorder, *models.ProblemDetails) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", jsonType)
	c.Params = gin.Params{{Key: "role", Value: role}, {Key: "apiName", Value: apiName}}
	problem := processor.ForwardCallback(c, []byte(body))
	c.Writer.WriteHeaderNow()
	return recorder, problem
}

// Architecture section 9.8, B10: Go-C forwards the Monitor notification on
// its callback to POST {MTLF endpoint}{rest} and returns the backend answer.
func TestForwardCallbackPostsToTheRoleEndpointAndRest(t *testing.T) {
	mtlf := newBackendRecorder(t, backendAnswer{status: http.StatusNoContent})
	processor := forwardTestProcessor("", mtlf.server.URL)

	response, problem := forwardCallback(t, processor, "mtlf", "nnwdaf-mlmodelmonitor",
		monitorCallbackPath+"?retry=1", monitorNotification)

	if problem != nil {
		t.Fatalf("ForwardCallback() problem = %+v", problem)
	}
	if mtlf.method != http.MethodPost || mtlf.path != "/callbacks/monitor/5f0c2a9e-7d1b-4c3a-9e2f-1a2b3c4d5e6f" ||
		mtlf.query != "retry=1" || mtlf.contentType != jsonType || string(mtlf.body) != monitorNotification {
		t.Fatalf("backend received %s %s?%s %q %s", mtlf.method, mtlf.path, mtlf.query, mtlf.contentType, mtlf.body)
	}
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("response = %d %s", response.Code, response.Body)
	}
}

func TestForwardCallbackRejectsWhatGoDidNotWrite(t *testing.T) {
	cases := []struct {
		name       string
		role       string
		apiName    string
		body       string
		wantStatus int32
	}{
		{name: "role not configured", role: "anlf", apiName: "nnwdaf-mlmodelmonitor", wantStatus: 404},
		{name: "unknown role", role: "dccf", apiName: "nnwdaf-mlmodelmonitor", wantStatus: 404},
		{name: "API without a Go callback", role: "mtlf", apiName: "nnwdaf-eventssubscription", wantStatus: 404},
		{
			name: "notification that does not conform", role: "mtlf", apiName: "nnwdaf-mlmodelmonitor",
			body: `{"modelAccuInfos":[{"modelId":1,"deviation":0.12}]}`, wantStatus: 400,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mtlf := newBackendRecorder(t, backendAnswer{status: http.StatusNoContent})
			processor := forwardTestProcessor("", mtlf.server.URL)
			body := tc.body
			if body == "" {
				body = monitorNotification
			}

			_, problem := forwardCallback(t, processor, tc.role, tc.apiName,
				"/nnwdaf-callback/v1/"+tc.role+"/"+tc.apiName+"/callbacks/monitor/1", body)

			if problem == nil || problem.Status != tc.wantStatus || mtlf.method != "" {
				t.Fatalf("problem = %+v, backend received %s %s", problem, mtlf.method, mtlf.path)
			}
		})
	}
}

func TestForwardCallbackAnswersSystemFailureForNonconformingResponse(t *testing.T) {
	mtlf := newBackendRecorder(t, backendAnswer{status: http.StatusOK, contentType: jsonType, body: `{}`})
	processor := forwardTestProcessor("", mtlf.server.URL)

	_, problem := forwardCallback(t, processor, "mtlf", "nnwdaf-mlmodelmonitor", monitorCallbackPath,
		monitorNotification)

	if problem == nil || problem.Status != http.StatusInternalServerError || problem.Cause != "SYSTEM_FAILURE" {
		t.Fatalf("problem = %+v", problem)
	}
}

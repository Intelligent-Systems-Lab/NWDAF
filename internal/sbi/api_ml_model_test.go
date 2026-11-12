package sbi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/free5gc/nwdaf/pkg/factory"
)

func TestMLModelRouteMatricesMatchRelease18Methods(t *testing.T) {
	t.Parallel()

	server := &Server{}
	assertRoutes := func(routes []Route, expected map[string]string) {
		t.Helper()
		if len(routes) != len(expected) {
			t.Fatalf("route count = %d, want %d", len(routes), len(expected))
		}
		for _, route := range routes {
			key := route.Method + " " + route.Pattern
			if _, found := expected[key]; !found {
				t.Fatalf("unexpected route %s", key)
			}
			delete(expected, key)
		}
	}
	assertRoutes(server.getMLModelProvisionRoutes(), map[string]string{
		"POST /subscriptions":                   "create",
		"PUT /subscriptions/:subscriptionId":    "replace",
		"DELETE /subscriptions/:subscriptionId": "delete",
	})
	assertRoutes(server.getMLModelMonitorRoutes(), map[string]string{
		"POST /registrations":                   "create registration",
		"DELETE /registrations/:registrationId": "delete registration",
		"POST /subscriptions":                   "create subscription",
		"PUT /subscriptions/:subscriptionId":    "replace subscription",
		"DELETE /subscriptions/:subscriptionId": "delete subscription",
	})
}

const (
	apiEventsBody = `{"eventSubscriptions":[{"event":"UE_COMMUNICATION","tgtUe":{"supis":["imsi-466920000000001"]}}],` +
		`"notificationURI":"http://consumer.example/callback","futureField":1}`
	apiProvisionBody = `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
		`"notifUri":"http://consumer.example/callback","suppFeats":"0","futureField":{"release":18}}`
	apiProvisionUpdateBody = `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` +
		`"notifUri":"http://consumer.example/callback"}`
	apiRegistrationBody = `{"modelId":7,"consumerId":"44444444-4444-4444-8444-444444444444"}`
	apiMonitorBody      = `{"modelIds":[1],"notificationUri":"http://consumer.example/callback",` +
		`"notifCorrId":"corr-1"}`
)

// Each external operation reaches the endpoint of the role that provides it
// (architecture section 3.1, D7) with its method, path and body unchanged,
// and the backend answer comes back.
func TestExternalOperationsReachTheRoleThatProvidesThem(t *testing.T) {
	const (
		events    = factory.NwdafEventsSubResUriPrefix + "/subscriptions"
		provision = factory.NwdafMLModelProvisionResURIPrefix + "/subscriptions"
		registers = factory.NwdafMLModelMonitorResURIPrefix + "/registrations"
		monitors  = factory.NwdafMLModelMonitorResURIPrefix + "/subscriptions"
		trainings = factory.NwdafMLModelTrainingResURIPrefix + "/subscriptions"
	)
	training := apiCandidateTrainingBody()
	tests := []struct {
		method, path, body string
		mediaType          string
		toMTLF             bool
	}{
		{method: http.MethodPost, path: events, body: apiEventsBody},
		{method: http.MethodPut, path: events + "/s1", body: apiEventsBody},
		{method: http.MethodDelete, path: events + "/s1"},
		{method: http.MethodPost, path: provision, body: apiProvisionBody, toMTLF: true},
		{method: http.MethodPut, path: provision + "/s1", body: apiProvisionUpdateBody, toMTLF: true},
		{method: http.MethodDelete, path: provision + "/s1", toMTLF: true},
		{method: http.MethodPost, path: registers, body: apiRegistrationBody, toMTLF: true},
		{method: http.MethodDelete, path: registers + "/r1", toMTLF: true},
		{method: http.MethodPost, path: monitors, body: apiMonitorBody, mediaType: "application/json; charset=utf-8"},
		{method: http.MethodPut, path: monitors + "/s1", body: apiMonitorBody},
		{method: http.MethodDelete, path: monitors + "/s1"},
		{method: http.MethodPost, path: trainings, body: training, toMTLF: true},
		{method: http.MethodPut, path: trainings + "/s1", body: training, toMTLF: true},
		{
			method: http.MethodPatch, path: trainings + "/s1", body: `{"flTopology":{"policy":{}}}`,
			mediaType: mergePatchMediaType, toMTLF: true,
		},
		{method: http.MethodDelete, path: trainings + "/s1", toMTLF: true},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			anlf, mtlf := newTestBackend(t, http.StatusNoContent, ""), newTestBackend(t, http.StatusNoContent, "")
			server := newTestSBI(t, anlf.server.URL, mtlf.server.URL)
			mediaType := test.mediaType
			if mediaType == "" && test.body != "" {
				mediaType = jsonMediaType
			}

			response := serve(t, server, test.method, test.path, mediaType, test.body)

			reached, idle := anlf, mtlf
			if test.toMTLF {
				reached, idle = mtlf, anlf
			}
			requests, bodies := reached.received()
			if idleRequests, _ := idle.received(); len(idleRequests) != 0 {
				t.Fatalf("the other role received %v", idleRequests)
			}
			if response.Code != http.StatusNoContent || len(requests) != 1 ||
				requests[0] != test.method+" "+test.path || bodies[0] != test.body {
				t.Fatalf("response %d %s; backend received %v %v", response.Code, response.Body, requests, bodies)
			}
		})
	}
}

// Bodies that the NWDAF does not process (TS 29.500 section 5.2.7.2) and an
// operation whose role is not configured are answered with a problem and
// not forwarded.
func TestRequestsTheNWDAFDoesNotForwardAreAnsweredWithAProblem(t *testing.T) {
	monitors := factory.NwdafMLModelMonitorResURIPrefix + "/subscriptions"
	tests := []struct {
		name, mediaType, body string
		wantStatus            int
	}{
		{name: "missing media type", body: apiMonitorBody, wantStatus: http.StatusUnsupportedMediaType},
		{
			name: "wrong media type", mediaType: "text/plain", body: apiMonitorBody,
			wantStatus: http.StatusUnsupportedMediaType,
		},
		{
			name: "oversized", mediaType: jsonMediaType, body: strings.Repeat(" ", maxBodyBytes+1),
			wantStatus: http.StatusRequestEntityTooLarge,
		},
		{
			name: "Monitor Subscribe without AnLF", mediaType: jsonMediaType, body: apiMonitorBody,
			wantStatus: http.StatusNotImplemented,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mtlf := newTestBackend(t, http.StatusNoContent, "")
			server := newTestSBI(t, "", mtlf.server.URL)

			response := serve(t, server, http.MethodPost, monitors, test.mediaType, test.body)

			problem := decodeProblemDetailsResponse(t, response)
			if requests, _ := mtlf.received(); response.Code != test.wantStatus ||
				int(problem.Status) != test.wantStatus || len(requests) != 0 {
				t.Fatalf("status = %d %+v; backend received %v", response.Code, problem, requests)
			}
		})
	}
}

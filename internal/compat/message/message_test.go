package message_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/free5gc/nwdaf/internal/compat/message"
)

const (
	modelInfo        = `{"event":"UE_COMMUNICATION","mLFileAddr":{"mLModelUrl":"http://root.example/models/1"}}`
	trainingEvent    = `{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{},"modelInterInfo":"bundle-v1"}`
	trainingCallback = `"notifUri":"http://root.example/cb","notifCorreId":"c1"`
)

type messageCase struct {
	name    string
	message *message.Message
	body    string
	// wantParam is the first invalid parameter, empty when body conforms.
	wantParam string
	wantCause string
}

// messageCases are messages against the Release 18 OpenAPI and the
// single-message clauses of TS 29.520, with the TS 29.500 cause of a
// violation.
func messageCases() []messageCase {
	missing, invalid := message.CauseMandatoryIEMissing, message.CauseInvalidMsgFormat
	return []messageCase{
		{
			name: "unknown members and enumeration values", message: message.EventsSubscriptionRequest,
			body: `{"notificationURI":"http://c.example/cb","evtReq":{"notifMethod":"FUTURE_METHOD"},` +
				`"eventSubscriptions":[{"event":"FUTURE_EVENT","futureMember":[1]}],"futureMember":{}}`,
		},
		{name: "not JSON", message: message.MonitorNotification, body: `{`, wantCause: invalid},
		{
			name: "missing mandatory member", message: message.MonitorRegistration,
			body: `{"consumerId":"44444444-4444-4444-8444-444444444444"}`, wantParam: "/modelId", wantCause: missing,
		},
		{
			name: "member of the wrong type", message: message.MonitorSubscription,
			body:      `{"modelIds":["1"],"notificationUri":"http://c.example/cb","notifCorrId":"c1"}`,
			wantParam: "/modelIds/0", wantCause: invalid,
		},
		{
			name: "Events notification after expiry", message: message.EventsNotifications,
			body: `[{"subscriptionId":"s1","eventNotifications":[{"event":"NF_LOAD",` +
				`"start":"2026-11-11T10:00:00Z","expiry":"2026-11-11T09:00:00Z"}]}]`,
			wantParam: "/0/eventNotifications/0/expiry", wantCause: invalid,
		},
		{
			name: "model information with addModelInfo and validityPeriod", message: message.ProvisionNotifications,
			body: `[{"subscriptionId":"s1","eventNotifs":[{"event":"NF_LOAD","mLModelAdrf":{"adrfSetId":"set1"},` +
				`"addModelInfo":[{"modelUniqueId":1,"mLModelAdrf":{"adrfSetId":"set1"}}],` +
				`"validityPeriod":{"startTime":"2026-11-11T00:00:00Z","stopTime":"2026-11-12T00:00:00Z"}}]}]`,
			wantParam: "/0/eventNotifs/0/validityPeriod", wantCause: invalid,
		},
		{
			name: "retrieval subscription without timePeriod", message: message.DataRetrievalSubscription,
			body:      `{"notifCorrId":"c1","notificationURI":"http://mtlf.example/cb","dataSetId":"d1"}`,
			wantParam: "/timePeriod", wantCause: missing,
		},
		{
			name: "empty ML model delete results", message: message.MLModelDeleteResults, body: `[]`,
			wantParam: "", wantCause: invalid,
		},
		{
			name: "UPF notification without a UE address", message: message.UPFNotification,
			body: `{"correlationId":"c1","notificationItems":[{"eventType":"USER_DATA_USAGE_MEASURES",` +
				`"timeStamp":"2026-11-11T10:00:30Z"}]}`,
			wantParam: "/notificationItems/0", wantCause: missing,
		},
		{
			name: "accuracy with adrfId and adrfSetId", message: message.MonitorNotification,
			body: `{"notifCorrId":"c1","modelAccuInfos":[{"modelId":1,` +
				`"adrfId":"55555555-5555-4555-8555-555555555555","adrfSetId":"set1"}]}`,
			wantParam: "/modelAccuInfos/0/adrfSetId", wantCause: invalid,
		},
	}
}

// trainingCases are the ML Model Training clauses, including the NOTE 1 of
// TS 29.520 table 5.5.6.2.8-1 without the candidate members (D19).
func trainingCases() []messageCase {
	missing, invalid := message.CauseMandatoryIEMissing, message.CauseInvalidMsgFormat
	subscription := func(members string) string {
		return `{"mLEventSubscs":[` + trainingEvent + `],` + trainingCallback + members + `}`
	}
	return []messageCase{
		{
			name: "hierarchical preparation notification with mLModelInfos", message: message.TrainingNotification,
			body: `{"notifCorreId":"c1","mlCorreId":"p1","mLModelInfos":[` + modelInfo + `],` +
				`"flTopologyReport":{"nfInstanceId":"10000000-0000-4000-8000-000000000001"}}`,
		},
		{
			name: "notification with only candidate members", message: message.TrainingNotification,
			body: `{"notifCorreId":"c1","mlCorreId":"p1",` +
				`"flTopologyReport":{"nfInstanceId":"10000000-0000-4000-8000-000000000001"}}`,
			wantCause: missing,
		},
		{
			name: "delay with mLModelInfos", message: message.TrainingNotification,
			body:      `{"notifCorreId":"c1","delayEventNotif":{"delayEventInd":true},"mLModelInfos":[` + modelInfo + `]}`,
			wantParam: "/delayEventNotif", wantCause: invalid,
		},
		{
			// C-02: whether roundInd is expected needs the resource.
			name: "delay without roundInd", message: message.TrainingNotification,
			body: `{"notifCorreId":"c1","delayEventNotif":{"delayEventInd":true,"expCompTime":30}}`,
		},
		{
			// C-01: without eventReq, notifMethod is ON_EVENT_DETECTION.
			name: "report information without eventReq", message: message.TrainingSubscription,
			body: subscription(`,"mLTrainRepInfo":{"maxResTime":60}`),
		},
		{
			name: "report information with a periodic notifMethod", message: message.TrainingSubscription,
			body:      subscription(`,"eventReq":{"notifMethod":"PERIODIC","repPeriod":10},"mLTrainRepInfo":{}`),
			wantParam: "/mLTrainRepInfo", wantCause: invalid,
		},
		{
			name: "event without modelInterInfo", message: message.TrainingSubscription,
			body:      `{"mLEventSubscs":[{"mLEvent":"UE_COMMUNICATION","mLEventFilter":{}}],` + trainingCallback + `}`,
			wantParam: "/mLEventSubscs/0/modelInterInfo", wantCause: missing,
		},
		{
			name: "preparation without timeAvReq", message: message.TrainingSubscription,
			body: subscription(`,"mLPreFlag":true,` +
				`"mLModelTrainInfos":[{"dataAvReq":{"inpEvents":[{"upfEvent":"USER_DATA_USAGE_TRENDS"}]}}]`),
			wantParam: "/mLModelTrainInfos/0/timeAvReq", wantCause: missing,
		},
		{
			name: "request with immReport", message: message.TrainingSubscriptionRequest,
			body:      subscription(`,"immReport":{"notifCorreId":"c1","termTrainReq":"OTHERS"}`),
			wantParam: "/immReport", wantCause: invalid,
		},
		{
			name: "response with an immReport without its notification", message: message.TrainingSubscription,
			body:      subscription(`,"immReport":{"notifCorreId":"c1"}`),
			wantParam: "/immReport", wantCause: missing,
		},
		{
			name: "patch of report information only", message: message.TrainingSubscriptionPatch,
			body: `{"mLTrainRepInfo":{"maxResTime":60}}`,
		},
		{
			name: "patch of report information with a one-time notifMethod", message: message.TrainingSubscriptionPatch,
			body:      `{"eventReq":{"notifMethod":"ONE_TIME"},"mLTrainRepInfo":{"maxResTime":60}}`,
			wantParam: "/mLTrainRepInfo", wantCause: invalid,
		},
	}
}

func TestMessagesAreCheckedAgainstTheirSpecification(t *testing.T) {
	for _, tc := range append(messageCases(), trainingCases()...) {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.message.Check([]byte(tc.body))
			if tc.wantCause == "" {
				if err != nil {
					t.Fatalf("Check() = %v", err)
				}
				return
			}
			var invalid *message.InvalidMessageError
			if !errors.As(err, &invalid) || invalid.Cause() != tc.wantCause ||
				invalid.Violations[0].Param != tc.wantParam {
				t.Fatalf("Check() = %v, want %s at %q", err, tc.wantCause, tc.wantParam)
			}
			problem := message.Problem(err)
			if problem.Status != 400 || problem.Cause != tc.wantCause || len(problem.InvalidParams) == 0 ||
				problem.InvalidParams[0].Param != tc.wantParam || strings.TrimSpace(problem.InvalidParams[0].Reason) == "" {
				t.Fatalf("Problem() = %+v", problem)
			}
		})
	}
}

package processor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/free5gc/nwdaf/internal/backend"
	wire "github.com/free5gc/nwdaf/internal/compat/mlmodeltraining"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
)

type mlModelTrainingRoundTripper func(*http.Request) (*http.Response, error)

func (f mlModelTrainingRoundTripper) RoundTrip(
	request *http.Request,
) (*http.Response, error) {
	return f(request)
}

func TestBackendTerminationNotificationTransportFailureTombstonesRoute(t *testing.T) {
	processor, ctx, mtlfBackend, _ := newMLModelProcessorTestSubject()
	processor.SetMLModelHTTPClient(&http.Client{Transport: mlModelTrainingRoundTripper(
		func(*http.Request) (*http.Response, error) {
			return nil, errors.New("peer is unreachable")
		},
	)})
	route := nwdaf_context.MLModelTrainingSubscriptionRoute{
		SubscriptionID:             "old-public-resource",
		OwnerNFInstanceID:          ctx.NfId,
		NotificationCorrelationID:  "old-notification-correlation",
		MLCorrelationID:            "hierarchy-procedure",
		Destination:                nwdaf_context.MLModelRoutePartyExternal,
		DestinationNotificationURI: "http://old-branch.example/notification",
		PeerRoute: nwdaf_context.MLModelPeerRoute{
			Direction:      nwdaf_context.MLModelRouteDirectionInbound,
			LifecycleState: nwdaf_context.MLModelRouteActive,
		},
	}
	if !ctx.AddMLModelTrainingSubscriptionRoute(route) {
		t.Fatal("could not add old inbound route")
	}

	response, problem := processor.HandleMLModelTrainingNotification(
		t.Context(), "", []byte(`{
			"notifCorreId":"old-notification-correlation",
			"mlCorreId":"hierarchy-procedure",
			"termTrainReq":"NOT_AVAILABLE_ML_TRAIN"
		}`),
	)
	if response != nil || problem == nil || problem.Status != http.StatusBadGateway {
		t.Fatalf("termination response=%+v problem=%+v", response, problem)
	}
	if _, found := ctx.GetMLModelTrainingSubscriptionRoute(route.ResourceKey()); found {
		t.Fatal("transport-failed route remains")
	}
	if _, found := ctx.GetMLModelDeletionRecord(
		nwdaf_context.MLModelResourceTrainingSubscription,
		route.SubscriptionID,
	); !found {
		t.Fatal("transport-failed route was not tombstoned")
	}
	if mtlfBackend.deletedTrainingBackend != "" {
		t.Fatalf("Go deleted backend after peer transport failure: %q", mtlfBackend.deletedTrainingBackend)
	}
}

func TestTerminationGraceCleanupDeletesBackendResource(t *testing.T) {
	processor, ctx, mtlfBackend, _ := newMLModelProcessorTestSubject()
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	route := nwdaf_context.MLModelTrainingSubscriptionRoute{
		SubscriptionID:            "old-public-resource",
		OwnerNFInstanceID:         ctx.NfId,
		NotificationCorrelationID: "old-notification-correlation",
		MLCorrelationID:           "hierarchy-procedure",
		Destination:               nwdaf_context.MLModelRoutePartyExternal,
		PeerRoute: nwdaf_context.MLModelPeerRoute{
			Direction:      nwdaf_context.MLModelRouteDirectionInbound,
			LifecycleState: nwdaf_context.MLModelRouteLifecycle("TERMINATING"),
			NextCleanupAt:  now.Add(-time.Second),
		},
	}
	if !ctx.AddMLModelTrainingSubscriptionRoute(route) {
		t.Fatal("could not add terminating inbound route")
	}

	processor.ReconcilePendingMLModelPeerCleanup(t.Context(), now)

	if mtlfBackend.deletedTrainingBackend != route.SubscriptionID {
		t.Fatalf("deleted backend resource = %q", mtlfBackend.deletedTrainingBackend)
	}
	if _, found := ctx.GetMLModelTrainingSubscriptionRoute(route.ResourceKey()); found {
		t.Fatal("expired terminating route remains")
	}
	if _, found := ctx.GetMLModelDeletionRecord(
		nwdaf_context.MLModelResourceTrainingSubscription,
		route.SubscriptionID,
	); !found {
		t.Fatal("expired terminating route was not tombstoned")
	}
}

func candidateTrainingBody(receiverID string) []byte {
	return []byte(fmt.Sprintf(`{
		"mLEventSubscs":[{
			"mLEvent":"UE_COMMUNICATION",
			"mLEventFilter":{},
			"modelInterInfo":"bundle-v1"
		}],
		"notifUri":"http://server.example/training-callback",
		"notifCorreId":"candidate-client-a",
		"suppFeats":"4",
		"mlCorreId":"hierarchical-fl-001",
		"mLPreFlag":true,
		"mLModelTrainInfos":[{
			"dataAvReq":{"inpEvents":[{"upfEvent":"USER_DATA_USAGE_TRENDS"}]},
			"timeAvReq":"PT5M"
		}],
		"flTopology":{
			"nfInstanceId":%q,
			"children":[{
				"nfInstanceId":"10000000-0000-4000-8000-000000000101"
			}]
		}
	}`, receiverID))
}

func TestMLModelTrainingRequirementsProblemIdentifiesInvalidParameters(t *testing.T) {
	problem := mlModelTrainingValidationProblem(
		&wire.RequirementsError{Violations: []wire.InvalidParameter{
			{Parameter: "mLModelTrainInfos[0].dataAvReq", Reason: "is required"},
		}},
	)

	if problem.Status != http.StatusForbidden ||
		problem.Cause != wire.CauseMLModelTrainingRequirementsNotMet ||
		len(problem.InvalidParams) != 1 ||
		problem.InvalidParams[0].Param != "mLModelTrainInfos[0].dataAvReq" ||
		problem.InvalidParams[0].Reason != "is required" {
		t.Fatalf("problem = %+v", problem)
	}
}

func TestRemoteCandidateTrainingCreateAndNotifyUseBoundParticipant(t *testing.T) {
	processor, ctx, mtlfBackend, anlfBackend := newMLModelProcessorTestSubject()
	_ = anlfBackend
	peer := &mlModelPeerConsumerStub{}
	processor.SetMLModelPeerConsumer(peer)
	target := backend.SelectedTarget{
		NFInstanceID: "10000000-0000-4000-8000-000000000099",
		APIRoot:      "http://peer.example",
	}
	response, problem := processor.HandleCreateMLModelTrainingFromBackend(
		context.Background(), candidateTrainingBody(target.NFInstanceID), &target,
	)
	if problem != nil || response == nil || response.StatusCode != http.StatusCreated {
		t.Fatalf("create response=%+v problem=%+v", response, problem)
	}
	if !bytes.Contains(peer.trainingBody, []byte(`"flTopology"`)) ||
		!bytes.Contains(peer.trainingBody, []byte("/nnwdaf-callback/v1/ml-model-training/")) {
		t.Fatalf("peer body = %s", peer.trainingBody)
	}
	routes := ctx.GetAllMLModelTrainingSubscriptionRoutes()
	if len(routes) != 1 || routes[0].BoundParticipantNFInstanceID != target.NFInstanceID ||
		!routes[0].HierarchicalFLFeatureNegotiated {
		t.Fatalf("route = %+v", routes)
	}
	patch := []byte(`{"flTopology":{"policy":{"minTrainNodes":1}}}`)
	patchResponse, patchProblem := processor.HandlePatchMLModelTrainingFromBackend(
		context.Background(), target.NFInstanceID, routes[0].SubscriptionID, patch,
	)
	if patchProblem != nil || patchResponse == nil || patchResponse.StatusCode != http.StatusNoContent ||
		!bytes.Equal(peer.trainingPatchBody, patch) {
		t.Fatalf(
			"patch response=%+v problem=%+v peerBody=%s",
			patchResponse, patchProblem, peer.trainingPatchBody,
		)
	}

	validNotify := []byte(fmt.Sprintf(`{
		"notifCorreId":"candidate-client-a",
		"mlCorreId":"hierarchical-fl-001",
		"flTopologyReport":{"nfInstanceId":%q}
	}`, target.NFInstanceID))
	notifyResponse, notifyProblem := processor.HandleMLModelTrainingNotification(
		context.Background(), routes[0].CallbackRouteID, validNotify,
	)
	if notifyProblem != nil || notifyResponse == nil || notifyResponse.StatusCode != http.StatusNoContent ||
		!bytes.Equal(mtlfBackend.trainingNotification, validNotify) {
		t.Fatalf("notify response=%+v problem=%+v body=%s", notifyResponse, notifyProblem, mtlfBackend.trainingNotification)
	}

	mtlfBackend.trainingNotification = nil
	invalidNotify := bytes.Replace(
		validNotify, []byte(target.NFInstanceID),
		[]byte("10000000-0000-4000-8000-000000000098"), 1,
	)
	notifyResponse, notifyProblem = processor.HandleMLModelTrainingNotification(
		context.Background(), routes[0].CallbackRouteID, invalidNotify,
	)
	if notifyResponse != nil || notifyProblem == nil || notifyProblem.Status != http.StatusBadRequest ||
		len(mtlfBackend.trainingNotification) != 0 {
		t.Fatalf(
			"invalid notify response=%+v problem=%+v body=%s",
			notifyResponse, notifyProblem, mtlfBackend.trainingNotification,
		)
	}
}

func TestRemoteTrainingCallbackWaitsForResourceBinding(t *testing.T) {
	processor, ctx, mtlfBackend, anlfBackend := newMLModelProcessorTestSubject()
	_ = anlfBackend
	target := backend.SelectedTarget{
		NFInstanceID: "10000000-0000-4000-8000-000000000099",
		APIRoot:      "http://peer.example",
	}
	notification := []byte(fmt.Sprintf(`{
		"notifCorreId":"candidate-client-a",
		"mlCorreId":"hierarchical-fl-001",
		"flTopologyReport":{"nfInstanceId":%q}
	}`, target.NFInstanceID))
	callbackID := ""
	peer := &mlModelPeerConsumerStub{}
	peer.trainingCreateHook = func() {
		value, err := wire.ParseNwdafMLModelTrainSubsc(peer.trainingBody)
		if err != nil {
			t.Fatal(err)
		}
		callbackID = value.NotificationURI[strings.LastIndex(value.NotificationURI, "/")+1:]
		_, problem := processor.HandleMLModelTrainingNotification(t.Context(), callbackID, notification)
		if problem == nil || problem.Status != http.StatusServiceUnavailable {
			t.Fatalf("early callback problem = %+v, want 503", problem)
		}
	}
	processor.SetMLModelPeerConsumer(peer)
	response, problem := processor.HandleCreateMLModelTrainingFromBackend(
		t.Context(), candidateTrainingBody(target.NFInstanceID), &target,
	)
	if problem != nil || response == nil || callbackID == "" {
		t.Fatalf("create response=%+v problem=%+v callbackID=%q", response, problem, callbackID)
	}
	routes := ctx.GetAllMLModelTrainingSubscriptionRoutes()
	if len(routes) != 1 || routes[0].CallbackRouteID != callbackID {
		t.Fatalf("active routes = %+v", routes)
	}
	delivered, problem := processor.HandleMLModelTrainingNotification(t.Context(), callbackID, notification)
	if problem != nil || delivered == nil || delivered.StatusCode != http.StatusNoContent ||
		!bytes.Equal(mtlfBackend.trainingNotification, notification) {
		t.Fatalf("callback response=%+v problem=%+v", delivered, problem)
	}
}

func TestRemoteTrainingScopesSamePeerResourceIDByNF(t *testing.T) {
	processor, ctx, mtlfBackend, anlfBackend := newMLModelProcessorTestSubject()
	_ = anlfBackend
	const resourceID = "shared resource"
	const escapedResourceID = "shared%20resource"
	peer := &mlModelPeerConsumerStub{
		trainingCreateFunc: func(target backend.SelectedTarget, body []byte) (*backend.StandardResponse, error) {
			return &backend.StandardResponse{
				StatusCode:   http.StatusCreated,
				Location:     target.APIRoot + "/nnwdaf-mlmodeltraining/v1/subscriptions/" + escapedResourceID,
				EffectiveURI: target.APIRoot + "/nnwdaf-mlmodeltraining/v1/subscriptions",
				ContentType:  "application/json", Body: append([]byte(nil), body...),
			}, nil
		},
	}
	processor.SetMLModelPeerConsumer(peer)
	targets := []backend.SelectedTarget{
		{NFInstanceID: "10000000-0000-4000-8000-000000000091", APIRoot: "http://peer-a.example"},
		{NFInstanceID: "10000000-0000-4000-8000-000000000092", APIRoot: "http://peer-b.example"},
	}
	for i, target := range targets {
		body := candidateTrainingBody(target.NFInstanceID)
		if i == 1 {
			body = bytes.Replace(body, []byte("candidate-client-a"), []byte("candidate-client-b"), 1)
		}
		response, problem := processor.HandleCreateMLModelTrainingFromBackend(t.Context(), body, &target)
		if problem != nil || response == nil || response.StatusCode != http.StatusCreated ||
			!strings.Contains(response.Location, "/targets/"+target.NFInstanceID+"/subscriptions/"+escapedResourceID) {
			t.Fatalf("create target=%s response=%+v problem=%+v", target.NFInstanceID, response, problem)
		}
	}
	for _, target := range targets {
		key := nwdaf_context.MLModelTrainingResourceKey{
			Direction:         nwdaf_context.MLModelRouteDirectionOutbound,
			OwnerNFInstanceID: target.NFInstanceID, SubscriptionID: resourceID,
		}
		route, found := ctx.GetMLModelTrainingSubscriptionRoute(key)
		if !found || route.CallbackRouteID == "" {
			t.Fatalf("route target=%s: %+v found=%t", target.NFInstanceID, route, found)
		}
		patch := []byte(`{"flTopology":{"policy":{"minTrainNodes":1}}}`)
		response, problem := processor.HandlePatchMLModelTrainingFromBackend(
			t.Context(), target.NFInstanceID, resourceID, patch,
		)
		if problem != nil || response == nil || response.StatusCode != http.StatusNoContent ||
			peer.trainingPatchLocation != target.APIRoot+"/nnwdaf-mlmodeltraining/v1/subscriptions/"+escapedResourceID {
			t.Fatalf("patch target=%s response=%+v problem=%+v location=%q",
				target.NFInstanceID, response, problem, peer.trainingPatchLocation)
		}
		correlation := "candidate-client-a"
		if target == targets[1] {
			correlation = "candidate-client-b"
		}
		notification := []byte(fmt.Sprintf(`{
			"notifCorreId":%q,"mlCorreId":"hierarchical-fl-001",
			"flTopologyReport":{"nfInstanceId":%q}
		}`, correlation, target.NFInstanceID))
		response, problem = processor.HandleMLModelTrainingNotification(
			t.Context(), route.CallbackRouteID, notification,
		)
		if problem != nil || response == nil || response.StatusCode != http.StatusNoContent ||
			!bytes.Equal(mtlfBackend.trainingNotification, notification) {
			t.Fatalf("notify target=%s response=%+v problem=%+v", target.NFInstanceID, response, problem)
		}
	}
	first := targets[0]
	response, problem := processor.HandleDeleteMLModelTrainingFromBackend(t.Context(), first.NFInstanceID, resourceID)
	if problem != nil || response == nil || response.StatusCode != http.StatusNoContent {
		t.Fatalf("delete response=%+v problem=%+v", response, problem)
	}
	secondKey := nwdaf_context.MLModelTrainingResourceKey{
		Direction:         nwdaf_context.MLModelRouteDirectionOutbound,
		OwnerNFInstanceID: targets[1].NFInstanceID, SubscriptionID: resourceID,
	}
	if _, found := ctx.GetMLModelTrainingSubscriptionRoute(secondKey); !found {
		t.Fatal("deleting first peer removed second peer route")
	}
	if len(peer.deletedTraining) != 1 || peer.deletedTraining[0] !=
		first.APIRoot+"/nnwdaf-mlmodeltraining/v1/subscriptions/"+escapedResourceID {
		t.Fatalf("deleted locations = %+v", peer.deletedTraining)
	}
}

func TestRetainedResultFoundDoesNotUseNormalRoundEquality(t *testing.T) {
	value, err := wire.ParseNwdafMLModelTrainNotif([]byte(`{
		"notifCorreId":"candidate-client-a",
		"mlCorreId":"hierarchical-fl-001",
		"retainedResultStatus":"FOUND",
		"roundInd":5,
		"mLModelInfos":[{
			"event":"UE_COMMUNICATION",
			"mLFileAddr":{"mLModelUrl":"http://leaf.example/round-5"}
		}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	expected := int64(1)
	if validationErr := wire.ValidateFLNotification(value, &wire.TrainingResourceIdentity{
		MLCorrelationID:           "hierarchical-fl-001",
		NotificationCorrelationID: "candidate-client-a",
		ExpectedRoundIndicator:    &expected,
	}); validationErr != nil {
		t.Fatalf("retained result used normal round equality: %v", validationErr)
	}

	notFound, err := wire.ParseNwdafMLModelTrainNotif([]byte(`{
		"notifCorreId":"candidate-client-a",
		"mlCorreId":"hierarchical-fl-001",
		"retainedResultStatus":"NOT_FOUND"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if validationErr := wire.ValidateFLNotification(notFound, &wire.TrainingResourceIdentity{
		MLCorrelationID:           "hierarchical-fl-001",
		NotificationCorrelationID: "candidate-client-a",
		ExpectedRoundIndicator:    &expected,
	}); validationErr != nil {
		t.Fatalf("retained NOT_FOUND used normal round equality: %v", validationErr)
	}
}

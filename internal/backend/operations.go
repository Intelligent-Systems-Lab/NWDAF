package backend

import (
	"net/http"

	"github.com/free5gc/nwdaf/internal/compat/message"
)

var (
	provisionCallback = &callbackField{name: "notifUri", apiName: apiMLModelProvision}
	monitorCallback   = &callbackField{name: "notificationUri", apiName: apiMLModelMonitor}
	trainingCallback  = &callbackField{name: "notifUri", apiName: apiMLModelTraining}
)

// standardOperations lists the standard operations of the internal API
// (architecture section 9.2).
func standardOperations() []standardOperation {
	return append(nwdafOperations(), otherNFOperations()...)
}

// nwdafOperations are NRF discovery and the requests to peer NWDAFs.
func nwdafOperations() []standardOperation {
	const (
		provisions    = "/nnwdaf-mlmodelprovision/v1/subscriptions"
		registrations = "/nnwdaf-mlmodelmonitor/v1/registrations"
		monitors      = "/nnwdaf-mlmodelmonitor/v1/subscriptions"
		trainings     = "/nnwdaf-mlmodeltraining/v1/subscriptions"
	)
	provision, training := message.ProvisionSubscription, message.TrainingSubscription
	return []standardOperation{
		{
			method: http.MethodGet, path: "/nnrf-disc/v1/nf-instances", nrf: true,
			query: []string{"target-nf-type", "requester-nf-type"}, response: message.SearchResult.DecodeResponse,
		},
		{
			method: http.MethodPost, path: provisions, mediaType: jsonMediaType, request: provision.Check,
			callback: provisionCallback, response: provision.DecodeResponse,
		},
		{
			method: http.MethodPut, path: provisions + "/:id", mediaType: jsonMediaType, request: provision.Check,
			callback: provisionCallback, response: provision.DecodeResponse,
		},
		{method: http.MethodDelete, path: provisions + "/:id"},
		{
			method: http.MethodPost, path: registrations, mediaType: jsonMediaType,
			request: message.MonitorRegistration.Check, response: message.MonitorRegistration.DecodeResponse,
		},
		{method: http.MethodDelete, path: registrations + "/:id"},
		{
			method: http.MethodPost, path: monitors, mediaType: jsonMediaType, request: message.MonitorSubscription.Check,
			callback: monitorCallback, response: message.MonitorSubscription.DecodeResponse,
		},
		{method: http.MethodDelete, path: monitors + "/:id"},
		{
			method: http.MethodPost, path: trainings, mediaType: jsonMediaType, request: training.Check,
			callback: trainingCallback, response: training.DecodeResponse,
		},
		{
			method: http.MethodPatch, path: trainings + "/:id", mediaType: mergePatchMediaType,
			request: message.TrainingSubscriptionPatch.Check, callback: trainingCallback,
			response: training.DecodeResponse,
		},
		{method: http.MethodDelete, path: trainings + "/:id"},
	}
}

// otherNFOperations are the requests to UDM and ADRF; the SMF subscriptions
// are local references (smf_subscription.go).
func otherNFOperations() []standardOperation {
	const (
		retrievals = "/nadrf-datamanagement/v1/data-retrieval-subscriptions"
		mlModels   = "/nadrf-mlmodelmanagement/v1/mlmodel-store-records"
	)
	record := message.MLModelStoreRecord
	return []standardOperation{
		{
			method: http.MethodGet, path: "/nudm-sdm/v2/group-data/group-identifiers",
			response: message.GroupIdentifiers.DecodeResponse,
		},
		{
			method: http.MethodGet, path: "/nudm-uecm/v1/:ueId/registrations/smf-registrations",
			response: message.SmfRegistrationInfo.DecodeResponse,
		},
		{
			method: http.MethodPost, path: "/nadrf-datamanagement/v1/data-store-records", mediaType: jsonMediaType,
			request: message.DataStoreRecord.Check, response: message.DataStoreRecord.DecodeResponse,
		},
		{
			method: http.MethodPost, path: retrievals, mediaType: jsonMediaType,
			request:  message.DataRetrievalSubscription.Check,
			response: message.DataRetrievalSubscription.DecodeResponse,
		},
		{method: http.MethodDelete, path: retrievals + "/:id"},
		{
			method: http.MethodPost, path: mlModels, mediaType: jsonMediaType, request: record.Check,
			response: record.DecodeResponse,
		},
		{method: http.MethodGet, path: mlModels, response: record.DecodeResponse},
		{
			method: http.MethodPut, path: mlModels + "/:id", mediaType: jsonMediaType, request: record.Check,
			response: record.DecodeResponse,
		},
		{method: http.MethodDelete, path: mlModels + "/:id", response: message.MLModelDeleteResults.DecodeResponse},
	}
}

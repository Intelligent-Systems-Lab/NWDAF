package backend

import "net/http"

var (
	provisionCallback     = &callbackField{name: "notifUri", apiName: apiMLModelProvision}
	monitorCallback       = &callbackField{name: "notificationUri", apiName: apiMLModelMonitor}
	trainingCallback      = &callbackField{name: "notifUri", apiName: apiMLModelTraining}
	trainingPatchCallback = &callbackField{name: "notifUri", apiName: apiMLModelTraining, optional: true}
)

// standardOperations lists the standard operations of the internal API
// (architecture section 9.2).
func standardOperations() []standardOperation {
	return append(nwdafOperations(), otherNFOperations()...)
}

// retrieved is the success of a read: 200 with the resource.
func retrieved(check func([]byte) error, redirect bool) Responses {
	return Responses{Success: map[int]func([]byte) error{http.StatusOK: check}, Redirect: redirect}
}

// nwdafOperations are NRF discovery and the requests to peer NWDAFs.
func nwdafOperations() []standardOperation {
	const (
		provisions    = "/nnwdaf-mlmodelprovision/v1/subscriptions"
		registrations = "/nnwdaf-mlmodelmonitor/v1/registrations"
		monitors      = "/nnwdaf-mlmodelmonitor/v1/subscriptions"
		trainings     = "/nnwdaf-mlmodeltraining/v1/subscriptions"
	)
	return []standardOperation{
		{
			method: http.MethodGet, path: "/nnrf-disc/v1/nf-instances", nrf: true,
			query: []string{"target-nf-type", "requester-nf-type"}, responses: retrieved(checkSearchResult, true),
		},
		{
			method: http.MethodPost, path: provisions, mediaType: jsonMediaType, request: checkProvisionSubscription,
			callback: provisionCallback, responses: Created(checkProvisionSubscription),
		},
		{
			method: http.MethodPut, path: provisions + "/:id", mediaType: jsonMediaType,
			request: checkProvisionSubscription, callback: provisionCallback,
			responses: Updated(checkProvisionSubscription),
		},
		{method: http.MethodDelete, path: provisions + "/:id", responses: NoContent()},
		{
			method: http.MethodPost, path: registrations, mediaType: jsonMediaType, request: checkMonitorRegistration,
			responses: Created(checkMonitorRegistration),
		},
		{method: http.MethodDelete, path: registrations + "/:id", responses: NoContent()},
		{
			method: http.MethodPost, path: monitors, mediaType: jsonMediaType, request: checkMonitorSubscription,
			callback: monitorCallback, responses: Created(checkMonitorSubscription),
		},
		{method: http.MethodDelete, path: monitors + "/:id", responses: NoContent()},
		{
			method: http.MethodPost, path: trainings, mediaType: jsonMediaType, request: checkTrainingSubscription,
			callback: trainingCallback, responses: Created(checkTrainingSubscription),
		},
		{
			method: http.MethodPatch, path: trainings + "/:id", mediaType: mergePatchMediaType,
			request: checkTrainingPatch, callback: trainingPatchCallback,
			responses: Updated(checkTrainingSubscription),
		},
		{method: http.MethodDelete, path: trainings + "/:id", responses: NoContent()},
	}
}

// otherNFOperations are the requests to SMF, UDM and ADRF.
func otherNFOperations() []standardOperation {
	const (
		smfs       = "/nsmf-event-exposure/v1/subscriptions"
		retrievals = "/nadrf-datamanagement/v1/data-retrieval-subscriptions"
		mlModels   = "/nadrf-mlmodelmanagement/v1/mlmodel-store-records"
	)
	// The ML model record reads and deletes answer 200 with a body or 204.
	recordOrNoContent := func(check func([]byte) error) Responses {
		return Responses{
			Success:  map[int]func([]byte) error{http.StatusOK: check, http.StatusNoContent: nil},
			Redirect: true,
		}
	}
	return []standardOperation{
		// Until Go shares SMF subscriptions, it sends them on as they are.
		{
			method: http.MethodPost, path: smfs, mediaType: jsonMediaType, request: checkEventExposureRequest,
			responses: Created(checkEventExposure),
		},
		{
			method: http.MethodPut, path: smfs + "/:id", mediaType: jsonMediaType, request: checkEventExposureRequest,
			responses: Updated(checkEventExposure),
		},
		{method: http.MethodDelete, path: smfs + "/:id", responses: NoContent()},
		{
			method: http.MethodGet, path: "/nudm-sdm/v2/group-data/group-identifiers",
			responses: retrieved(checkGroupIdentifiers, false),
		},
		{
			method: http.MethodGet, path: "/nudm-uecm/v1/:ueId/registrations/smf-registrations",
			responses: retrieved(checkSmfRegistrationInfo, false),
		},
		{
			method: http.MethodPost, path: "/nadrf-datamanagement/v1/data-store-records", mediaType: jsonMediaType,
			request: checkDataStoreRecord, responses: Created(checkDataStoreRecord),
		},
		{
			method: http.MethodPost, path: retrievals, mediaType: jsonMediaType, request: checkRetrievalSubscription,
			responses: Created(checkRetrievalSubscription),
		},
		{method: http.MethodDelete, path: retrievals + "/:id", responses: NoContent()},
		{
			method: http.MethodPost, path: mlModels, mediaType: jsonMediaType, request: checkMLModelStoreRecord,
			responses: Created(checkMLModelStoreRecord),
		},
		{method: http.MethodGet, path: mlModels, responses: recordOrNoContent(checkMLModelStoreRecord)},
		{
			method: http.MethodPut, path: mlModels + "/:id", mediaType: jsonMediaType, request: checkMLModelStoreRecord,
			responses: Updated(checkMLModelStoreRecord),
		},
		{method: http.MethodDelete, path: mlModels + "/:id", responses: recordOrNoContent(checkMLModelDeleteResults)},
	}
}

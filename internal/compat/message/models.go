package message

import (
	"encoding/json"

	"github.com/free5gc/openapi/models"
)

// The Release 18 types that free5GC openapi v1.2.4 (Release 17) lacks
// (D22-6). Each keeps only the members that Go reads or that the OpenAPI
// marks required (D25); the members it omits are neither decoded nor
// checked, and Go forwards them as received.

// MLModelMonitorReg is MLModelMonitorReg (TS 29.520, Nnwdaf_MLModelMonitor).
type MLModelMonitorReg struct {
	ModelId *int64 `json:"modelId"`
}

// MLModelMonitorSub is MLModelMonitorSub (TS 29.520, Nnwdaf_MLModelMonitor).
type MLModelMonitorSub struct {
	ModelIds        []int64 `json:"modelIds"`
	NotificationUri string  `json:"notificationUri"`
	NotifCorrId     string  `json:"notifCorrId"`
}

// MLModelMonitorNotify is MLModelMonitorNotify (TS 29.520,
// Nnwdaf_MLModelMonitor).
type MLModelMonitorNotify struct {
	NotifCorrId string `json:"notifCorrId"`
}

// NwdafMLModelTrainSubsc is NwdafMLModelTrainSubsc (TS 29.520,
// Nnwdaf_MLModelTraining).
type NwdafMLModelTrainSubsc struct {
	MLEventSubscs []json.RawMessage `json:"mLEventSubscs"`
	NotifUri      string            `json:"notifUri"`
	NotifCorreId  string            `json:"notifCorreId"`
}

// NwdafMLModelTrainNotif is NwdafMLModelTrainNotif (TS 29.520,
// Nnwdaf_MLModelTraining).
type NwdafMLModelTrainNotif struct {
	NotifCorreId string `json:"notifCorreId"`
}

// NotificationData is NotificationData (TS 29.564, Nupf_EventExposure); Go
// reads correlationId to find the shared subscription (architecture
// section 9.5).
type NotificationData struct {
	CorrelationId     string            `json:"correlationId"`
	NotificationItems []json.RawMessage `json:"notificationItems"`
}

// NadrfDataRetrievalSubscription is NadrfDataRetrievalSubscription (TS 29.575,
// Nadrf_DataManagement).
type NadrfDataRetrievalSubscription struct {
	NotificationURI string             `json:"notificationURI"`
	TimePeriod      *models.TimeWindow `json:"timePeriod"`
	NotifCorrId     string             `json:"notifCorrId"`
}

// object is a message whose OpenAPI requires no member and that Go does not
// read, such as NwdafMLModelTrainSubscPatch (TS 29.520) and
// NadrfDataStoreRecord (TS 29.575): it decodes when it is a JSON object.
type object struct{}

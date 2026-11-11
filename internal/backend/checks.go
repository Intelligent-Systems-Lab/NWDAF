package backend

import (
	"encoding/json"
	"errors"

	adrfcompat "github.com/free5gc/nwdaf/internal/compat/adrf"
	wire "github.com/free5gc/nwdaf/internal/compat/mlmodel"
	trainingwire "github.com/free5gc/nwdaf/internal/compat/mlmodeltraining"
	"github.com/free5gc/openapi/models"
)

// Checks of the standard bodies that the internal API sends and receives.
// The NWDAF types use the compat parsers; the other types are decoded into
// their standard type.
var (
	checkProvisionSubscription = Body(wire.ParseMLModelProvisionSubscription)
	checkMonitorRegistration   = Body(wire.ParseMLModelMonitorRegistration)
	checkMonitorSubscription   = Body(wire.ParseMLModelMonitorSubscription)
	checkTrainingSubscription  = Body(trainingwire.ParseNwdafMLModelTrainSubsc)
	checkTrainingPatch         = Body(trainingwire.ParseNwdafMLModelTrainSubscPatch)
	checkSearchResult          = decodes[models.SearchResult]
	checkGroupIdentifiers      = decodes[models.GroupIdentifiers]
	checkSmfRegistrationInfo   = decodes[models.SmfRegistrationInfo]
	checkEventExposure         = decodes[models.NsmfEventExposure]
	checkDataStoreRecord       = decodes[adrfcompat.DataStoreRecord]
	checkRetrievalSubscription = decodes[adrfcompat.DataRetrievalSubscription]
	checkMLModelStoreRecord    = decodes[adrfcompat.MLModelStoreRecord]
	checkMLModelDeleteResults  = nonEmptyArray[adrfcompat.MLModelDeleteResult]
	checkEventsNotifications   = nonEmptyArray[models.NnwdafEventsSubscriptionNotification]
)

// checkEventExposureRequest also requires the members that NsmfEventExposure
// declares mandatory.
func checkEventExposureRequest(body []byte) error {
	var value models.NsmfEventExposure
	if err := json.Unmarshal(body, &value); err != nil {
		return err
	}
	if value.NotifId == "" || value.NotifUri == "" || len(value.EventSubs) == 0 {
		return errors.New("notifId, notifUri and eventSubs are required")
	}
	return nil
}

func decodes[T any](body []byte) error {
	var value T
	return json.Unmarshal(body, &value)
}

func nonEmptyArray[T any](body []byte) error {
	var values []T
	if err := json.Unmarshal(body, &values); err != nil {
		return err
	}
	if len(values) == 0 {
		return errors.New("the array must contain at least one item")
	}
	return nil
}

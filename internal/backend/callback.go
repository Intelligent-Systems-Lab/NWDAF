package backend

import (
	"encoding/json"
	"strings"

	wire "github.com/free5gc/nwdaf/internal/compat/mlmodel"
	trainingwire "github.com/free5gc/nwdaf/internal/compat/mlmodeltraining"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

// APIs whose notifications Go sends for a backend (architecture section 9.2).
const (
	apiEventsSubscription = "nnwdaf-eventssubscription"
	apiMLModelProvision   = "nnwdaf-mlmodelprovision"
	apiMLModelMonitor     = "nnwdaf-mlmodelmonitor"
	apiMLModelTraining    = "nnwdaf-mlmodeltraining"
)

// CallbackPrefix is the path under Go's SBI where the callbacks that Go
// writes for backends start (architecture section 9.4).
const CallbackPrefix = "/nnwdaf-callback/v1"

// notificationChecks maps each API whose notifications a backend sends
// through Go to the check of the notification body.
var notificationChecks = map[string]func([]byte) error{
	apiEventsSubscription: checkEventsNotifications,
	apiMLModelProvision:   Body(wire.ParseMLModelProvisionNotifications),
	apiMLModelMonitor:     Body(wire.ParseMLModelMonitorNotification),
	apiMLModelTraining:    Body(trainingwire.ParseNwdafMLModelTrainNotif),
}

// callbackField is the body field of a request that carries a backend
// callback, and the API whose notifications the callback receives.
type callbackField struct {
	name     string
	apiName  string
	optional bool
}

// rewriteCallback replaces the backend callback in field with Go's callback
// URI "{apiRoot}/nnwdaf-callback/v1/{role}/{apiName}{rest}", where rest is the
// callback after the endpoint of the role it starts with. When both roles
// have the same endpoint the callback goes to AnLF; the destination is the
// same.
func rewriteCallback(cfg *factory.Config, body []byte, field callbackField) ([]byte, *models.ProblemDetails) {
	pointer := "/" + field.name
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, invalidRequest(causeInvalidMsgFormat, "", err.Error())
	}
	raw, present := object[field.name]
	if !present {
		if field.optional {
			return body, nil
		}
		return nil, invalidRequest(causeMandatoryIEMissing, pointer, invalidParamReasonNotFound)
	}
	var callback string
	if err := json.Unmarshal(raw, &callback); err != nil {
		return nil, invalidRequest(causeMandatoryIEIncorrect, pointer, "is not a string")
	}
	for _, role := range []factory.Role{factory.RoleAnLF, factory.RoleMTLF} {
		endpoint, configured := cfg.RoleEndpoint(role)
		if !configured || !strings.HasPrefix(callback, endpoint+"/") {
			continue
		}
		uri := cfg.GetSbiUri() + CallbackPrefix + "/" + string(role) + "/" + field.apiName +
			strings.TrimPrefix(callback, endpoint)
		rewritten, err := wire.ReplaceStringField(body, field.name, uri)
		if err != nil {
			return nil, invalidRequest(causeInvalidMsgFormat, "", err.Error())
		}
		return rewritten, nil
	}
	return nil, invalidRequest(causeMandatoryIEIncorrect, pointer, "does not start with a configured role endpoint")
}

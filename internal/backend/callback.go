package backend

import (
	"encoding/json"
	"strings"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
)

// APIs whose notifications Go sends for a backend (architecture section 9.2).
const (
	apiEventsSubscription = "nnwdaf-eventssubscription"
	apiMLModelProvision   = "nnwdaf-mlmodelprovision"
	apiMLModelMonitor     = "nnwdaf-mlmodelmonitor"
	apiMLModelTraining    = "nnwdaf-mlmodeltraining"
)

// notificationChecks maps each API whose notifications a backend sends
// through Go to the check of the notification body.
var notificationChecks = map[string]func([]byte) *models.ProblemDetails{
	apiEventsSubscription: message.EventsNotifications.Check,
	apiMLModelProvision:   message.ProvisionNotifications.Check,
	apiMLModelMonitor:     message.MonitorNotification.Check,
	apiMLModelTraining:    message.TrainingNotification.Check,
}

// CallbackNotificationCheck returns the check of the notification that
// arrives on a callback URI for apiName, and false when Go writes no callback
// for apiName (architecture section 9.4).
func CallbackNotificationCheck(apiName string) (func([]byte) *models.ProblemDetails, bool) {
	if apiName == apiEventsSubscription {
		return nil, false
	}
	check, known := notificationChecks[apiName]
	return check, known
}

// callbackField is the body member of a request that carries a backend
// callback, and the API whose notifications the callback receives.
type callbackField struct {
	name    string
	apiName string
}

// rewriteCallback replaces the backend callback in field with Go's callback
// URI "{apiRoot}/nnwdaf-callback/v1/{role}/{apiName}{rest}", where rest is the
// callback after the endpoint of the role it starts with. When both roles
// have the same endpoint the callback goes to AnLF; the destination is the
// same. body has decoded as its message, so it is an object whose callback,
// when present, is a string; it lacks the callback only where the callback
// is optional, and then it is returned as is.
func rewriteCallback(cfg *factory.Config, body []byte, field callbackField) ([]byte, *models.ProblemDetails) {
	var object map[string]json.RawMessage
	var callback string
	err := json.Unmarshal(body, &object)
	if raw, present := object[field.name]; err == nil && present {
		err = json.Unmarshal(raw, &callback)
	}
	if err != nil || callback == "" {
		return body, systemFailure(err)
	}
	role, rest, found := callbackRole(cfg, callback)
	if !found {
		return nil, invalidRequest(causeMandatoryIEIncorrect, "/"+field.name, notARoleCallback)
	}
	object[field.name], err = json.Marshal(cfg.GetSbiUri() + factory.NwdafCallbackResURIPrefix + "/" +
		string(role) + "/" + field.apiName + rest)
	if err == nil {
		body, err = json.Marshal(object)
	}
	return body, systemFailure(err)
}

// systemFailure is the 500 for err, which Go cannot have caused by the
// request, or nil when err is nil.
func systemFailure(err error) *models.ProblemDetails {
	if err == nil {
		return nil
	}
	logger.BackendLog.Errorf("internal failure: %v", err)
	return openapi.ProblemDetailsSystemFailure(err.Error())
}

const notARoleCallback = "does not start with a configured role endpoint"

// callbackRole returns the role whose endpoint followed by "/" starts
// callback, and the rest of callback after the endpoint. When both roles
// have the same endpoint it is AnLF; the destination is the same.
func callbackRole(cfg *factory.Config, callback string) (factory.Role, string, bool) {
	for _, role := range []factory.Role{factory.RoleAnLF, factory.RoleMTLF} {
		endpoint, configured := cfg.RoleEndpoint(role)
		if configured && strings.HasPrefix(callback, endpoint+"/") {
			return role, strings.TrimPrefix(callback, endpoint), true
		}
	}
	return "", "", false
}

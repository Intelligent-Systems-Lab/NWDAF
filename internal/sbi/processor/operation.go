package processor

import (
	"errors"
	"fmt"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	wire "github.com/free5gc/nwdaf/internal/compat/mlmodel"
	trainingwire "github.com/free5gc/nwdaf/internal/compat/mlmodeltraining"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
)

// Operation is an external NWDAF service operation that Go forwards to the
// role that provides it (architecture section 3.1).
type Operation int

const (
	EventsSubscribe Operation = iota
	EventsUpdate
	EventsUnsubscribe
	ProvisionSubscribe
	ProvisionUpdate
	ProvisionUnsubscribe
	MonitorRegister
	MonitorDeregister
	MonitorSubscribe
	MonitorUpdate
	MonitorUnsubscribe
	TrainingSubscribe
	TrainingUpdate
	TrainingModify
	TrainingUnsubscribe
)

// operationContract is the role of an operation and the responses that
// TS 29.520 declares for it. Error statuses fall under the "default" response
// of every operation.
type operationContract struct {
	role factory.Role
	// success maps each declared success status to the check of its body; a
	// nil check means the status carries no body.
	success map[int]func([]byte) error
	// redirect reports whether the operation declares 307 and 308.
	redirect bool
}

var operationContracts = map[Operation]operationContract{
	EventsSubscribe:      {role: factory.RoleAnLF, success: created(checkEventsSubscription)},
	EventsUpdate:         {role: factory.RoleAnLF, redirect: true, success: updated(checkEventsSubscription)},
	EventsUnsubscribe:    {role: factory.RoleAnLF, redirect: true, success: deleted()},
	ProvisionSubscribe:   {role: factory.RoleMTLF, success: created(checkProvisionSubscription)},
	ProvisionUpdate:      {role: factory.RoleMTLF, redirect: true, success: updated(checkProvisionSubscription)},
	ProvisionUnsubscribe: {role: factory.RoleMTLF, redirect: true, success: deleted()},
	MonitorRegister:      {role: factory.RoleMTLF, success: created(checkMonitorRegistration)},
	MonitorDeregister:    {role: factory.RoleMTLF, redirect: true, success: deleted()},
	MonitorSubscribe:     {role: factory.RoleAnLF, success: created(checkMonitorSubscription)},
	MonitorUpdate:        {role: factory.RoleAnLF, redirect: true, success: updated(checkMonitorSubscription)},
	MonitorUnsubscribe:   {role: factory.RoleAnLF, redirect: true, success: deleted()},
	TrainingSubscribe:    {role: factory.RoleMTLF, success: created(checkTrainingSubscription)},
	TrainingUpdate:       {role: factory.RoleMTLF, redirect: true, success: updated(checkTrainingSubscription)},
	TrainingModify:       {role: factory.RoleMTLF, redirect: true, success: updated(checkTrainingSubscription)},
	TrainingUnsubscribe:  {role: factory.RoleMTLF, redirect: true, success: deleted()},
}

// created is the success of a create: 201 with the resource.
func created(check func([]byte) error) map[int]func([]byte) error {
	return map[int]func([]byte) error{http.StatusCreated: check}
}

// updated is the success of an update: 200 with the resource, or 204.
func updated(check func([]byte) error) map[int]func([]byte) error {
	return map[int]func([]byte) error{http.StatusOK: check, http.StatusNoContent: nil}
}

// deleted is the success of a delete: 204.
func deleted() map[int]func([]byte) error {
	return map[int]func([]byte) error{http.StatusNoContent: nil}
}

// ForwardOperation forwards an external request to the backend of the role
// that provides operation and writes the backend response to c as is
// (architecture section 9.3). body is the request body that the handler has
// already checked. It returns the problem to answer instead when the role is
// not configured, the backend does not answer, or the backend response does
// not conform to the operation.
func (p *Processor) ForwardOperation(c *gin.Context, operation Operation, body []byte) *models.ProblemDetails {
	request := backend.ForwardRequest{
		Method:      c.Request.Method,
		Path:        c.Request.URL.EscapedPath(),
		RawQuery:    c.Request.URL.RawQuery,
		ContentType: c.GetHeader("Content-Type"),
		Body:        body,
	}
	contract := operationContracts[operation]
	response, problem := backend.Forward(c.Request.Context(), p.config(), contract.role, request)
	if problem != nil {
		return problem
	}
	if err := contract.check(response); err != nil {
		logger.ProcLog.Errorf("%s backend answered %s %s with a nonconforming response: %v",
			contract.role, request.Method, request.Path, err)
		return openapi.ProblemDetailsSystemFailure("the backend response does not conform to the operation")
	}
	if response.Location != "" {
		c.Header("Location", response.Location)
	}
	if len(response.Body) == 0 {
		c.Status(response.StatusCode)
		return nil
	}
	c.Data(response.StatusCode, response.ContentType, response.Body)
	return nil
}

func (o operationContract) check(response *backend.ForwardResponse) error {
	status := response.StatusCode
	if status >= http.StatusBadRequest {
		return nil
	}
	if o.redirect && (status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect) {
		if response.Location == "" {
			return fmt.Errorf("status %d has no Location", status)
		}
		return nil
	}
	checkBody, declared := o.success[status]
	if !declared {
		return fmt.Errorf("status %d is not declared for the operation", status)
	}
	if status == http.StatusCreated && response.Location == "" {
		return errors.New("status 201 has no Location")
	}
	if checkBody == nil {
		if len(response.Body) != 0 {
			return fmt.Errorf("status %d carries a body", status)
		}
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(response.ContentType)
	if err != nil || mediaType != "application/json" {
		return fmt.Errorf("status %d body is not application/json", status)
	}
	return checkBody(response.Body)
}

func checkEventsSubscription(body []byte) error {
	var value models.NnwdafEventsSubscription
	return openapi.Deserialize(&value, body, "application/json")
}

func checkProvisionSubscription(body []byte) error {
	_, err := wire.ParseMLModelProvisionSubscription(body)
	return err
}

func checkMonitorRegistration(body []byte) error {
	_, err := wire.ParseMLModelMonitorRegistration(body)
	return err
}

func checkMonitorSubscription(body []byte) error {
	_, err := wire.ParseMLModelMonitorSubscription(body)
	return err
}

func checkTrainingSubscription(body []byte) error {
	_, err := trainingwire.ParseNwdafMLModelTrainSubsc(body)
	return err
}

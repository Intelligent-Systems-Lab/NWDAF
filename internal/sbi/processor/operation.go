package processor

import (
	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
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
// TS 29.520 declares for it.
type operationContract struct {
	role      factory.Role
	responses backend.Responses
}

var (
	checkEventsSubscription    = message.EventsSubscription.Check
	checkProvisionSubscription = message.ProvisionSubscription.Check
	checkMonitorRegistration   = message.MonitorRegistration.Check
	checkMonitorSubscription   = message.MonitorSubscription.Check
	checkTrainingSubscription  = message.TrainingSubscription.Check
)

var operationContracts = map[Operation]operationContract{
	EventsSubscribe:   {role: factory.RoleAnLF, responses: backend.Created(message.EventsSubscriptionCreated.Check)},
	EventsUpdate:      {role: factory.RoleAnLF, responses: backend.Updated(checkEventsSubscription)},
	EventsUnsubscribe: {role: factory.RoleAnLF, responses: backend.NoContent()},
	ProvisionSubscribe: {
		role: factory.RoleMTLF, responses: backend.Created(message.ProvisionSubscriptionCreation.Check),
	},
	ProvisionUpdate:      {role: factory.RoleMTLF, responses: backend.Updated(checkProvisionSubscription)},
	ProvisionUnsubscribe: {role: factory.RoleMTLF, responses: backend.NoContent()},
	MonitorRegister:      {role: factory.RoleMTLF, responses: backend.Created(checkMonitorRegistration)},
	MonitorDeregister:    {role: factory.RoleMTLF, responses: backend.NoContent()},
	MonitorSubscribe:     {role: factory.RoleAnLF, responses: backend.Created(checkMonitorSubscription)},
	MonitorUpdate:        {role: factory.RoleAnLF, responses: backend.Updated(checkMonitorSubscription)},
	MonitorUnsubscribe:   {role: factory.RoleAnLF, responses: backend.NoContent()},
	TrainingSubscribe:    {role: factory.RoleMTLF, responses: backend.Created(message.TrainingSubscriptionCreated.Check)},
	TrainingUpdate:       {role: factory.RoleMTLF, responses: backend.Updated(checkTrainingSubscription)},
	TrainingModify:       {role: factory.RoleMTLF, responses: backend.Updated(checkTrainingSubscription)},
	TrainingUnsubscribe:  {role: factory.RoleMTLF, responses: backend.NoContent()},
}

// ForwardOperation forwards an external request to the backend of the role
// that provides operation and writes the backend response to c as is
// (architecture section 9.3). body is the request body that the handler has
// already checked. It returns the problem to answer instead when the role is
// not configured, the backend does not answer, or the backend response does
// not conform to the operation.
func (p *Processor) ForwardOperation(c *gin.Context, operation Operation, body []byte) *models.ProblemDetails {
	contract := operationContracts[operation]
	uri := c.Request.URL.EscapedPath()
	if c.Request.URL.RawQuery != "" {
		uri += "?" + c.Request.URL.RawQuery
	}
	return p.forward(c, contract.role, consumer.Request{
		Method:      c.Request.Method,
		URI:         uri,
		ContentType: c.GetHeader("Content-Type"),
		Body:        body,
	}, contract.responses)
}

// forward sends request to the backend of role, with request.URI after the
// role's endpoint, and writes its response to c as is. It returns the problem
// to answer instead when the role is not configured, the backend does not
// answer, or the backend response does not conform to responses.
func (p *Processor) forward(
	c *gin.Context,
	role factory.Role,
	request consumer.Request,
	responses backend.Responses,
) *models.ProblemDetails {
	response, problem := backend.Forward(c.Request.Context(), p.config(), role, request)
	if problem != nil {
		return problem
	}
	if err := responses.Check(response.StatusCode, response.ContentType, response.Location,
		response.Body); err != nil {
		logger.ProcLog.Errorf("%s backend answered %s %s with a nonconforming response: %v",
			role, request.Method, request.URI, err)
		return openapi.ProblemDetailsSystemFailure("the backend response does not conform to the operation")
	}
	backend.WriteResponse(c, response)
	return nil
}

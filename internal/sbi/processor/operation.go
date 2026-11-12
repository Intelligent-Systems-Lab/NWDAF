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

// operationContract is the role of an operation and the decoder of the body
// of its success, nil when the success has no body.
type operationContract struct {
	role     factory.Role
	response backend.ResponseDecoder
}

var (
	eventsResponse    = message.EventsSubscription.DecodeResponse
	provisionResponse = message.ProvisionSubscription.DecodeResponse
	monitorResponse   = message.MonitorSubscription.DecodeResponse
	trainingResponse  = message.TrainingSubscription.DecodeResponse
)

var operationContracts = map[Operation]operationContract{
	EventsSubscribe:      {role: factory.RoleAnLF, response: eventsResponse},
	EventsUpdate:         {role: factory.RoleAnLF, response: eventsResponse},
	EventsUnsubscribe:    {role: factory.RoleAnLF},
	ProvisionSubscribe:   {role: factory.RoleMTLF, response: provisionResponse},
	ProvisionUpdate:      {role: factory.RoleMTLF, response: provisionResponse},
	ProvisionUnsubscribe: {role: factory.RoleMTLF},
	MonitorRegister:      {role: factory.RoleMTLF, response: message.MonitorRegistration.DecodeResponse},
	MonitorDeregister:    {role: factory.RoleMTLF},
	MonitorSubscribe:     {role: factory.RoleAnLF, response: monitorResponse},
	MonitorUpdate:        {role: factory.RoleAnLF, response: monitorResponse},
	MonitorUnsubscribe:   {role: factory.RoleAnLF},
	TrainingSubscribe:    {role: factory.RoleMTLF, response: trainingResponse},
	TrainingUpdate:       {role: factory.RoleMTLF, response: trainingResponse},
	TrainingModify:       {role: factory.RoleMTLF, response: trainingResponse},
	TrainingUnsubscribe:  {role: factory.RoleMTLF},
}

// ForwardOperation forwards an external request to the backend of the role
// that provides operation and writes the backend response to c as is
// (architecture section 9.3). body is the request body that the handler has
// already checked. It returns the problem to answer instead when the role is
// not configured, the backend does not answer, or the body of the backend
// response does not decode as the operation's.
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
	}, contract.response)
}

// forward sends request to the backend of role, with request.URI after the
// role's endpoint, and writes its response to c as is. It returns the problem
// to answer instead when the role is not configured, the backend does not
// answer, or the body of a backend success does not decode with decode (D25).
func (p *Processor) forward(
	c *gin.Context,
	role factory.Role,
	request consumer.Request,
	decode backend.ResponseDecoder,
) *models.ProblemDetails {
	response, problem := backend.Forward(c.Request.Context(), p.config(), role, request)
	if problem != nil {
		return problem
	}
	if err := backend.DecodeResponse(response, decode); err != nil {
		logger.ProcLog.Errorf("%s backend answered %s %s with a body that does not decode: %v",
			role, request.Method, request.URI, err)
		return openapi.ProblemDetailsSystemFailure("the backend response does not decode")
	}
	backend.WriteResponse(c, response)
	return nil
}

package processor

import (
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
// TS 29.520 declares for it.
type operationContract struct {
	role      factory.Role
	responses backend.Responses
}

var (
	checkEventsSubscription    = backend.Body(parseEventsSubscription)
	checkProvisionSubscription = backend.Body(wire.ParseMLModelProvisionSubscription)
	checkMonitorRegistration   = backend.Body(wire.ParseMLModelMonitorRegistration)
	checkMonitorSubscription   = backend.Body(wire.ParseMLModelMonitorSubscription)
	checkTrainingSubscription  = backend.Body(trainingwire.ParseNwdafMLModelTrainSubsc)
)

var operationContracts = map[Operation]operationContract{
	EventsSubscribe:      {role: factory.RoleAnLF, responses: backend.Created(checkEventsSubscription)},
	EventsUpdate:         {role: factory.RoleAnLF, responses: backend.Updated(checkEventsSubscription)},
	EventsUnsubscribe:    {role: factory.RoleAnLF, responses: backend.NoContent()},
	ProvisionSubscribe:   {role: factory.RoleMTLF, responses: backend.Created(checkProvisionSubscription)},
	ProvisionUpdate:      {role: factory.RoleMTLF, responses: backend.Updated(checkProvisionSubscription)},
	ProvisionUnsubscribe: {role: factory.RoleMTLF, responses: backend.NoContent()},
	MonitorRegister:      {role: factory.RoleMTLF, responses: backend.Created(checkMonitorRegistration)},
	MonitorDeregister:    {role: factory.RoleMTLF, responses: backend.NoContent()},
	MonitorSubscribe:     {role: factory.RoleAnLF, responses: backend.Created(checkMonitorSubscription)},
	MonitorUpdate:        {role: factory.RoleAnLF, responses: backend.Updated(checkMonitorSubscription)},
	MonitorUnsubscribe:   {role: factory.RoleAnLF, responses: backend.NoContent()},
	TrainingSubscribe:    {role: factory.RoleMTLF, responses: backend.Created(checkTrainingSubscription)},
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
	return p.forward(c, contract.role, backend.ForwardRequest{
		Method:      c.Request.Method,
		Path:        c.Request.URL.EscapedPath(),
		RawQuery:    c.Request.URL.RawQuery,
		ContentType: c.GetHeader("Content-Type"),
		Body:        body,
	}, contract.responses)
}

// forward sends request to the backend of role and writes its response to c
// as is. It returns the problem to answer instead when the role is not
// configured, the backend does not answer, or the backend response does not
// conform to responses.
func (p *Processor) forward(
	c *gin.Context,
	role factory.Role,
	request backend.ForwardRequest,
	responses backend.Responses,
) *models.ProblemDetails {
	response, problem := backend.Forward(c.Request.Context(), p.config(), role, request)
	if problem != nil {
		return problem
	}
	if err := responses.Check(response.StatusCode, response.ContentType, response.Location,
		response.Body); err != nil {
		logger.ProcLog.Errorf("%s backend answered %s %s with a nonconforming response: %v",
			role, request.Method, request.Path, err)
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

func parseEventsSubscription(body []byte) (*models.NnwdafEventsSubscription, error) {
	var value models.NnwdafEventsSubscription
	if err := openapi.Deserialize(&value, body, "application/json"); err != nil {
		return nil, err
	}
	return &value, nil
}

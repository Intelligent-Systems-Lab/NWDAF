package backend

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

// Causes of the errors that Go generates on the internal API (architecture
// section 9.1, TS 29.500 Table 5.2.7.2-1); the causes of a body that does not
// conform are message.CauseInvalidMsgFormat and message.CauseMandatoryIEMissing.
const (
	causeMandatoryIEIncorrect       = "MANDATORY_IE_INCORRECT"
	causeMandatoryQueryParamMissing = "MANDATORY_QUERY_PARAM_MISSING"
	causeTimedOutRequest            = "TIMED_OUT_REQUEST"
	invalidParamReasonNotFound      = "is missing"
)

// RoleNotConfiguredProblem answers an external operation whose role has no
// configured backend (D22-1).
func RoleNotConfiguredProblem(role factory.Role) *models.ProblemDetails {
	return &models.ProblemDetails{
		Status: http.StatusNotImplemented,
		Title:  http.StatusText(http.StatusNotImplemented),
		Detail: fmt.Sprintf("the %s role that provides this operation is not configured", role),
	}
}

// writeGoProblem writes a problem that Go generates on the internal API.
func writeGoProblem(c *gin.Context, problem *models.ProblemDetails) {
	c.Header(ResponseSourceHeader, ResponseSourceGo)
	util.GinProblemJson(c, problem)
}

// invalidRequest is the 400 for a request that Go does not send: param is the
// JSON pointer or header name at fault, or empty when the message as a whole
// does not conform.
func invalidRequest(cause, param, reason string) *models.ProblemDetails {
	problem := &models.ProblemDetails{
		Status: http.StatusBadRequest,
		Cause:  cause,
		Detail: reason,
	}
	if param != "" {
		problem.InvalidParams = []models.InvalidParam{{Param: param, Reason: reason}}
	}
	return problem
}

// missingHeader is the 400 for a mandatory internal header that is absent.
func missingHeader(name string) *models.ProblemDetails {
	return invalidRequest(message.CauseMandatoryIEMissing, name, invalidParamReasonNotFound)
}

// noResponseProblem is the answer when the NF that Go sent a request to did
// not answer: 504 when it timed out, 502 otherwise.
func noResponseProblem(err error) *models.ProblemDetails {
	if timedOut(err) {
		return &models.ProblemDetails{Status: http.StatusGatewayTimeout, Cause: causeTimedOutRequest}
	}
	return &models.ProblemDetails{Status: http.StatusBadGateway}
}

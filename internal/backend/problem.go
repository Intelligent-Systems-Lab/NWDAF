package backend

import (
	"fmt"
	"net/http"

	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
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

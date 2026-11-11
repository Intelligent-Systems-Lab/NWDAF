package mlmodeltraining

import (
	"errors"
	"net/http"

	"github.com/free5gc/openapi/models"
)

func ProblemDetailsForValidation(err error) (*models.ProblemDetails, bool) {
	if err == nil {
		return nil, false
	}
	var invalid *InvalidMessageError
	if !errors.As(err, &invalid) {
		return nil, false
	}
	invalidParams := make([]models.InvalidParam, 0, len(invalid.Violations))
	for _, violation := range invalid.Violations {
		invalidParams = append(invalidParams, models.InvalidParam{
			Param:  violation.Parameter,
			Reason: violation.Reason,
		})
	}
	return &models.ProblemDetails{
		Status:        http.StatusBadRequest,
		Title:         http.StatusText(http.StatusBadRequest),
		Cause:         "INVALID_MSG_FORMAT",
		Detail:        err.Error(),
		InvalidParams: invalidParams,
	}, true
}

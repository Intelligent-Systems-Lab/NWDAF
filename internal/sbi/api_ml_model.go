package sbi

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/backend"
	wire "github.com/free5gc/nwdaf/internal/compat/mlmodel"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
)

const mlModelMonitorServiceName models.ServiceName = "nnwdaf-mlmodelmonitor"

func (s *Server) getMLModelProvisionRoutes() []Route {
	return []Route{
		{
			Name: "CreateNWDAFMLModelProvisionSubscription", Method: http.MethodPost,
			Pattern: "/subscriptions", APIFunc: s.HandleCreateMLModelProvision,
		},
		{
			Name: "ReplaceNWDAFMLModelProvisionSubscription", Method: http.MethodPut,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleReplaceMLModelProvision,
		},
		{
			Name: "DeleteNWDAFMLModelProvisionSubscription", Method: http.MethodDelete,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleDeleteMLModelProvision,
		},
	}
}

func (s *Server) getMLModelMonitorRoutes() []Route {
	return []Route{
		{
			Name: "CreateNWDAFMLModelMonitoringRegistration", Method: http.MethodPost,
			Pattern: "/registrations", APIFunc: s.HandleCreateMLModelMonitorRegistration,
		},
		{
			Name: "DeleteNWDAFMLModelMonitoringRegistration", Method: http.MethodDelete,
			Pattern: "/registrations/:registrationId", APIFunc: s.HandleDeleteMLModelMonitorRegistration,
		},
		{
			Name: "CreateNWDAFMLModelMonitoringSubscription", Method: http.MethodPost,
			Pattern: "/subscriptions", APIFunc: s.HandleCreateMLModelMonitorSubscription,
		},
		{
			Name: "ReplaceNWDAFMLModelMonitoringSubscription", Method: http.MethodPut,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleReplaceMLModelMonitorSubscription,
		},
		{
			Name: "DeleteNWDAFMLModelMonitoringSubscription", Method: http.MethodDelete,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleDeleteMLModelMonitorSubscription,
		},
	}
}

func (s *Server) HandleCreateMLModelProvision(c *gin.Context) {
	s.forwardWithBody(c, processor.ProvisionSubscribe, "application/json",
		checkBody(wire.ParseMLModelProvisionSubscription), nil)
}

func (s *Server) HandleReplaceMLModelProvision(c *gin.Context) {
	s.forwardWithBody(c, processor.ProvisionUpdate, "application/json",
		checkBody(wire.ParseMLModelProvisionSubscription), nil)
}

func (s *Server) HandleDeleteMLModelProvision(c *gin.Context) {
	s.forward(c, processor.ProvisionUnsubscribe, nil)
}

func (s *Server) HandleCreateMLModelMonitorRegistration(c *gin.Context) {
	s.forwardWithBody(c, processor.MonitorRegister, "application/json",
		checkBody(wire.ParseMLModelMonitorRegistration), nil)
}

func (s *Server) HandleDeleteMLModelMonitorRegistration(c *gin.Context) {
	s.forward(c, processor.MonitorDeregister, nil)
}

func (s *Server) HandleCreateMLModelMonitorSubscription(c *gin.Context) {
	s.forwardWithBody(c, processor.MonitorSubscribe, "application/json",
		checkBody(wire.ParseMLModelMonitorSubscription), nil)
}

func (s *Server) HandleReplaceMLModelMonitorSubscription(c *gin.Context) {
	s.forwardWithBody(c, processor.MonitorUpdate, "application/json",
		checkBody(wire.ParseMLModelMonitorSubscription), nil)
}

func (s *Server) HandleDeleteMLModelMonitorSubscription(c *gin.Context) {
	s.forward(c, processor.MonitorUnsubscribe, nil)
}

// checkBody adapts a compat parser to the body check of an operation.
func checkBody[T any](parse func([]byte) (T, error)) func([]byte) error {
	return func(body []byte) error {
		_, err := parse(body)
		return err
	}
}

// forwardWithBody reads and checks the request body, then forwards it.
func (s *Server) forwardWithBody(
	c *gin.Context,
	operation processor.Operation,
	mediaType string,
	check func([]byte) error,
	checkProblem func(error) *models.ProblemDetails,
) {
	body, ok := s.readMLModelBodyWithMediaTypeAndProblem(c, mediaType, check, checkProblem)
	if !ok {
		return
	}
	s.forward(c, operation, body)
}

// forward hands an external request to the processor, which writes the
// backend response; a problem the processor returns is written here.
func (s *Server) forward(c *gin.Context, operation processor.Operation, body []byte) {
	if problem := s.processor.ForwardOperation(c, operation, body); problem != nil {
		util.GinProblemJson(c, problem)
	}
}

func (s *Server) readMLModelBody(c *gin.Context, validate func([]byte) error) ([]byte, bool) {
	return s.readMLModelBodyWithMediaType(c, "application/json", validate)
}

func (s *Server) readMLModelBodyWithMediaType(
	c *gin.Context,
	expectedMediaType string,
	validate func([]byte) error,
) ([]byte, bool) {
	return s.readMLModelBodyWithMediaTypeAndProblem(c, expectedMediaType, validate, nil)
}

func (s *Server) readMLModelBodyWithMediaTypeAndProblem(
	c *gin.Context,
	expectedMediaType string,
	validate func([]byte) error,
	validationProblem func(error) *models.ProblemDetails,
) ([]byte, bool) {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != expectedMediaType {
		util.GinProblemJson(c, &models.ProblemDetails{
			Status: http.StatusUnsupportedMediaType,
			Title:  http.StatusText(http.StatusUnsupportedMediaType),
			Cause:  "UNSUPPORTED_MEDIA_TYPE",
			Detail: "Content-Type must be " + expectedMediaType,
		})
		return nil, false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, backend.MaxStandardMLModelBodyBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			util.GinProblemJson(c, &models.ProblemDetails{
				Status: http.StatusRequestEntityTooLarge,
				Title:  http.StatusText(http.StatusRequestEntityTooLarge),
				Cause:  "REQUEST_TOO_LARGE",
				Detail: "ML model service body exceeds the configured transport limit",
			})
			return nil, false
		}
		util.GinProblemJson(c, &models.ProblemDetails{
			Status: http.StatusInternalServerError,
			Title:  http.StatusText(http.StatusInternalServerError),
			Detail: "could not read ML model service body",
		})
		return nil, false
	}
	if validateErr := validate(body); validateErr != nil {
		if validationProblem != nil {
			if problem := validationProblem(validateErr); problem != nil {
				util.GinProblemJson(c, problem)
				return nil, false
			}
		}
		util.GinProblemJson(c, openapi.ProblemDetailsMalformedReqSyntax(validateErr.Error()))
		return nil, false
	}
	return body, true
}

func writeMLModelResponse(
	c *gin.Context,
	response *backend.StandardResponse,
	problem *models.ProblemDetails,
) {
	if problem != nil {
		util.GinProblemJson(c, problem)
		return
	}
	if response == nil {
		writeMLModelUnavailable(c)
		return
	}
	if response.Location != "" {
		c.Header("Location", response.Location)
	}
	if response.StatusCode == http.StatusNoContent ||
		response.StatusCode == http.StatusTemporaryRedirect ||
		response.StatusCode == http.StatusPermanentRedirect {
		c.Status(response.StatusCode)
		return
	}
	c.Data(response.StatusCode, "application/json", response.Body)
}

func writeMLModelUnavailable(c *gin.Context) {
	util.GinProblemJson(c, &models.ProblemDetails{
		Status: http.StatusServiceUnavailable,
		Title:  http.StatusText(http.StatusServiceUnavailable),
		Detail: "requested ML model service capability is temporarily unavailable",
	})
}

package backend

import (
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/consumer"
	"github.com/free5gc/openapi/models"
)

const (
	jsonMediaType       = "application/json"
	mergePatchMediaType = "application/merge-patch+json"
)

// standardOperation is a standard operation that a backend asks Go to send to
// another NF (architecture section 9.2). Go sends it with the same method,
// path, query and body to the target API root.
type standardOperation struct {
	method string
	path   string
	// nrf sends the request to the configured nrfUri instead of the
	// X-NWDAF-Target-Api-Root header.
	nrf bool
	// query lists the mandatory query parameters.
	query []string
	// mediaType is the request body media type, empty when there is no body.
	mediaType string
	request   func([]byte) error
	callback  *callbackField
	responses Responses
}

// handleStandard sends a standard operation to the target API root and
// returns the NF response to the backend.
func (s *Server) handleStandard(operation standardOperation) gin.HandlerFunc {
	return func(c *gin.Context) {
		apiRoot, problem := s.targetAPIRoot(c, operation.nrf)
		if problem == nil {
			problem = mandatoryQuery(c, operation.query)
		}
		var body []byte
		if problem == nil && operation.mediaType != "" {
			body, problem = s.requestBody(c, operation.mediaType, operation.request, operation.callback)
		}
		if problem != nil {
			writeGoProblem(c, problem)
			return
		}
		uri := apiRoot + c.Request.URL.EscapedPath()
		if c.Request.URL.RawQuery != "" {
			uri += "?" + c.Request.URL.RawQuery
		}
		s.send(c, consumer.Request{
			Method:      c.Request.Method,
			URI:         uri,
			ContentType: c.GetHeader("Content-Type"),
			Body:        body,
		}, operation.responses)
	}
}

// HandleSendNotification serves POST /internal/notifications/{apiName}: Go
// checks the notification and posts it to X-NWDAF-Target-Uri (D18-1).
func (s *Server) HandleSendNotification(c *gin.Context) {
	check, known := notificationChecks[c.Param("apiName")]
	if !known {
		writeGoProblem(c, &models.ProblemDetails{Status: http.StatusNotFound})
		return
	}
	target, problem := absoluteHTTPURI(c, TargetURIHeader)
	var body []byte
	if problem == nil {
		body, problem = s.requestBody(c, jsonMediaType, check, nil)
	}
	if problem != nil {
		writeGoProblem(c, problem)
		return
	}
	s.send(c, consumer.Request{
		Method:      http.MethodPost,
		URI:         target,
		ContentType: c.GetHeader("Content-Type"),
		Body:        body,
	}, NoContent())
}

// targetAPIRoot is the configured nrfUri for NRF discovery, and the
// X-NWDAF-Target-Api-Root header otherwise.
func (s *Server) targetAPIRoot(c *gin.Context, nrf bool) (string, *models.ProblemDetails) {
	if nrf {
		return s.cfg.GetNrfUri(), nil
	}
	apiRoot, problem := absoluteHTTPURI(c, TargetAPIRootHeader)
	if problem != nil {
		return "", problem
	}
	if strings.Contains(apiRoot, "?") || strings.HasSuffix(apiRoot, "/") {
		return "", invalidRequest(causeMandatoryIEIncorrect, TargetAPIRootHeader,
			"is not an apiRoot without query and trailing /")
	}
	return apiRoot, nil
}

// absoluteHTTPURI reads the mandatory header name, an absolute HTTP(S) URI.
func absoluteHTTPURI(c *gin.Context, name string) (string, *models.ProblemDetails) {
	value := c.GetHeader(name)
	if value == "" {
		return "", missingHeader(name)
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
		parsed.Fragment != "" {
		return "", invalidRequest(causeMandatoryIEIncorrect, name, "is not an absolute HTTP(S) URI")
	}
	return value, nil
}

func mandatoryQuery(c *gin.Context, names []string) *models.ProblemDetails {
	for _, name := range names {
		if c.Query(name) == "" {
			return invalidRequest(causeMandatoryQueryParamMissing, name, invalidParamReasonNotFound)
		}
	}
	return nil
}

// requestBody reads the body, checks it and rewrites its callback.
func (s *Server) requestBody(
	c *gin.Context,
	mediaType string,
	check func([]byte) error,
	callback *callbackField,
) ([]byte, *models.ProblemDetails) {
	received, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || received != mediaType {
		return nil, invalidRequest(message.CauseInvalidMsgFormat, "Content-Type", "must be "+mediaType)
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return nil, invalidRequest(message.CauseInvalidMsgFormat, "", err.Error())
	}
	if err = check(body); err != nil {
		return nil, message.Problem(err)
	}
	if callback == nil {
		return body, nil
	}
	return rewriteCallback(s.cfg, body, *callback)
}

// send sends request and returns the NF response to the backend as is,
// marked PEER or PEER_INVALID by whether it conforms to responses (D18-4).
func (s *Server) send(c *gin.Context, request consumer.Request, responses Responses) {
	response, err := s.consumer.Send(c.Request.Context(), request)
	writeNFResponse(c, request, response, err, responses)
}

// writeNFResponse returns response, the answer of the NF to request, to the
// backend as is, marked PEER or PEER_INVALID by whether it conforms to
// responses; err means that the NF did not answer (D18-4).
func writeNFResponse(
	c *gin.Context,
	request consumer.Request,
	response *consumer.Response,
	err error,
	responses Responses,
) {
	if err != nil {
		logger.BackendLog.Warnf("%s %s got no response: %v", request.Method, request.URI, err)
		writeGoProblem(c, noResponseProblem(err))
		return
	}
	source := ResponseSourcePeer
	if err = responses.Check(response.StatusCode, response.ContentType, response.Location,
		response.Body); err != nil {
		logger.BackendLog.Warnf("%s %s answered with a nonconforming response: %v", request.Method, request.URI, err)
		source = ResponseSourcePeerInvalid
	}
	c.Header(ResponseSourceHeader, source)
	if response.Location != "" {
		c.Header("Location", response.Location)
	}
	if len(response.Body) == 0 {
		c.Status(response.StatusCode)
		return
	}
	c.Data(response.StatusCode, response.ContentType, response.Body)
}

package sbi

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/nwdaf/internal/util"
	"github.com/free5gc/openapi/models"
)

const (
	jsonMediaType       = "application/json"
	mergePatchMediaType = "application/merge-patch+json"
	// maxBodyBytes is the largest request body the NWDAF processes.
	maxBodyBytes = 4 * 1024 * 1024
)

// forwardWithBody reads the request body of mediaType, checks it against
// request and forwards it as received.
func (s *Server) forwardWithBody(
	c *gin.Context,
	operation processor.Operation,
	mediaType string,
	request *message.Message,
) {
	body, problem := readBody(c, mediaType)
	if problem == nil {
		if err := request.Check(body); err != nil {
			problem = message.Problem(err)
		}
	}
	if problem != nil {
		util.GinProblemJson(c, problem)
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

// readBody reads a request body of mediaType within maxBodyBytes (TS 29.500
// section 5.2.7.2: 415 for another content format, with Accept-Patch for a
// PATCH, and 413 for a larger content).
func readBody(c *gin.Context, mediaType string) ([]byte, *models.ProblemDetails) {
	received, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || received != mediaType {
		if c.Request.Method == http.MethodPatch {
			c.Header("Accept-Patch", mediaType)
		}
		return nil, &models.ProblemDetails{
			Status: http.StatusUnsupportedMediaType,
			Title:  http.StatusText(http.StatusUnsupportedMediaType),
			Detail: "Content-Type must be " + mediaType,
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes))
	if err == nil {
		return body, nil
	}
	if maxBytesError := new(http.MaxBytesError); errors.As(err, &maxBytesError) {
		return nil, &models.ProblemDetails{
			Status: http.StatusRequestEntityTooLarge,
			Title:  http.StatusText(http.StatusRequestEntityTooLarge),
			Detail: "the body exceeds the size the NWDAF processes",
		}
	}
	logger.SBILog.Errorf("read request body: %v", err)
	return nil, &models.ProblemDetails{
		Status: http.StatusInternalServerError,
		Title:  http.StatusText(http.StatusInternalServerError),
		Cause:  "SYSTEM_FAILURE",
		Detail: "could not read the request body",
	}
}

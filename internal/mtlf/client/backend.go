package client

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/free5gc/nwdaf/internal/backend"
)

type BackendClient struct {
	endpoint   string
	timeout    time.Duration
	httpClient *http.Client
}

func NewBackendClient(
	endpoint string,
	timeout time.Duration,
	httpClient *http.Client,
) (*BackendClient, error) {
	if timeout <= 0 {
		return nil, errors.New("MTLF backend timeout must be positive")
	}
	parsed, err := url.ParseRequestURI(strings.TrimSpace(endpoint))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return nil, errors.New("MTLF backend endpoint must be an absolute HTTP(S) URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/") {
		return nil, errors.New("MTLF backend endpoint must be an HTTP(S) origin")
	}
	if port := parsed.Port(); port != "" {
		portNumber, portErr := strconv.Atoi(port)
		if portErr != nil || portNumber < 1 || portNumber > 65535 {
			return nil, errors.New("MTLF backend endpoint port must be between 1 and 65535")
		}
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &BackendClient{
		endpoint:   strings.ToLower(parsed.Scheme) + "://" + parsed.Host,
		timeout:    timeout,
		httpClient: httpClient,
	}, nil
}

func (c *BackendClient) DeliverAdrfRetrievalNotification(
	parent context.Context,
	body []byte,
) (*backend.StandardResponse, error) {
	return backend.ExecuteStandardRequest(
		parent,
		c.httpClient,
		c.timeout,
		http.MethodPost,
		c.endpoint+"/internal/v1/adrf-data-management/retrieval-notifications",
		body,
		"deliver ADRF retrieval notification",
		backend.StandardOperationContract{
			SuccessValidators: map[int]func([]byte) error{
				http.StatusNoContent: func(body []byte) error {
					if len(body) != 0 {
						return errors.New("204 response must not contain a body")
					}
					return nil
				},
			},
			ErrorStatuses: backend.ErrorStatuses(
				http.StatusBadRequest,
				http.StatusNotFound,
				http.StatusRequestEntityTooLarge,
				http.StatusUnsupportedMediaType,
				http.StatusTooManyRequests,
				http.StatusInternalServerError,
				http.StatusBadGateway,
				http.StatusServiceUnavailable,
			),
		},
	)
}

func (c *BackendClient) PutTrainingDataDescriptor(
	parent context.Context,
	descriptorID string,
	body []byte,
) (*backend.StandardResponse, error) {
	return backend.ExecuteStandardRequest(
		parent,
		c.httpClient,
		c.timeout,
		http.MethodPut,
		c.endpoint+"/internal/v1/anlf/training-data-descriptors/"+descriptorID,
		body,
		"put training-data descriptor",
		backend.StandardOperationContract{
			SuccessValidators: map[int]func([]byte) error{
				http.StatusNoContent: func(body []byte) error {
					if len(body) != 0 {
						return errors.New("204 response must not contain a body")
					}
					return nil
				},
			},
			ErrorStatuses: backend.ErrorStatuses(
				http.StatusBadRequest,
				http.StatusNotFound,
				http.StatusRequestEntityTooLarge,
				http.StatusUnsupportedMediaType,
				http.StatusInternalServerError,
				http.StatusServiceUnavailable,
			),
		},
	)
}

func (c *BackendClient) DeleteTrainingDataDescriptor(
	parent context.Context,
	descriptorID string,
) (*backend.StandardResponse, error) {
	return backend.ExecuteStandardRequest(
		parent,
		c.httpClient,
		c.timeout,
		http.MethodDelete,
		c.endpoint+"/internal/v1/anlf/training-data-descriptors/"+descriptorID,
		nil,
		"delete training-data descriptor",
		backend.StandardOperationContract{
			SuccessValidators: map[int]func([]byte) error{
				http.StatusNoContent: func(body []byte) error {
					if len(body) != 0 {
						return errors.New("204 response must not contain a body")
					}
					return nil
				},
			},
			ErrorStatuses: backend.ErrorStatuses(
				http.StatusBadRequest,
				http.StatusNotFound,
				http.StatusInternalServerError,
				http.StatusServiceUnavailable,
			),
		},
	)
}

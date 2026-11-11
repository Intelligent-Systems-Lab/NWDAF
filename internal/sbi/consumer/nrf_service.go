package consumer

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/net/http2"
	"golang.org/x/oauth2"

	compatnrf "github.com/free5gc/nwdaf/internal/compat/nrf"
	nwdaf_context "github.com/free5gc/nwdaf/internal/context"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
	"github.com/free5gc/openapi/nrf/AccessToken"
	"github.com/free5gc/openapi/nrf/NFManagement"
	sbi_metrics "github.com/free5gc/util/metrics/sbi"
)

const (
	initialNRFRegistrationRetry = 2 * time.Second
	maximumNRFRegistrationRetry = 30 * time.Second
	httpsScheme                 = "https"
)

var ErrUnsupportedNRFRedirect = errors.New("NRF redirect is unsupported")

type RegistrationResult struct {
	ResourceURI      string
	OAuth2Required   bool
	RemoteRegistered bool
	HeartBeatTimer   int32
}

type NFManagementService interface {
	RegisterNFInstance(ctx context.Context) (RegistrationResult, error)
	DeregisterNFInstance(ctx context.Context) error
}

type NrfService struct {
	mu                  sync.Mutex
	nfManagementClients map[string]*NFManagement.APIClient
	nfManagementHTTP    map[string]*http.Client
	accessTokenClients  map[string]*AccessToken.APIClient
	httpClientFactory   func(string) (*http.Client, error)
	initialRetryDelay   time.Duration
	maximumRetryDelay   time.Duration
}

func newNrfService() *NrfService {
	return &NrfService{
		nfManagementClients: make(map[string]*NFManagement.APIClient),
		nfManagementHTTP:    make(map[string]*http.Client),
		accessTokenClients:  make(map[string]*AccessToken.APIClient),
		httpClientFactory:   newNRFHTTPClient,
		initialRetryDelay:   initialNRFRegistrationRetry,
		maximumRetryDelay:   maximumNRFRegistrationRetry,
	}
}

func (s *NrfService) getNFManagementHTTPClient(nrfURI string) (*http.Client, error) {
	if nrfURI == "" {
		return nil, errors.New("NRF URI is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if client, ok := s.nfManagementHTTP[nrfURI]; ok {
		return client, nil
	}
	httpClientFactory := s.httpClientFactory
	if httpClientFactory == nil {
		httpClientFactory = newNRFHTTPClient
	}
	client, err := httpClientFactory(nrfURI)
	if err != nil {
		return nil, err
	}
	s.nfManagementHTTP[nrfURI] = client
	return client, nil
}

func (s *NrfService) getAccessTokenClient(nrfURI string) (*AccessToken.APIClient, error) {
	if nrfURI == "" {
		return nil, errors.New("NRF URI is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if client, ok := s.accessTokenClients[nrfURI]; ok {
		return client, nil
	}

	configuration := AccessToken.NewConfiguration()
	configuration.SetBasePath(nrfURI)
	configuration.SetMetrics(sbi_metrics.SbiMetricHook)
	httpClientFactory := s.httpClientFactory
	if httpClientFactory == nil {
		httpClientFactory = newNRFHTTPClient
	}
	httpClient, err := httpClientFactory(nrfURI)
	if err != nil {
		return nil, err
	}
	configuration.SetHTTPClient(httpClient)
	client := AccessToken.NewAPIClient(configuration)
	s.accessTokenClients[nrfURI] = client
	return client, nil
}

func (s *NrfService) getNFManagementClient(nrfURI string) (*NFManagement.APIClient, error) {
	if nrfURI == "" {
		return nil, errors.New("NRF URI is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if client, ok := s.nfManagementClients[nrfURI]; ok {
		return client, nil
	}

	configuration := NFManagement.NewConfiguration()
	configuration.SetBasePath(nrfURI)
	configuration.SetMetrics(sbi_metrics.SbiMetricHook)
	httpClientFactory := s.httpClientFactory
	if httpClientFactory == nil {
		httpClientFactory = newNRFHTTPClient
	}
	httpClient, err := httpClientFactory(nrfURI)
	if err != nil {
		return nil, err
	}
	configuration.SetHTTPClient(httpClient)
	client := NFManagement.NewAPIClient(configuration)
	s.nfManagementClients[nrfURI] = client
	return client, nil
}

func newNRFHTTPClient(nrfURI string) (*http.Client, error) {
	parsed, err := url.Parse(nrfURI)
	if err != nil {
		return nil, fmt.Errorf("parse NRF URI for HTTP client: %w", err)
	}

	transport := &http2.Transport{
		ReadIdleTimeout: openapi.ReadIdleTimeoutPeriod,
		PingTimeout:     openapi.PingTimeoutPeriod,
	}
	switch parsed.Scheme {
	case "http":
		transport.AllowHTTP = true
		transport.DialTLSContext = func(
			ctx context.Context,
			network string,
			addr string,
			_ *tls.Config,
		) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		}
	case httpsScheme:
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	default:
		return nil, fmt.Errorf("unsupported NRF URI scheme %q", parsed.Scheme)
	}

	return &http.Client{
		Transport: otelhttp.NewTransport(transport),
		Timeout:   openapi.TimeoutPeriod,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func (s *NrfService) RegisterNFInstance(
	ctx context.Context,
	nwdafCtx *nwdaf_context.NWDAFContext,
) (RegistrationResult, error) {
	if ctx == nil {
		return RegistrationResult{}, errors.New("register NF instance requires context")
	}
	if nwdafCtx == nil {
		return RegistrationResult{}, errors.New("register NF instance requires NWDAF context")
	}
	client, endpoint, body, instanceID, err := s.prepareRegistration(nwdafCtx)
	if err != nil {
		return RegistrationResult{}, err
	}

	startedAt := time.Now()
	for attempt := 1; ; attempt++ {
		result, registerErr := registerNFProfile(ctx, client, endpoint, body, instanceID)
		if registerErr == nil {
			if attempt > 1 {
				consumerLog.Infof(
					"NRF registration recovered after %d attempts in %s",
					attempt,
					time.Since(startedAt).Round(time.Millisecond),
				)
			}
			return result, nil
		}

		if ctx.Err() != nil {
			return RegistrationResult{}, fmt.Errorf("register NF instance canceled: %w", ctx.Err())
		}
		if !isRetryableRegistrationError(registerErr) {
			return result, classifyRegistrationError(registerErr)
		}

		delay := s.retryDelay(attempt)
		logRegistrationRetry(attempt, nwdafCtx.NrfUri(), registerErr, delay)
		if waitErr := waitForRegistrationRetry(ctx, delay); waitErr != nil {
			return RegistrationResult{}, waitErr
		}
	}
}

// prepareRegistration returns the NRF client, the registration URI, the
// encoded profile and the NF instance ID of an NF registration.
func (s *NrfService) prepareRegistration(
	nwdafCtx *nwdaf_context.NWDAFContext,
) (*http.Client, string, []byte, string, error) {
	profile, err := nwdafCtx.NFProfileSnapshot()
	if err != nil {
		return nil, "", nil, "", err
	}
	if profile.NfInstanceId == "" {
		return nil, "", nil, "", errors.New("register NF instance requires configured NF profile")
	}
	client, err := s.getNFManagementHTTPClient(nwdafCtx.NrfUri())
	if err != nil {
		return nil, "", nil, "", err
	}
	endpoint, err := url.JoinPath(
		nwdafCtx.NrfUri(),
		"nnrf-nfm",
		"v1",
		"nf-instances",
		profile.NfInstanceId,
	)
	if err != nil {
		return nil, "", nil, "", fmt.Errorf("build NRF registration URI: %w", err)
	}
	body, err := json.Marshal(profile)
	if err != nil {
		return nil, "", nil, "", fmt.Errorf("encode Release 18 NF profile: %w", err)
	}
	return client, endpoint, body, profile.NfInstanceId, nil
}

func logRegistrationRetry(attempt int, nrfURI string, cause error, delay time.Duration) {
	if attempt == 1 {
		consumerLog.Errorf(
			"NRF registration failed; retrying: nrfUri=%s cause=%v nextDelay=%s",
			nrfURI,
			cause,
			delay,
		)
	} else if shouldLogRegistrationRetry(attempt) {
		consumerLog.Warnf(
			"NRF registration still unavailable: attempt=%d nextDelay=%s cause=%v",
			attempt,
			delay,
			cause,
		)
	}
}

type registrationHTTPError struct {
	statusCode     int
	location       string
	problemDetails models.ProblemDetails
}

func (e *registrationHTTPError) Error() string {
	return fmt.Sprintf("NRF registration HTTP status=%d", e.statusCode)
}

func registerNFProfile(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	body []byte,
	expectedInstanceID string,
) (RegistrationResult, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(body))
	if err != nil {
		return RegistrationResult{}, fmt.Errorf("create NRF registration request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, application/problem+json")
	response, err := client.Do(request)
	if err != nil {
		return RegistrationResult{}, err
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			logger.ConsLog.Warnf("Close NRF registration response body: %v", closeErr)
		}
	}()
	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if readErr != nil {
		return RegistrationResult{}, fmt.Errorf("read NRF registration response: %w", readErr)
	}

	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
		return parseRegistrationSuccess(response, responseBody, expectedInstanceID)
	default:
		httpErr := &registrationHTTPError{
			statusCode: response.StatusCode,
			location:   response.Header.Get("Location"),
		}
		if len(bytes.TrimSpace(responseBody)) > 0 {
			if decodeErr := json.Unmarshal(responseBody, &httpErr.problemDetails); decodeErr != nil {
				httpErr.problemDetails.Detail = "NRF returned a malformed problem response"
			}
		}
		return RegistrationResult{}, httpErr
	}
}

// parseRegistrationSuccess reads the registered profile from a 200 or 201
// registration response.
func parseRegistrationSuccess(
	response *http.Response,
	responseBody []byte,
	expectedInstanceID string,
) (RegistrationResult, error) {
	result := RegistrationResult{
		RemoteRegistered: true,
		ResourceURI:      response.Header.Get("Location"),
	}
	if response.StatusCode == http.StatusCreated && result.ResourceURI == "" {
		return result, errors.New("malformed NRF registration success: Location is required for 201")
	}
	var profile compatnrf.NFProfile
	if len(bytes.TrimSpace(responseBody)) == 0 {
		return result, errors.New("malformed NRF registration success: response body is empty")
	}
	if err := json.Unmarshal(responseBody, &profile); err != nil {
		return result, fmt.Errorf("malformed NRF registration success: %w", err)
	}
	result.HeartBeatTimer = profile.HeartBeatTimer
	if value, ok := profile.CustomInfo["oauth2"]; ok {
		oauth2Required, valid := value.(bool)
		if !valid {
			return result, errors.New("malformed NRF registration success: customInfo.oauth2 is not boolean")
		}
		result.OAuth2Required = oauth2Required
	}
	if err := validateRegistrationProfile(&profile, expectedInstanceID, result.ResourceURI); err != nil {
		return result, err
	}
	return result, nil
}

func validateRegistrationProfile(
	profile *compatnrf.NFProfile,
	expectedInstanceID string,
	locationValue string,
) error {
	if profile == nil {
		return errors.New("malformed NRF registration success: profile is missing")
	}
	if profile.NfInstanceId == "" {
		return errors.New("malformed NRF registration success: nfInstanceId is missing")
	}
	if profile.NfInstanceId != expectedInstanceID {
		return fmt.Errorf(
			"malformed NRF registration success: nfInstanceId %q does not match %q",
			profile.NfInstanceId,
			expectedInstanceID,
		)
	}
	if profile.NfType != models.NrfNfManagementNfType_NWDAF {
		return fmt.Errorf("malformed NRF registration success: nfType is %q", profile.NfType)
	}
	if profile.NfStatus != models.NrfNfManagementNfStatus_REGISTERED {
		return fmt.Errorf("malformed NRF registration success: nfStatus is %q", profile.NfStatus)
	}
	if locationValue != "" {
		location, err := url.Parse(locationValue)
		if err != nil || path.Base(location.Path) != expectedInstanceID {
			return fmt.Errorf(
				"malformed NRF registration success: Location does not identify NF instance %q",
				expectedInstanceID,
			)
		}
	}
	return nil
}

func (s *NrfService) DeregisterNFInstance(
	ctx context.Context,
	nwdafCtx *nwdaf_context.NWDAFContext,
) error {
	if ctx == nil {
		return errors.New("deregister NF instance requires context")
	}
	if nwdafCtx == nil {
		return errors.New("deregister NF instance requires NWDAF context")
	}
	profile := nwdafCtx.NFProfile()
	if profile.NfInstanceId == "" {
		return errors.New("deregister NF instance requires configured NF profile")
	}
	client, err := s.getNFManagementClient(nwdafCtx.NrfUri())
	if err != nil {
		return err
	}
	requestCtx := ctx
	if nwdafCtx.RegistrationState().OAuth2Required {
		requestCtx, err = s.getTokenContext(
			ctx,
			nwdafCtx,
			models.ServiceName_NNRF_NFM,
			models.NrfNfManagementNfType_NRF,
		)
		if err != nil {
			return fmt.Errorf("authorize NRF deregistration: %w", err)
		}
	}

	request := &NFManagement.DeregisterNFInstanceRequest{NfInstanceID: &profile.NfInstanceId}
	response, deregisterErr := client.NFInstanceIDDocumentApi.DeregisterNFInstance(requestCtx, request)
	if deregisterErr == nil {
		if response == nil {
			return errors.New("malformed NRF deregistration success: response is nil")
		}
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("deregister NF instance canceled: %w", ctx.Err())
	}

	var apiErr openapi.GenericOpenAPIError
	if errors.As(deregisterErr, &apiErr) {
		switch apiErr.ErrorStatus {
		case http.StatusNotFound:
			return nil
		case http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			return fmt.Errorf("%w: status=%d", ErrUnsupportedNRFRedirect, apiErr.ErrorStatus)
		default:
			return fmt.Errorf("deregister NF instance failed: status=%d", apiErr.ErrorStatus)
		}
	}
	return fmt.Errorf("deregister NF instance failed: %w", deregisterErr)
}

func (s *NrfService) getTokenContext(
	ctx context.Context,
	nwdafCtx *nwdaf_context.NWDAFContext,
	serviceName models.ServiceName,
	targetNF models.NrfNfManagementNfType,
) (context.Context, error) {
	if ctx == nil {
		return nil, errors.New("access token request requires context")
	}
	if nwdafCtx == nil {
		return nil, errors.New("access token request requires NWDAF context")
	}
	client, err := s.getAccessTokenClient(nwdafCtx.NrfUri())
	if err != nil {
		return nil, err
	}

	request := &AccessToken.AccessTokenRequestRequest{}
	request.SetGrantType("client_credentials")
	request.SetNfInstanceId(nwdafCtx.NfId)
	request.SetNfType(models.NrfNfManagementNfType_NWDAF)
	request.SetTargetNfType(targetNF)
	request.SetScope(string(serviceName))

	response, requestErr := client.AccessTokenRequestApi.AccessTokenRequest(ctx, request)
	if requestErr != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("access token request canceled: %w", ctx.Err())
		}
		var apiErr openapi.GenericOpenAPIError
		if errors.As(requestErr, &apiErr) {
			switch apiErr.ErrorStatus {
			case http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
				return nil, fmt.Errorf("%w: status=%d", ErrUnsupportedNRFRedirect, apiErr.ErrorStatus)
			default:
				return nil, fmt.Errorf("access token request failed: status=%d", apiErr.ErrorStatus)
			}
		}
		return nil, fmt.Errorf("access token request failed: %w", requestErr)
	}
	if response == nil || response.NrfAccessTokenAccessTokenRsp.AccessToken == "" {
		return nil, errors.New("malformed access token response: access_token is empty")
	}

	token := &oauth2.Token{
		AccessToken: response.NrfAccessTokenAccessTokenRsp.AccessToken,
		TokenType:   response.NrfAccessTokenAccessTokenRsp.TokenType,
	}
	return context.WithValue(ctx, openapi.ContextOAuth2, oauth2.StaticTokenSource(token)), nil
}

func isRetryableRegistrationError(err error) bool {
	var httpErr *registrationHTTPError
	if errors.As(err, &httpErr) {
		return httpErr.statusCode >= http.StatusInternalServerError &&
			httpErr.statusCode <= http.StatusNetworkAuthenticationRequired
	}
	var apiErr openapi.GenericOpenAPIError
	if errors.As(err, &apiErr) {
		return apiErr.ErrorStatus >= http.StatusInternalServerError &&
			apiErr.ErrorStatus <= http.StatusNetworkAuthenticationRequired
	}

	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		return false
	}
	var hostnameError x509.HostnameError
	if errors.As(err, &hostnameError) {
		return false
	}
	var certificateError x509.CertificateInvalidError
	if errors.As(err, &certificateError) {
		return false
	}
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return true
	}
	var networkError net.Error
	return errors.As(err, &networkError)
}

func classifyRegistrationError(err error) error {
	var httpErr *registrationHTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.statusCode {
		case http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			return fmt.Errorf("%w: status=%d", ErrUnsupportedNRFRedirect, httpErr.statusCode)
		default:
			if httpErr.statusCode >= http.StatusOK && httpErr.statusCode < http.StatusMultipleChoices {
				return fmt.Errorf(
					"unexpected NRF registration success: status=%d; contract supports only 200 and 201",
					httpErr.statusCode,
				)
			}
			return fmt.Errorf("register NF instance rejected by NRF: status=%d", httpErr.statusCode)
		}
	}
	var apiErr openapi.GenericOpenAPIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorStatus {
		case http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			return fmt.Errorf("%w: status=%d", ErrUnsupportedNRFRedirect, apiErr.ErrorStatus)
		default:
			if apiErr.ErrorStatus >= http.StatusOK && apiErr.ErrorStatus < http.StatusMultipleChoices {
				return fmt.Errorf(
					"unexpected NRF registration success: status=%d; generated contract supports only 200 and 201",
					apiErr.ErrorStatus,
				)
			}
			return fmt.Errorf("register NF instance rejected by NRF: status=%d", apiErr.ErrorStatus)
		}
	}
	return fmt.Errorf("register NF instance failed: %w", err)
}

func (s *NrfService) retryDelay(attempt int) time.Duration {
	delay := s.initialRetryDelay
	if delay <= 0 {
		delay = initialNRFRegistrationRetry
	}
	maximum := s.maximumRetryDelay
	if maximum < delay {
		maximum = delay
	}
	for retry := 1; retry < attempt && delay < maximum; retry++ {
		if delay > maximum/2 {
			return maximum
		}
		delay *= 2
	}
	if delay > maximum {
		return maximum
	}
	return delay
}

func waitForRegistrationRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("register NF instance canceled: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func shouldLogRegistrationRetry(attempt int) bool {
	return attempt <= 3 || attempt&(attempt-1) == 0
}

package factory

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/free5gc/openapi/models"
)

var (
	supportedAnalyticsAllowlist = map[string]struct{}{
		NwdafSupportedEventUEComm: {},
	}
	hostnamePattern = regexp.MustCompile(
		`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$`,
	)
)

func (c *Config) Validate() (bool, error) {
	if c == nil {
		return false, errors.New("config is nil")
	}
	if c.Configuration == nil {
		return false, errors.New("configuration section is required")
	}
	if err := c.Configuration.validate(); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Configuration) validate() error {
	errs := []error{c.validateIdentity(), c.Sbi.validate()}
	if c.Backend == nil {
		errs = append(errs, errors.New("backend section is required"))
	} else {
		errs = append(errs, c.Backend.validate())
	}

	normalizedAnalytics, analyticsErr := normalizeSupportedAnalytics(c.SupportedAnalytics)
	if analyticsErr != nil {
		errs = append(errs, analyticsErr)
	} else {
		c.SupportedAnalytics = normalizedAnalytics
	}

	normalizedServices, serviceErr := normalizeServiceNameList(c.ServiceNameList)
	if serviceErr != nil {
		errs = append(errs, serviceErr)
	} else {
		c.ServiceNameList = normalizedServices
		if c.Backend != nil {
			errs = append(errs, c.validateServiceRoles())
		}
	}
	if c.NwdafInfo != nil {
		errs = append(errs, c.NwdafInfo.normalizeAndValidate())
	}
	errs = append(errs, c.validateProfileDependencies())
	return errors.Join(errs...)
}

func (c *Configuration) validateIdentity() error {
	var errs []error
	c.NfInstanceID = strings.TrimSpace(c.NfInstanceID)
	c.NrfCertPem = strings.TrimSpace(c.NrfCertPem)

	if c.NfInstanceID != "" {
		parsedID, parseErr := uuid.Parse(c.NfInstanceID)
		if parseErr != nil || parsedID.Version() != 4 {
			errs = append(errs, errors.New("nfInstanceId must be a UUIDv4 when configured"))
		} else {
			c.NfInstanceID = parsedID.String()
		}
	}

	registrationEnabled := c.NrfRegistrationEnabled == nil || *c.NrfRegistrationEnabled
	if strings.TrimSpace(c.NrfUri) != "" || registrationEnabled {
		normalizedNrfURI, nrfErr := normalizeNrfURI(c.NrfUri)
		if nrfErr != nil {
			errs = append(errs, nrfErr)
		} else {
			c.NrfUri = normalizedNrfURI
		}
	}
	return errors.Join(errs...)
}

// validateServiceRoles requires every advertised service to have at least one
// operation whose role is configured. An operation whose role is missing is
// answered with 501 at run time (D22-1, D24).
func (c *Configuration) validateServiceRoles() error {
	var errs []error
	for _, serviceName := range c.ServiceNameList {
		roles := serviceRoles[serviceName]
		if slices.ContainsFunc(roles, func(role Role) bool {
			return c.Backend.roleEndpoint(role) != nil
		}) {
			continue
		}
		names := make([]string, 0, len(roles))
		for _, role := range roles {
			names = append(names, "backend."+string(role))
		}
		errs = append(errs, fmt.Errorf(
			"serviceNameList %s requires %s",
			serviceName,
			strings.Join(names, " or "),
		))
	}
	return errors.Join(errs...)
}

// validateProfileDependencies keeps serviceNameList consistent with the
// nwdafInfo that is advertised with it.
func (c *Configuration) validateProfileDependencies() error {
	var errs []error
	advertisesEvents := slices.Contains(c.ServiceNameList, models.ServiceName_NNWDAF_EVENTSSUBSCRIPTION)
	hasEvents := c.NwdafInfo != nil && len(c.NwdafInfo.NwdafEvents) > 0
	hasMLAnalytics := c.NwdafInfo != nil && len(c.NwdafInfo.MLAnalyticsList) > 0

	if advertisesEvents && !hasEvents {
		errs = append(errs, errors.New(
			"serviceNameList nnwdaf-eventssubscription requires non-empty nwdafInfo.nwdafEvents",
		))
	}
	if hasEvents && !advertisesEvents {
		errs = append(errs, errors.New(
			"nwdafInfo.nwdafEvents requires nnwdaf-eventssubscription in serviceNameList",
		))
	}
	for _, serviceName := range []models.ServiceName{
		models.ServiceName_NNWDAF_MLMODELPROVISION,
		models.ServiceName(NwdafMLModelTrainingServiceName),
	} {
		if slices.Contains(c.ServiceNameList, serviceName) && !hasMLAnalytics {
			errs = append(errs, fmt.Errorf(
				"serviceNameList %s requires non-empty nwdafInfo.mlAnalyticsList",
				serviceName,
			))
		}
	}
	return errors.Join(errs...)
}

func (s *Sbi) validate() error {
	var errs []error

	s.Scheme = strings.ToLower(strings.TrimSpace(s.Scheme))
	s.BindingIPv4 = strings.TrimSpace(s.BindingIPv4)
	s.RegisterIPv4 = strings.TrimSpace(s.RegisterIPv4)

	if s.Scheme != NwdafSbiDefaultScheme && s.Scheme != NwdafSbiTLSScheme {
		errs = append(errs, fmt.Errorf("sbi.scheme must be %q or %q", NwdafSbiDefaultScheme, NwdafSbiTLSScheme))
	}
	if !isValidHostValue(s.BindingIPv4) {
		errs = append(errs, fmt.Errorf("sbi.bindingIPv4 must be a valid host or IP"))
	}
	if s.RegisterIPv4 != "" && !isAdvertisableIPv4(s.RegisterIPv4) {
		errs = append(errs, fmt.Errorf("sbi.registerIPv4 must be a valid non-wildcard IPv4 address"))
	}
	if s.RegisterIPv4 == "" && !isAdvertisableIPv4(s.BindingIPv4) {
		errs = append(errs, fmt.Errorf(
			"sbi.registerIPv4 is required when sbi.bindingIPv4 is not an advertisable IPv4 address",
		))
	}
	if !isValidPort(s.Port) {
		errs = append(errs, fmt.Errorf("sbi.port must be between 1 and 65535"))
	}
	if s.Scheme == NwdafSbiTLSScheme && s.Tls == nil {
		errs = append(errs, errors.New("sbi.tls is required when sbi.scheme is https"))
	}
	if s.Tls != nil {
		errs = append(errs, s.Tls.validate("sbi.tls"))
	}
	return errors.Join(errs...)
}

func (t *Tls) validate(fieldPrefix string) error {
	var errs []error

	t.Pem = strings.TrimSpace(t.Pem)
	t.Key = strings.TrimSpace(t.Key)

	if t.Pem == "" {
		errs = append(errs, fmt.Errorf("%s.pem is required", fieldPrefix))
	}
	if t.Key == "" {
		errs = append(errs, fmt.Errorf("%s.key is required", fieldPrefix))
	}
	return errors.Join(errs...)
}

func (b *Backend) validate() error {
	var errs []error
	if !isValidHostValue(b.BindingIPv4) {
		errs = append(errs, errors.New("backend.bindingIPv4 must be a valid host or IP"))
	}
	if !isValidPort(b.Port) {
		errs = append(errs, errors.New("backend.port must be between 1 and 65535"))
	}
	if b.RequestTimeout <= 0 {
		errs = append(errs, errors.New("backend.requestTimeout must be positive"))
	}
	if b.Anlf == nil && b.Mtlf == nil {
		errs = append(errs, errors.New("backend must configure at least one role: anlf or mtlf"))
	}
	for _, role := range []Role{RoleAnLF, RoleMTLF} {
		if endpoint := b.roleEndpoint(role); endpoint != nil {
			errs = append(errs, validateRoleEndpoint("backend."+string(role)+".endpoint", endpoint.Endpoint))
		}
	}
	return errors.Join(errs...)
}

// validateRoleEndpoint accepts an absolute http(s) URI without a query or a
// trailing slash; a path prefix is allowed.
func validateRoleEndpoint(field string, value string) error {
	parsed, err := url.ParseRequestURI(value)
	if err != nil {
		return fmt.Errorf("%s must be an absolute http(s) URI: %w", field, err)
	}
	if problem := absoluteURIProblem(parsed); problem != "" {
		return fmt.Errorf("%s %s", field, problem)
	}
	if strings.HasSuffix(value, "/") {
		return fmt.Errorf("%s must not end with /", field)
	}
	return nil
}

func normalizeNrfURI(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("nrfUri is required")
	}
	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return "", fmt.Errorf("nrfUri must be a valid URL: %w", err)
	}
	if problem := absoluteURIProblem(parsed); problem != "" {
		return "", errors.New("nrfUri " + problem)
	}
	if parsed.RawPath != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", errors.New("nrfUri must not include a path")
	}
	parsed.Path = ""
	return parsed.String(), nil
}

// absoluteURIProblem reports why a parsed URI cannot address an HTTP(S) peer,
// or "" when it can.
func absoluteURIProblem(parsed *url.URL) string {
	switch {
	case parsed.Scheme != NwdafSbiDefaultScheme && parsed.Scheme != NwdafSbiTLSScheme:
		return "must use http or https"
	case parsed.Hostname() == "":
		return "must include a host"
	case parsed.Port() != "" && !isValidPortString(parsed.Port()):
		return "port must be between 1 and 65535"
	case parsed.User != nil:
		return "must not include user information"
	case parsed.RawQuery != "" || parsed.ForceQuery:
		return "must not include a query"
	case parsed.Fragment != "":
		return "must not include a fragment"
	default:
		return ""
	}
}

func normalizeSupportedAnalytics(values []string) ([]string, error) {
	normalized := make([]string, 0, len(values))
	var errs []error
	for i, value := range values {
		normalizedValue := strings.ToUpper(strings.TrimSpace(value))
		if _, ok := supportedAnalyticsAllowlist[normalizedValue]; !ok {
			errs = append(errs, fmt.Errorf("supportedAnalytics[%d] %q is not supported by the current runtime", i, value))
			continue
		}
		if !slices.Contains(normalized, normalizedValue) {
			normalized = append(normalized, normalizedValue)
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return normalized, nil
}

func normalizeServiceNameList(values []models.ServiceName) ([]models.ServiceName, error) {
	if values == nil {
		return nil, nil
	}
	if len(values) == 0 {
		return nil, errors.New("serviceNameList must contain at least one entry when present")
	}

	normalized := make([]models.ServiceName, 0, len(values))
	var errs []error
	for index, value := range values {
		serviceName := models.ServiceName(strings.TrimSpace(string(value)))
		if _, supported := serviceRoles[serviceName]; !supported {
			errs = append(errs, fmt.Errorf(
				"serviceNameList[%d] %q is not implemented by the current runtime",
				index,
				value,
			))
			continue
		}
		if slices.Contains(normalized, serviceName) {
			errs = append(errs, fmt.Errorf("serviceNameList[%d] duplicates %q", index, serviceName))
			continue
		}
		normalized = append(normalized, serviceName)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	slices.Sort(normalized)
	return normalized, nil
}

func isValidHostValue(value string) bool {
	return net.ParseIP(value) != nil || hostnamePattern.MatchString(value)
}

func isAdvertisableIPv4(value string) bool {
	if strings.Contains(value, ":") {
		return false
	}
	ip := net.ParseIP(value)
	return ip != nil && ip.To4() != nil && !ip.IsUnspecified()
}

func isValidPort(port int) bool {
	return port >= 1 && port <= 65535
}

func isValidPortString(port string) bool {
	number, err := strconv.Atoi(port)
	return err == nil && isValidPort(number)
}

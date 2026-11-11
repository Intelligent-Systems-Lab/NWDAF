package factory

import (
	"net"
	"strconv"
	"time"

	"github.com/free5gc/openapi/models"
)

const (
	NwdafSbiDefaultScheme             = "http"
	NwdafSbiTLSScheme                 = "https"
	NwdafSbiDefaultIPv4               = "127.0.0.1"
	NwdafSbiDefaultPort               = 8080
	NwdafBackendDefaultRequestTimeout = 35
	NwdafDefaultNwdafName             = "NWDAF"
	NwdafEventsSubResUriPrefix        = "/nnwdaf-eventssubscription/v1"
	NwdafMLModelProvisionResURIPrefix = "/nnwdaf-mlmodelprovision/v1"
	NwdafMLModelMonitorResURIPrefix   = "/nnwdaf-mlmodelmonitor/v1"
	NwdafMLModelTrainingResURIPrefix  = "/nnwdaf-mlmodeltraining/v1"
	// NwdafCallbackResURIPrefix starts the callback URIs that Go writes for
	// backends (architecture section 9.4).
	NwdafCallbackResURIPrefix        = "/nnwdaf-callback/v1"
	NwdafSupportedEventUEComm        = "UE_COMMUNICATION"
	NwdafExperimentalEventImageClass = "X_IMAGE_CLASSIFICATION"
	NwdafMLModelMonitorServiceName   = "nnwdaf-mlmodelmonitor"
	NwdafMLModelTrainingServiceName  = "nnwdaf-mlmodeltraining"
)

// Role is an NWDAF logical function that a backend provides. Its value is the
// key used in the backend configuration, the local information API, and the
// callback URI.
type Role string

const (
	RoleAnLF Role = "anlf"
	RoleMTLF Role = "mtlf"
)

// serviceRoles lists, for each supported service, the roles that provide its
// operations (architecture section 3.1). The keys are the services this
// runtime implements.
var serviceRoles = map[models.ServiceName][]Role{
	models.ServiceName_NNWDAF_EVENTSSUBSCRIPTION:        {RoleAnLF},
	models.ServiceName_NNWDAF_MLMODELPROVISION:          {RoleMTLF},
	models.ServiceName(NwdafMLModelMonitorServiceName):  {RoleMTLF, RoleAnLF},
	models.ServiceName(NwdafMLModelTrainingServiceName): {RoleMTLF},
}

var NwdafConfig *Config

type Config struct {
	Info          *Info          `yaml:"info"`
	Configuration *Configuration `yaml:"configuration"`
	Logger        *Logger        `yaml:"logger,omitempty"`
}

type Info struct {
	Version     string `yaml:"version,omitempty"`
	Description string `yaml:"description,omitempty"`
}

type Configuration struct {
	NwdafName              string               `yaml:"nwdafName,omitempty"`
	NfInstanceID           string               `yaml:"nfInstanceId,omitempty"`
	Sbi                    *Sbi                 `yaml:"sbi,omitempty"`
	NrfRegistrationEnabled *bool                `yaml:"nrfRegistrationEnabled,omitempty"`
	NrfUri                 string               `yaml:"nrfUri,omitempty"`
	NrfCertPem             string               `yaml:"nrfCertPem,omitempty"`
	ServiceNameList        []models.ServiceName `yaml:"serviceNameList,omitempty"`
	NwdafInfo              *NwdafInfoConfig     `yaml:"nwdafInfo,omitempty"`
	SupportedAnalytics     []string             `yaml:"supportedAnalytics,omitempty"`
	Backend                *Backend             `yaml:"backend,omitempty"`
}

type Sbi struct {
	Scheme       string `yaml:"scheme"`
	RegisterIPv4 string `yaml:"registerIPv4,omitempty"`
	BindingIPv4  string `yaml:"bindingIPv4,omitempty"`
	Port         int    `yaml:"port,omitempty"`
	Tls          *Tls   `yaml:"tls,omitempty"`
}

type Tls struct {
	Pem string `yaml:"pem,omitempty"`
	Key string `yaml:"key,omitempty"`
}

// Backend configures the single backend-facing internal API and the endpoint
// of each configured role. A role without a key has no backend.
type Backend struct {
	BindingIPv4 string `yaml:"bindingIPv4"`
	Port        int    `yaml:"port"`
	// RequestTimeout, in seconds, bounds Go's HTTP requests to backends and
	// to other NFs; it must cover a busy backend.
	RequestTimeout int           `yaml:"requestTimeout,omitempty"`
	Anlf           *RoleEndpoint `yaml:"anlf,omitempty"`
	Mtlf           *RoleEndpoint `yaml:"mtlf,omitempty"`
}

type RoleEndpoint struct {
	Endpoint string `yaml:"endpoint"`
}

type Logger struct {
	Enable       bool   `yaml:"enable"`
	Level        string `yaml:"level"`
	ReportCaller bool   `yaml:"reportCaller"`
}

func (b *Backend) roleEndpoint(role Role) *RoleEndpoint {
	switch role {
	case RoleAnLF:
		return b.Anlf
	case RoleMTLF:
		return b.Mtlf
	default:
		return nil
	}
}

func (c *Config) GetSbiBindingAddr() string {
	return net.JoinHostPort(c.Configuration.Sbi.BindingIPv4, strconv.Itoa(c.Configuration.Sbi.Port))
}

func (c *Config) GetSbiRegisterIP() string {
	if c.Configuration.Sbi.RegisterIPv4 != "" {
		return c.Configuration.Sbi.RegisterIPv4
	}
	return c.Configuration.Sbi.BindingIPv4
}

func (c *Config) GetSbiUri() string {
	return c.Configuration.Sbi.Scheme + "://" +
		net.JoinHostPort(c.GetSbiRegisterIP(), strconv.Itoa(c.Configuration.Sbi.Port))
}

func (c *Config) GetSbiPort() int {
	return c.Configuration.Sbi.Port
}

func (c *Config) GetSbiScheme() string {
	return c.Configuration.Sbi.Scheme
}

func (c *Config) GetCertPemPath() string {
	if c.Configuration.Sbi.Tls == nil {
		return ""
	}
	return c.Configuration.Sbi.Tls.Pem
}

func (c *Config) GetCertKeyPath() string {
	if c.Configuration.Sbi.Tls == nil {
		return ""
	}
	return c.Configuration.Sbi.Tls.Key
}

// GetBackendBindingAddr is the listen address of the internal API.
func (c *Config) GetBackendBindingAddr() string {
	return net.JoinHostPort(c.Configuration.Backend.BindingIPv4, strconv.Itoa(c.Configuration.Backend.Port))
}

// GetBackendURI is the internal API root that backends reach.
func (c *Config) GetBackendURI() string {
	return NwdafSbiDefaultScheme + "://" + c.GetBackendBindingAddr()
}

// GetRequestTimeout bounds Go's HTTP requests to backends and other NFs.
func (c *Config) GetRequestTimeout() time.Duration {
	return time.Duration(c.Configuration.Backend.RequestTimeout) * time.Second
}

// RoleEndpoint returns the endpoint of a role and whether the role is
// configured.
func (c *Config) RoleEndpoint(role Role) (string, bool) {
	endpoint := c.Configuration.Backend.roleEndpoint(role)
	if endpoint == nil {
		return "", false
	}
	return endpoint.Endpoint, true
}

func (c *Config) GetNwdafName() string {
	return c.Configuration.NwdafName
}

func (c *Config) GetNFInstanceID() string {
	return c.Configuration.NfInstanceID
}

// GetServiceNameList returns the advertised services; the SBI routes follow
// the same list.
func (c *Config) GetServiceNameList() []models.ServiceName {
	return c.Configuration.ServiceNameList
}

func (c *Config) GetNrfUri() string {
	return c.Configuration.NrfUri
}

// NrfRegistrationEnabled treats an omitted nrfRegistrationEnabled as true.
func (c *Config) NrfRegistrationEnabled() bool {
	return c.Configuration.NrfRegistrationEnabled == nil || *c.Configuration.NrfRegistrationEnabled
}

func (c *Config) GetNrfCertPem() string {
	return c.Configuration.NrfCertPem
}

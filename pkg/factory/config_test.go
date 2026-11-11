package factory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/free5gc/nwdaf/pkg/factory"
)

// mtlfBackend is the backend section of a node that has only an MTLF, such as
// NWDAF C in experiment B.
const mtlfBackend = `
  backend:
    bindingIPv4: 127.0.0.1
    port: 8290
    mtlf:
      endpoint: http://127.0.0.1:9292
`

type readConfigCase struct {
	name        string
	yaml        string
	wantErr     string
	checkConfig func(t *testing.T, cfg *factory.Config)
}

var readConfigCases = []readConfigCase{
	{
		name: "valid minimal configuration defaults",
		yaml: `
configuration:
  nrfUri: http://127.0.0.10:8000/
  nrfCertPem: "  cert/nrf.pem  "
` + mtlfBackend,
		checkConfig: func(t *testing.T, cfg *factory.Config) {
			t.Helper()
			assertEqual(t, "GetSbiBindingAddr()", cfg.GetSbiBindingAddr(), "127.0.0.1:8080")
			assertEqual(t, "GetBackendBindingAddr()", cfg.GetBackendBindingAddr(), "127.0.0.1:8290")
			assertEqual(t, "GetRequestTimeout()", cfg.GetRequestTimeout(), 35*time.Second)
			assertEqual(t, "GetNrfUri()", cfg.GetNrfUri(), "http://127.0.0.10:8000")
			assertEqual(t, "GetNrfCertPem()", cfg.GetNrfCertPem(), "cert/nrf.pem")
			endpoint, configured := cfg.RoleEndpoint(factory.RoleMTLF)
			assertEqual(t, "MTLF endpoint", endpoint, "http://127.0.0.1:9292")
			assertEqual(t, "MTLF configured", configured, true)
			_, configured = cfg.RoleEndpoint(factory.RoleAnLF)
			assertEqual(t, "AnLF configured", configured, false)
		},
	},
	{
		name: "disabled registration permits no nrf uri",
		yaml: `
configuration:
  nrfRegistrationEnabled: false
` + mtlfBackend,
		checkConfig: func(t *testing.T, cfg *factory.Config) {
			t.Helper()
			assertEqual(t, "NrfRegistrationEnabled()", cfg.NrfRegistrationEnabled(), false)
			assertEqual(t, "GetNrfUri()", cfg.GetNrfUri(), "")
		},
	},
	{
		name:    "nrf uri rejects service path",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:8000/nnrf-nfm/v1\n" + mtlfBackend,
		wantErr: "nrfUri must not include a path",
	},
	{
		name:    "nrf uri rejects query",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:8000?target=nrf\n" + mtlfBackend,
		wantErr: "nrfUri must not include a query",
	},
	{
		name:    "nrf uri rejects unsupported scheme",
		yaml:    "configuration:\n  nrfUri: ftp://127.0.0.10:8000\n" + mtlfBackend,
		wantErr: "nrfUri must use http or https",
	},
	{
		name:    "nrf uri rejects zero port",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:0\n" + mtlfBackend,
		wantErr: "nrfUri port must be between 1 and 65535",
	},
	{
		name:    "nrf uri rejects nonnumeric port",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:nrf\n" + mtlfBackend,
		wantErr: "nrfUri must be a valid URL",
	},
	{
		name:    "missing configuration section",
		yaml:    "info:\n  version: 1.0.0\n",
		wantErr: "configuration section is required",
	},
	{
		name: "unsupported analytics value",
		yaml: "configuration:\n  nrfUri: http://127.0.0.10:8000\n" +
			"  supportedAnalytics: [ABNORMAL_BEHAVIOUR]\n" + mtlfBackend,
		wantErr: `supportedAnalytics[0]`,
	},
	{
		name:    "https sbi requires tls paths",
		yaml:    "configuration:\n  nrfUri: https://127.0.0.10:8000\n  sbi:\n    scheme: https\n" + mtlfBackend,
		wantErr: "sbi.tls",
	},
	{
		name:    "unsupported sbi scheme",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:8000\n  sbi:\n    scheme: ftp\n" + mtlfBackend,
		wantErr: "sbi.scheme",
	},
	{
		name:    "invalid sbi port",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:8000\n  sbi:\n    port: -1\n" + mtlfBackend,
		wantErr: "sbi.port",
	},
	{
		name:    "sbi wildcard binding requires register ip",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:8000\n  sbi:\n    bindingIPv4: 0.0.0.0\n" + mtlfBackend,
		wantErr: "sbi.registerIPv4",
	},
	{
		name: "sbi register ip rejects hostname",
		yaml: "configuration:\n  nrfUri: http://127.0.0.10:8000\n  sbi:\n    bindingIPv4: 0.0.0.0\n" +
			"    registerIPv4: nwdaf.example.com\n" + mtlfBackend,
		wantErr: "valid non-wildcard IPv4 address",
	},
	{
		name: "experimental image training analytics profile",
		yaml: `
configuration:
  nrfUri: http://127.0.0.10:8000
  nwdafInfo:
    mlAnalyticsList:
      - mlAnalyticsIds: [X_IMAGE_CLASSIFICATION]
        mlModelInterInfo:
          vendorList: ["001122"]
` + mtlfBackend,
		checkConfig: func(t *testing.T, cfg *factory.Config) {
			t.Helper()
			entries := cfg.Configuration.NwdafInfo.MLAnalyticsList
			if len(entries) != 1 || len(entries[0].MLAnalyticsIDs) != 1 ||
				string(entries[0].MLAnalyticsIDs[0]) != factory.NwdafExperimentalEventImageClass {
				t.Fatalf("ML analytics entries = %#v", entries)
			}
		},
	},
}

func TestReadConfigValidationMatrix(t *testing.T) {
	t.Parallel()
	runReadConfigCases(t, readConfigCases)
}

// backendCases cover the backend section of architecture section 9.6. Each
// invalid case fails startup.
var backendCases = []readConfigCase{
	{
		name:    "backend section is required",
		yaml:    "configuration:\n  nrfUri: http://127.0.0.10:8000\n",
		wantErr: "backend section is required",
	},
	{
		name:    "at least one role is required",
		yaml:    backendYAML("127.0.0.1", "8290", ""),
		wantErr: "backend must configure at least one role",
	},
	{
		name:    "port is required",
		yaml:    backendYAML("127.0.0.1", "0", "mtlf:\n      endpoint: http://127.0.0.1:9292"),
		wantErr: "backend.port must be between 1 and 65535",
	},
	{
		name:    "binding address is required",
		yaml:    backendYAML("", "8290", "mtlf:\n      endpoint: http://127.0.0.1:9292"),
		wantErr: "backend.bindingIPv4 must be a valid host or IP",
	},
	{
		name: "request timeout must be positive",
		yaml: backendYAML("127.0.0.1", "8290",
			"requestTimeout: -1\n    mtlf:\n      endpoint: http://127.0.0.1:9292"),
		wantErr: "backend.requestTimeout must be positive",
	},
	{
		name:    "endpoint must not end with slash",
		yaml:    backendYAML("127.0.0.1", "8290", "anlf:\n      endpoint: http://127.0.0.1:9093/"),
		wantErr: "backend.anlf.endpoint must not end with /",
	},
	{
		name:    "endpoint must not carry a query",
		yaml:    backendYAML("127.0.0.1", "8290", "mtlf:\n      endpoint: http://127.0.0.1:9292?a=b"),
		wantErr: "backend.mtlf.endpoint must not include a query",
	},
	{
		name:    "endpoint must be http or https",
		yaml:    backendYAML("127.0.0.1", "8290", "mtlf:\n      endpoint: ftp://127.0.0.1:9292"),
		wantErr: "backend.mtlf.endpoint must use http or https",
	},
	{
		name:    "endpoint must be absolute",
		yaml:    backendYAML("127.0.0.1", "8290", "mtlf:\n      endpoint: 127.0.0.1:9292"),
		wantErr: "backend.mtlf.endpoint must be an absolute http(s) URI",
	},
	{
		name: "endpoint may carry a path prefix and both roles may share it",
		yaml: backendYAML("127.0.0.1", "8290", "requestTimeout: 5\n    anlf:\n      endpoint: http://127.0.0.1:9000/nwdaf"+
			"\n    mtlf:\n      endpoint: http://127.0.0.1:9000/nwdaf"),
		checkConfig: func(t *testing.T, cfg *factory.Config) {
			t.Helper()
			anlf, _ := cfg.RoleEndpoint(factory.RoleAnLF)
			mtlf, _ := cfg.RoleEndpoint(factory.RoleMTLF)
			assertEqual(t, "AnLF endpoint", anlf, "http://127.0.0.1:9000/nwdaf")
			assertEqual(t, "MTLF endpoint", mtlf, "http://127.0.0.1:9000/nwdaf")
			assertEqual(t, "GetRequestTimeout()", cfg.GetRequestTimeout(), 5*time.Second)
		},
	},
}

func TestBackendConfigValidation(t *testing.T) {
	t.Parallel()
	runReadConfigCases(t, backendCases)
}

// serviceRoleCases check that every advertised service has at least one
// operation whose role is configured (D24). A listed service whose other
// operations lack a role still loads; those operations answer 501 (D22-1).
var serviceRoleCases = []readConfigCase{
	{
		name: "monitor with only MTLF loads; monitor subscribe answers 501",
		yaml: serviceYAML("nnwdaf-mlmodelmonitor", "mtlf"),
	},
	{
		name: "monitor with only AnLF loads; monitor register answers 501",
		yaml: serviceYAML("nnwdaf-mlmodelmonitor", "anlf"),
	},
	{
		name:    "events subscription requires AnLF",
		yaml:    serviceYAML("nnwdaf-eventssubscription", "mtlf"),
		wantErr: "serviceNameList nnwdaf-eventssubscription requires backend.anlf",
	},
	{
		name: "events subscription with AnLF loads",
		yaml: serviceYAML("nnwdaf-eventssubscription", "anlf"),
	},
	{
		name:    "provision requires MTLF",
		yaml:    serviceYAML("nnwdaf-mlmodelprovision", "anlf"),
		wantErr: "serviceNameList nnwdaf-mlmodelprovision requires backend.mtlf",
	},
	{
		name:    "training requires MTLF",
		yaml:    serviceYAML("nnwdaf-mlmodeltraining", "anlf"),
		wantErr: "serviceNameList nnwdaf-mlmodeltraining requires backend.mtlf",
	},
	{
		name: "advertisement follows serviceNameList, not the configured roles",
		yaml: serviceYAML("nnwdaf-mlmodelprovision", "mtlf"),
		checkConfig: func(t *testing.T, cfg *factory.Config) {
			t.Helper()
			services := cfg.GetServiceNameList()
			if len(services) != 1 || services[0] != "nnwdaf-mlmodelprovision" {
				t.Fatalf("GetServiceNameList() = %v", services)
			}
		},
	},
}

func TestServiceNameListRequiresAConfiguredRole(t *testing.T) {
	t.Parallel()
	runReadConfigCases(t, serviceRoleCases)
}

func TestConfigSbiGetters(t *testing.T) {
	t.Parallel()

	cfg := &factory.Config{Configuration: &factory.Configuration{Sbi: &factory.Sbi{
		Scheme:       "http",
		BindingIPv4:  "0.0.0.0",
		RegisterIPv4: "192.168.1.10",
		Port:         8080,
		Tls:          &factory.Tls{Pem: "cert/nwdaf.pem", Key: "cert/nwdaf.key"},
	}}}

	assertEqual(t, "GetSbiBindingAddr()", cfg.GetSbiBindingAddr(), "0.0.0.0:8080")
	assertEqual(t, "GetSbiUri()", cfg.GetSbiUri(), "http://192.168.1.10:8080")
	assertEqual(t, "GetCertPemPath()", cfg.GetCertPemPath(), "cert/nwdaf.pem")
	assertEqual(t, "GetCertKeyPath()", cfg.GetCertKeyPath(), "cert/nwdaf.key")
}

func TestConfigSbiGettersFallbackRegisterIP(t *testing.T) {
	t.Parallel()

	cfg := &factory.Config{Configuration: &factory.Configuration{Sbi: &factory.Sbi{
		Scheme:      "http",
		BindingIPv4: "127.0.0.9",
		Port:        9090,
	}}}

	assertEqual(t, "GetSbiRegisterIP()", cfg.GetSbiRegisterIP(), "127.0.0.9")
	assertEqual(t, "GetSbiUri()", cfg.GetSbiUri(), "http://127.0.0.9:9090")
}

func runReadConfigCases(t *testing.T, cases []readConfigCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := factory.ReadConfig(writeTempConfig(t, tt.yaml))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ReadConfig() error = %v, want substring %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ReadConfig() unexpected error: %v", err)
			}
			if tt.checkConfig != nil {
				tt.checkConfig(t, cfg)
			}
		})
	}
}

func backendYAML(bindingIPv4, port, rest string) string {
	return "configuration:\n  nrfUri: http://127.0.0.10:8000\n  backend:\n" +
		"    bindingIPv4: \"" + bindingIPv4 + "\"\n    port: " + port + "\n    " + rest + "\n"
}

// serviceYAML advertises one service, with the nwdafInfo it needs, on a node
// whose only role is role.
func serviceYAML(service, role string) string {
	events := ""
	if service == "nnwdaf-eventssubscription" {
		events = "\n    nwdafEvents: [UE_COMMUNICATION]"
	}
	return `
configuration:
  nrfUri: http://127.0.0.10:8000
  serviceNameList: [` + service + `]
  nwdafInfo:` + events + `
    mlAnalyticsList:
      - mlAnalyticsIds: [UE_COMMUNICATION]
        flCapabilityType: FL_CLIENT
  backend:
    bindingIPv4: 127.0.0.1
    port: 8290
    ` + role + `:
      endpoint: http://127.0.0.1:9292
`
}

func assertEqual[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "nwdafcfg.yaml")
	if err := os.WriteFile(path, []byte(strings.TrimSpace(content)), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

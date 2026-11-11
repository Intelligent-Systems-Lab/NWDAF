package factory

import (
	"errors"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/free5gc/nwdaf/internal/logger"
)

// ReadConfig loads a configuration file, applies its defaults once, and
// validates it. An invalid configuration fails startup.
func ReadConfig(cfgPath string) (*Config, error) {
	if strings.TrimSpace(cfgPath) == "" {
		return nil, errors.New("config file path is required")
	}

	cfg := &Config{}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		logger.CfgLog.Errorf("Failed to read config file: %v", err)
		return nil, err
	}
	if err = yaml.Unmarshal(data, cfg); err != nil {
		logger.CfgLog.Errorf("Failed to parse config file: %v", err)
		return nil, err
	}
	if cfg.Configuration == nil {
		err = errors.New("configuration section is required")
		logger.CfgLog.Errorf("Config validate error: %v", err)
		return nil, err
	}

	cfg.applyDefaults()
	if _, err = cfg.Validate(); err != nil {
		logger.CfgLog.Errorf("Config validate error: %v", err)
		return nil, err
	}

	logger.CfgLog.Infof("Config loaded: %s", cfgPath)
	return cfg, nil
}

func (c *Config) applyDefaults() {
	configuration := c.Configuration
	if configuration.NwdafName == "" {
		configuration.NwdafName = NwdafDefaultNwdafName
	}
	if configuration.Sbi == nil {
		configuration.Sbi = &Sbi{}
	}
	if configuration.Sbi.Scheme == "" {
		configuration.Sbi.Scheme = NwdafSbiDefaultScheme
	}
	if configuration.Sbi.BindingIPv4 == "" {
		configuration.Sbi.BindingIPv4 = NwdafSbiDefaultIPv4
	}
	if configuration.Sbi.Port == 0 {
		configuration.Sbi.Port = NwdafSbiDefaultPort
	}
	if configuration.Backend != nil && configuration.Backend.RequestTimeout == 0 {
		configuration.Backend.RequestTimeout = NwdafBackendDefaultRequestTimeout
	}
	if len(configuration.SupportedAnalytics) == 0 {
		configuration.SupportedAnalytics = []string{NwdafSupportedEventUEComm}
	}
}

package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAppName         = "OpsQuest"
	defaultAppVersion      = "1.0.0"
	defaultHTTPAddr        = ":8080"
	defaultShutdownTimeout = 10 * time.Second
	defaultLogLevel        = "info"
)

// Config holds the application configuration loaded from environment variables.
type Config struct {
	AppName         string
	AppVersion      string
	HTTPAddr        string
	ShutdownTimeout time.Duration
	LogLevel        string
}

// Load reads configuration from environment variables, applies defaults for
// unset variables, and validates the resulting configuration.
func Load() (Config, error) {
	cfg := Config{
		AppName:         defaultAppName,
		AppVersion:      defaultAppVersion,
		HTTPAddr:        defaultHTTPAddr,
		ShutdownTimeout: defaultShutdownTimeout,
		LogLevel:        defaultLogLevel,
	}

	if v, ok := os.LookupEnv("APP_NAME"); ok {
		cfg.AppName = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("APP_VERSION"); ok {
		cfg.AppVersion = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("HTTP_ADDR"); ok {
		cfg.HTTPAddr = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("LOG_LEVEL"); ok {
		cfg.LogLevel = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := os.LookupEnv("SHUTDOWN_TIMEOUT"); ok {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT must not be empty")
		}
		d, err := time.ParseDuration(trimmed)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SHUTDOWN_TIMEOUT %q: %w", v, err)
		}
		cfg.ShutdownTimeout = d
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) validate() error {
	if c.AppName == "" {
		return fmt.Errorf("APP_NAME must not be empty")
	}
	if c.AppVersion == "" {
		return fmt.Errorf("APP_VERSION must not be empty")
	}
	if err := validateHTTPAddr(c.HTTPAddr); err != nil {
		return err
	}
	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("SHUTDOWN_TIMEOUT must be greater than 0, got %s", c.ShutdownTimeout)
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid LOG_LEVEL %q: must be one of debug, info, warn, error", c.LogLevel)
	}
	return nil
}

// validateHTTPAddr ensures HTTP_ADDR has a valid host:port shape and a numeric
// TCP port between 1 and 65535. Port 0 is intentionally rejected so the server
// cannot silently bind an ephemeral port.
func validateHTTPAddr(addr string) error {
	if addr == "" {
		return fmt.Errorf("HTTP_ADDR must not be empty")
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid HTTP_ADDR %q: %w", addr, err)
	}
	if portStr == "" {
		return fmt.Errorf("invalid HTTP_ADDR %q: port must not be empty", addr)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid HTTP_ADDR %q: port must be between 1 and 65535", addr)
	}
	return nil
}

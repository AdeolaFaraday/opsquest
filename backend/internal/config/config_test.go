package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func unsetEnvForTest(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		// t.Setenv registers a cleanup to restore the original value.
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("failed to unset %s: %v", k, err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	unsetEnvForTest(t, "APP_NAME", "APP_VERSION", "HTTP_ADDR", "SHUTDOWN_TIMEOUT", "LOG_LEVEL")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.AppName != "OpsQuest" {
		t.Errorf("AppName = %q, want %q", cfg.AppName, "OpsQuest")
	}
	if cfg.AppVersion != "1.0.0" {
		t.Errorf("AppVersion = %q, want %q", cfg.AppVersion, "1.0.0")
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, 10*time.Second)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "info")
	}
}

func TestLoadCustomValues(t *testing.T) {
	t.Setenv("APP_NAME", "OpsQuest-API")
	t.Setenv("APP_VERSION", "2.1.0")
	t.Setenv("HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("SHUTDOWN_TIMEOUT", "25s")
	t.Setenv("LOG_LEVEL", "DEBUG")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.AppName != "OpsQuest-API" {
		t.Errorf("AppName = %q, want %q", cfg.AppName, "OpsQuest-API")
	}
	if cfg.AppVersion != "2.1.0" {
		t.Errorf("AppVersion = %q, want %q", cfg.AppVersion, "2.1.0")
	}
	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:9090")
	}
	if cfg.ShutdownTimeout != 25*time.Second {
		t.Errorf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, 25*time.Second)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
}

func TestLoadValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "empty APP_NAME",
			env:     map[string]string{"APP_NAME": "   "},
			wantErr: "APP_NAME",
		},
		{
			name:    "empty APP_VERSION",
			env:     map[string]string{"APP_VERSION": ""},
			wantErr: "APP_VERSION",
		},
		{
			name:    "empty HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": ""},
			wantErr: "HTTP_ADDR",
		},
		{
			name:    "missing colon in HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": "8080"},
			wantErr: "invalid HTTP_ADDR",
		},
		{
			name:    "empty port in HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": "localhost:"},
			wantErr: "port must not be empty",
		},
		{
			name:    "non-numeric port in HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": ":http"},
			wantErr: "port must be between 1 and 65535",
		},
		{
			name:    "port 0 rejected in HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": ":0"},
			wantErr: "port must be between 1 and 65535",
		},
		{
			name:    "negative port in HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": ":-1"},
			wantErr: "port must be between 1 and 65535",
		},
		{
			name:    "port above 65535 in HTTP_ADDR",
			env:     map[string]string{"HTTP_ADDR": ":65536"},
			wantErr: "port must be between 1 and 65535",
		},
		{
			name:    "invalid SHUTDOWN_TIMEOUT",
			env:     map[string]string{"SHUTDOWN_TIMEOUT": "not-a-duration"},
			wantErr: "invalid SHUTDOWN_TIMEOUT",
		},
		{
			name:    "non-positive SHUTDOWN_TIMEOUT",
			env:     map[string]string{"SHUTDOWN_TIMEOUT": "0s"},
			wantErr: "SHUTDOWN_TIMEOUT must be greater than 0",
		},
		{
			name:    "negative SHUTDOWN_TIMEOUT",
			env:     map[string]string{"SHUTDOWN_TIMEOUT": "-5s"},
			wantErr: "SHUTDOWN_TIMEOUT must be greater than 0",
		},
		{
			name:    "invalid LOG_LEVEL",
			env:     map[string]string{"LOG_LEVEL": "verbose"},
			wantErr: "invalid LOG_LEVEL",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unsetEnvForTest(t, "APP_NAME", "APP_VERSION", "HTTP_ADDR", "SHUTDOWN_TIMEOUT", "LOG_LEVEL")

			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			_, err := Load()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

package config

import (
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestRateLimits_KeepsDefaultsWhenYAMLSetsOnlySome(t *testing.T) {
	cfg := Config{RateLimits: defaultRateLimits()}
	if err := yaml.Unmarshal([]byte("rate_limits:\n  login: 100/1m\n"), &cfg); err != nil {
		t.Fatalf("failed to unmarshal yaml: %v", err)
	}

	expected := defaultRateLimits()
	expected.Login = RateLimit{Requests: 100, Window: time.Minute}
	if cfg.RateLimits != expected {
		t.Errorf("expected %+v, got %+v", expected, cfg.RateLimits)
	}
}

func TestRateLimits_UsesEnvironmentVariableWhenSet(t *testing.T) {
	t.Setenv("RATE_LIMIT_FORGOT_PASSWORD_EMAIL", "7/2h")
	limits := defaultRateLimits()
	applyRateLimitEnvOverrides(&limits)

	if expected := (RateLimit{Requests: 7, Window: 2 * time.Hour}); limits.ForgotPasswordEmail != expected {
		t.Errorf("expected %+v, got %+v", expected, limits.ForgotPasswordEmail)
	}
}

func TestRateLimits_KeepsDefaultWhenEnvironmentVariableIsInvalid(t *testing.T) {
	for _, value := range []string{"10", "0/1m", "-1/1m", "x/1m", "10/0s", "10/soon"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("RATE_LIMIT_LOGIN", value)
			limits := defaultRateLimits()
			applyRateLimitEnvOverrides(&limits)

			if limits != defaultRateLimits() {
				t.Errorf("expected defaults, got %+v", limits)
			}
		})
	}
}

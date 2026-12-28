package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// RateLimit is written as "<requests>/<window>", e.g. "10/15m".
type RateLimit struct {
	Requests int
	Window   time.Duration
}

type RateLimits struct {
	Login               RateLimit `yaml:"login"`
	Register            RateLimit `yaml:"register"`
	ForgotPassword      RateLimit `yaml:"forgot_password"`
	ForgotPasswordEmail RateLimit `yaml:"forgot_password_email"`
	ResetPassword       RateLimit `yaml:"reset_password"`
}

func defaultRateLimits() RateLimits {
	return RateLimits{
		Login:               RateLimit{Requests: 10, Window: 15 * time.Minute},
		Register:            RateLimit{Requests: 10, Window: time.Hour},
		ForgotPassword:      RateLimit{Requests: 5, Window: time.Hour},
		ForgotPasswordEmail: RateLimit{Requests: 3, Window: time.Hour},
		ResetPassword:       RateLimit{Requests: 10, Window: time.Hour},
	}
}

func (l *RateLimit) UnmarshalText(text []byte) error {
	requestsText, windowText, found := strings.Cut(string(text), "/")
	if !found {
		return fmt.Errorf("rate limit %q must have the form <requests>/<window>", text)
	}
	requests, err := strconv.Atoi(strings.TrimSpace(requestsText))
	if err != nil || requests < 1 {
		return fmt.Errorf("rate limit %q must allow at least one request", text)
	}
	window, err := time.ParseDuration(strings.TrimSpace(windowText))
	if err != nil || window <= 0 {
		return fmt.Errorf("rate limit %q must have a positive window such as 15m", text)
	}
	*l = RateLimit{Requests: requests, Window: window}
	return nil
}

func applyRateLimitEnvOverrides(limits *RateLimits) {
	for name, limit := range map[string]*RateLimit{
		"RATE_LIMIT_LOGIN":                 &limits.Login,
		"RATE_LIMIT_REGISTER":              &limits.Register,
		"RATE_LIMIT_FORGOT_PASSWORD":       &limits.ForgotPassword,
		"RATE_LIMIT_FORGOT_PASSWORD_EMAIL": &limits.ForgotPasswordEmail,
		"RATE_LIMIT_RESET_PASSWORD":        &limits.ResetPassword,
	} {
		v := os.Getenv(name)
		if v == "" {
			continue
		}
		if err := limit.UnmarshalText([]byte(v)); err != nil {
			slog.Warn("Ignoring invalid rate limit", "variable", name, "error", err)
		}
	}
}

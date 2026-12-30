package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/utils"
	"gopkg.in/yaml.v3"
)

type Config struct {
	DatabaseURL string
	DB          struct {
		Host     string `yaml:"host"`
		Port     string `yaml:"port"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
		Name     string `yaml:"name"`
		SSLMode  string `yaml:"sslmode"`
		Admin    struct {
			Username string `yaml:"username"`
			Email    string `yaml:"email"`
			Password string `yaml:"password"`
		} `yaml:"admin"`
	} `yaml:"db"`
	Server struct {
		Port int `yaml:"port"`
	} `yaml:"server"`
	Environment struct {
		Mode        string `yaml:"mode"`
		RailwayName string `yaml:"-"`
	} `yaml:"environment"`
	Api struct {
		Keys          []string `yaml:"keys"`
		EncryptionKey string   `yaml:"encryption_key"`
	} `yaml:"api"`
	Mail struct {
		Domain string `yaml:"domain"`
		ApiKey string `yaml:"api_key"`
	} `yaml:"mail"`
	Imprint struct {
		Name    string `yaml:"name"`
		Address string `yaml:"address"`
		Email   string `yaml:"email"`
		Phone   string `yaml:"phone"`
	} `yaml:"imprint"`
	Extraction struct {
		OpenRouterAPIKey string `yaml:"openrouter_api_key"`
		YouTubeAPIKey    string `yaml:"youtube_api_key"`
	} `yaml:"extraction"`
	Tester struct {
		Password string `yaml:"-"`
		APIKey   string `yaml:"-"`
	} `yaml:"-"`
	RateLimits RateLimits `yaml:"rate_limits"`
}

// SendsRealEmails requires the Railway environment to be the production one, because
// pull request environments may have copies of production's variables and users.
func (c Config) SendsRealEmails() bool {
	return c.Environment.RailwayName == "production" && c.Environment.Mode != "development"
}

var testEnvironment = regexp.MustCompile(`^(staging|.+-pr-[0-9]+)$`)

// AllowsTester lists the environments for testing instead of excluding production, so that
// renaming production can't allow the tester there.
func (c Config) AllowsTester() bool {
	return testEnvironment.MatchString(c.Environment.RailwayName)
}

var (
	config Config
)

func GetConfig() Config {
	var err error

	if !reflect.DeepEqual(config, Config{}) {
		return config
	}

	cfg := Config{RateLimits: defaultRateLimits()}

	configPath := filepath.Join(utils.GetBasePath(), "config.yaml")
	file, err := os.Open(configPath)
	if err != nil {
		slog.Warn("Could not open config file, using environment variables only", "path", configPath, "error", err)
	} else {
		decoder := yaml.NewDecoder(file)
		err = decoder.Decode(&cfg)
		if err != nil {
			slog.Warn("Failed to decode config file, using environment variables only", "error", err)
		}
		file.Close()
	}

	applyEnvOverrides(&cfg)

	config = cfg
	return config
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		cfg.DatabaseURL = v
	}
	if v := os.Getenv("DB_HOST"); v != "" {
		cfg.DB.Host = v
	}
	if v := os.Getenv("DB_PORT"); v != "" {
		cfg.DB.Port = v
	}
	if v := os.Getenv("DB_USER"); v != "" {
		cfg.DB.User = v
	}
	if v := os.Getenv("DB_PASSWORD"); v != "" {
		cfg.DB.Password = v
	}
	if v := os.Getenv("DB_NAME"); v != "" {
		cfg.DB.Name = v
	}
	if v := os.Getenv("DB_SSLMODE"); v != "" {
		cfg.DB.SSLMode = v
	}
	if v := os.Getenv("DB_ADMIN_USERNAME"); v != "" {
		cfg.DB.Admin.Username = v
	}
	if v := os.Getenv("DB_ADMIN_EMAIL"); v != "" {
		cfg.DB.Admin.Email = v
	}
	if v := os.Getenv("DB_ADMIN_PASSWORD"); v != "" {
		cfg.DB.Admin.Password = v
	}
	if v := os.Getenv("ENVIRONMENT_MODE"); v != "" {
		cfg.Environment.Mode = v
	}
	if v := os.Getenv("RAILWAY_ENVIRONMENT_NAME"); v != "" {
		cfg.Environment.RailwayName = v
	}
	if v := os.Getenv("API_KEYS"); v != "" {
		cfg.Api.Keys = strings.Split(v, ",")
	}
	if v := os.Getenv("API_ENCRYPTION_KEY"); v != "" {
		cfg.Api.EncryptionKey = v
	}
	if v := os.Getenv("MAIL_DOMAIN"); v != "" {
		cfg.Mail.Domain = v
	}
	if v := os.Getenv("MAIL_API_KEY"); v != "" {
		cfg.Mail.ApiKey = v
	}
	if v := os.Getenv("IMPRINT_NAME"); v != "" {
		cfg.Imprint.Name = v
	}
	if v := os.Getenv("IMPRINT_ADDRESS"); v != "" {
		cfg.Imprint.Address = v
	}
	if v := os.Getenv("IMPRINT_EMAIL"); v != "" {
		cfg.Imprint.Email = v
	}
	if v := os.Getenv("IMPRINT_PHONE"); v != "" {
		cfg.Imprint.Phone = v
	}
	if v := os.Getenv("OPENROUTER_API_KEY"); v != "" {
		cfg.Extraction.OpenRouterAPIKey = v
	}
	if v := os.Getenv("YOUTUBE_API_KEY"); v != "" {
		cfg.Extraction.YouTubeAPIKey = v
	}
	if v := os.Getenv("TESTER_PASSWORD"); v != "" {
		cfg.Tester.Password = v
	}
	if v := os.Getenv("TESTER_API_KEY"); v != "" {
		cfg.Tester.APIKey = v
	}
	applyRateLimitEnvOverrides(&cfg.RateLimits)
}

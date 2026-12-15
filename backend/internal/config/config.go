package config

import (
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv             string
	AppName            string
	AppPort            string
	AppBaseURL         string
	BootstrapToken     string
	DBDriver           string
	SQLitePath         string
	MySQLHost          string
	MySQLPort          string
	MySQLUser          string
	MySQLPassword      string
	MySQLDatabase      string
	MySQLParams        string
	SessionTTLHours    int
	CookieSecure       bool
	CookieSameSite     string
	DockerSocketPath   string
	MicroAppStorageDir string
	IconStorageDir     string
	TrustedProxies     []string
	AdminUsername      string
	AdminPassword      string
}

func Load() (Config, error) {
	cfg := Config{
		AppEnv:             env("APP_ENV", "development"),
		AppName:            env("APP_NAME", "Sun-Panel Next"),
		AppPort:            env("APP_PORT", "3002"),
		AppBaseURL:         env("APP_BASE_URL", "http://localhost:3002"),
		BootstrapToken:     strings.TrimSpace(os.Getenv("BOOTSTRAP_TOKEN")),
		DBDriver:           strings.ToLower(env("DB_DRIVER", "sqlite")),
		SQLitePath:         env("DB_SQLITE_PATH", "./data/sun-panel-next.db"),
		MySQLHost:          env("DB_MYSQL_HOST", "127.0.0.1"),
		MySQLPort:          env("DB_MYSQL_PORT", "3306"),
		MySQLUser:          env("DB_MYSQL_USER", "sunpanel"),
		MySQLPassword:      os.Getenv("DB_MYSQL_PASSWORD"),
		MySQLDatabase:      env("DB_MYSQL_DATABASE", "sun_panel_next"),
		MySQLParams:        env("DB_MYSQL_PARAMS", "charset=utf8mb4&parseTime=True&loc=Local"),
		CookieSecure:       env("COOKIE_SECURE", "false") == "true",
		CookieSameSite:     strings.ToLower(env("COOKIE_SAME_SITE", "strict")),
		DockerSocketPath:   env("DOCKER_SOCKET_PATH", "/var/run/docker.sock"),
		MicroAppStorageDir: env("MICRO_APP_STORAGE_DIR", "./data/micro-apps"),
		IconStorageDir:     env("ICON_STORAGE_DIR", ""),
		TrustedProxies:     []string{},
		AdminUsername:      strings.TrimSpace(os.Getenv("SUN_PANEL_ADMIN_USERNAME")),
		AdminPassword:      os.Getenv("SUN_PANEL_ADMIN_PASSWORD"),
	}
	port, portErr := strconv.Atoi(cfg.AppPort)
	if portErr != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("APP_PORT must be between 1 and 65535")
	}
	secure, secureErr := strconv.ParseBool(env("COOKIE_SECURE", "false"))
	if secureErr != nil {
		return Config{}, fmt.Errorf("COOKIE_SECURE must be true or false")
	}
	cfg.CookieSecure = secure
	ttl, err := strconv.Atoi(env("SESSION_TTL_HOURS", "168"))
	if err != nil || ttl < 1 || ttl > 8760 {
		return Config{}, fmt.Errorf("SESSION_TTL_HOURS must be between 1 and 8760")
	}
	cfg.SessionTTLHours = ttl
	if cfg.DBDriver != "sqlite" && cfg.DBDriver != "mysql" {
		return Config{}, fmt.Errorf("unsupported DB_DRIVER %q: use sqlite or mysql", cfg.DBDriver)
	}
	// Icons are content addressed files beside the database by default, so a
	// self-hosted install keeps its data in one directory to back up.
	if cfg.IconStorageDir == "" {
		if cfg.DBDriver == "sqlite" {
			cfg.IconStorageDir = filepath.Join(filepath.Dir(cfg.SQLitePath), "icons")
		} else {
			cfg.IconStorageDir = filepath.Join(".", "data", "icons")
		}
	}
	if cfg.AppEnv != "test" {
		if cfg.BootstrapToken == "" {
			return Config{}, fmt.Errorf("BOOTSTRAP_TOKEN is required")
		}
		if len([]byte(cfg.BootstrapToken)) < 32 {
			return Config{}, fmt.Errorf("BOOTSTRAP_TOKEN must contain at least 32 bytes; generate it with openssl rand -hex 32")
		}
	}
	if cfg.AdminUsername != "" || strings.TrimSpace(cfg.AdminPassword) != "" {
		if cfg.AdminUsername == "" || strings.TrimSpace(cfg.AdminPassword) == "" {
			return Config{}, fmt.Errorf("SUN_PANEL_ADMIN_USERNAME and SUN_PANEL_ADMIN_PASSWORD must be set together")
		}
		if !validAdminEmail(cfg.AdminUsername) {
			return Config{}, fmt.Errorf("SUN_PANEL_ADMIN_USERNAME must be a valid email address")
		}
		if length := len([]rune(cfg.AdminPassword)); length < 12 || length > 128 {
			return Config{}, fmt.Errorf("SUN_PANEL_ADMIN_PASSWORD must contain between 12 and 128 characters")
		}
	}
	proxyValues := strings.Split(env("TRUSTED_PROXIES", ""), ",")
	for _, raw := range proxyValues {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(value); err == nil {
			cfg.TrustedProxies = append(cfg.TrustedProxies, value)
			continue
		}
		if ip := net.ParseIP(value); ip != nil {
			if ip.To4() != nil {
				cfg.TrustedProxies = append(cfg.TrustedProxies, ip.String()+"/32")
			} else {
				cfg.TrustedProxies = append(cfg.TrustedProxies, ip.String()+"/128")
			}
			continue
		}
		return Config{}, fmt.Errorf("TRUSTED_PROXIES must contain IP addresses or CIDRs")
	}
	baseURL, baseErr := url.Parse(cfg.AppBaseURL)
	if baseErr != nil || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" || baseURL.User != nil || (baseURL.Path != "" && baseURL.Path != "/") || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return Config{}, fmt.Errorf("APP_BASE_URL must be an absolute http(s) origin without credentials, query, or fragment")
	}
	switch cfg.CookieSameSite {
	case "strict", "lax":
	case "none":
		if !cfg.CookieSecure {
			return Config{}, fmt.Errorf("COOKIE_SECURE must be true when COOKIE_SAME_SITE=none")
		}
	default:
		return Config{}, fmt.Errorf("COOKIE_SAME_SITE must be strict, lax, or none")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func validAdminEmail(raw string) bool {
	address, err := mail.ParseAddress(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(address.Address, raw)
}

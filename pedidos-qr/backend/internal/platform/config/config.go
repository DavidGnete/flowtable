// Package config lee la configuración de la API desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config es la configuración de la API. DatabaseURL contiene una contraseña:
// nunca se escribe en los logs (ver LogValue).
type Config struct {
	Env         string // development | production
	HTTPAddr    string
	DatabaseURL string
	DBMaxConns  int32
	LogLevel    slog.Level

	// PanelDevMode abre el panel sin login, eligiendo el local con el
	// encabezado X-Store-Slug. Solo se permite con Env = development.
	PanelDevMode bool
	// MediaDir es la carpeta donde se guardan las fotos que sube el dueño.
	MediaDir string
	// PublicBaseURL es la URL del frontend que va dentro de los QR.
	PublicBaseURL string
	// TrustedProxies son las redes de nuestros proxies (Next, balanceador).
	// Solo desde ellas se cree X-Forwarded-For (httpx.RealIP).
	TrustedProxies []netip.Prefix
	// LoadTest deja que la prueba de carga (cmd/load) diga la IP de cada
	// usuario virtual con el encabezado X-Load-Test-IP, para que los límites
	// por IP traten a cada uno como una persona distinta. Solo en desarrollo
	// y con PUBLIC_BASE_URL local: en producción cualquiera falsearía su IP.
	LoadTest bool
}

// Load lee y valida las variables de entorno. Devuelve todos los errores juntos.
func Load() (Config, error) {
	var errs []error

	cfg := Config{
		Env:           os.Getenv("APP_ENV"), // obligatoria: cerrado por defecto
		HTTPAddr:      getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		MediaDir:      getenv("MEDIA_DIR", "media"),
		PublicBaseURL: strings.TrimRight(getenv("PUBLIC_BASE_URL", "http://localhost:3000"), "/"),
	}

	switch cfg.Env {
	case "development", "production":
	case "":
		errs = append(errs, errors.New("falta APP_ENV (development o production)"))
	default:
		errs = append(errs, fmt.Errorf("APP_ENV debe ser development o production, no %q", cfg.Env))
	}
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("falta DATABASE_URL"))
	}

	maxConns, err := strconv.ParseInt(getenv("DB_MAX_CONNS", "10"), 10, 32)
	if err != nil || maxConns < 1 {
		errs = append(errs, errors.New("DB_MAX_CONNS debe ser un entero mayor que 0"))
	}
	cfg.DBMaxConns = int32(maxConns)

	if err := cfg.LogLevel.UnmarshalText([]byte(getenv("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL inválido: %w", err))
	}

	devMode, err := strconv.ParseBool(getenv("PANEL_DEV_MODE", "false"))
	if err != nil {
		errs = append(errs, errors.New("PANEL_DEV_MODE debe ser true o false"))
	}
	cfg.PanelDevMode = devMode
	// El panel sin login nunca puede quedar abierto en producción.
	if cfg.PanelDevMode && cfg.Env != "development" {
		errs = append(errs, errors.New("PANEL_DEV_MODE=true solo se permite con APP_ENV=development"))
	}

	loadTest, err := strconv.ParseBool(getenv("LOAD_TEST", "false"))
	if err != nil {
		errs = append(errs, errors.New("LOAD_TEST debe ser true o false"))
	}
	cfg.LoadTest = loadTest
	if cfg.LoadTest && cfg.Env != "development" {
		errs = append(errs, errors.New("LOAD_TEST=true solo se permite con APP_ENV=development"))
	}

	if u, err := url.Parse(cfg.PublicBaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("PUBLIC_BASE_URL debe ser una URL http(s) completa, no %q", cfg.PublicBaseURL))
	} else {
		// Producción: los QR y la cookie de sesión exigen https.
		if cfg.Env == "production" && u.Scheme != "https" {
			errs = append(errs, errors.New("PUBLIC_BASE_URL debe usar https en producción"))
		}
		// Segunda barrera del panel sin login: solo en este equipo o la red local.
		if cfg.PanelDevMode && !isLocalHost(u.Hostname()) {
			errs = append(errs, fmt.Errorf("PANEL_DEV_MODE solo se permite con PUBLIC_BASE_URL local (localhost o IP privada), no %q", u.Hostname()))
		}
		if cfg.LoadTest && !isLocalHost(u.Hostname()) {
			errs = append(errs, fmt.Errorf("LOAD_TEST solo se permite con PUBLIC_BASE_URL local (localhost o IP privada), no %q", u.Hostname()))
		}
	}

	for _, s := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q no es una red (p. ej. 172.16.0.0/12)", s))
			continue
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, p.Masked())
	}

	return cfg, errors.Join(errs...)
}

// LogValue deja fuera los valores secretos.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("env", c.Env),
		slog.String("http_addr", c.HTTPAddr),
		slog.Int("db_max_conns", int(c.DBMaxConns)),
		slog.String("log_level", c.LogLevel.String()),
		slog.Bool("panel_dev_mode", c.PanelDevMode),
		slog.String("media_dir", c.MediaDir),
		slog.String("public_base_url", c.PublicBaseURL),
		slog.Int("trusted_proxies", len(c.TrustedProxies)),
		slog.Bool("load_test", c.LoadTest),
	)
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// isLocalHost dice si un host es este equipo o una IP de red privada.
func isLocalHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}

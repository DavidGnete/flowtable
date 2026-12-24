// Package config lee la configuración de la API desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"log/slog"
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
}

// Load lee y valida las variables de entorno. Devuelve todos los errores juntos.
func Load() (Config, error) {
	var errs []error

	cfg := Config{
		Env:         getenv("APP_ENV", "development"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}

	if cfg.Env != "development" && cfg.Env != "production" {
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

	return cfg, errors.Join(errs...)
}

// LogValue deja fuera los valores secretos.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("env", c.Env),
		slog.String("http_addr", c.HTTPAddr),
		slog.Int("db_max_conns", int(c.DBMaxConns)),
		slog.String("log_level", c.LogLevel.String()),
	)
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("APP_ENV", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("DB_MAX_CONNS", "")
	t.Setenv("LOG_LEVEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Env != "development" || cfg.HTTPAddr != ":8080" || cfg.DBMaxConns != 10 || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("valores por defecto inesperados: %+v", cfg)
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("APP_ENV", "staging")
	t.Setenv("DB_MAX_CONNS", "0")
	t.Setenv("LOG_LEVEL", "ruidoso")

	_, err := Load()
	if err == nil {
		t.Fatal("se esperaba error")
	}
	for _, want := range []string{"DATABASE_URL", "APP_ENV", "DB_MAX_CONNS", "LOG_LEVEL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("el error no menciona %s: %v", want, err)
		}
	}
}

func TestLogValueHidesDatabaseURL(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://app_api:secreto-ficticio@localhost/pedidos"}
	if strings.Contains(cfg.LogValue().String(), "secreto-ficticio") {
		t.Fatal("LogValue expone la URL de la base")
	}
}

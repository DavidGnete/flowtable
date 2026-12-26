package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("APP_ENV", "development")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("PANEL_DEV_MODE", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("TRUSTED_PROXIES", "")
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

func TestPanelDevModeOnlyInDevelopment(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("PANEL_DEV_MODE", "true")

	t.Setenv("APP_ENV", "development")
	cfg, err := Load()
	if err != nil || !cfg.PanelDevMode {
		t.Fatalf("en desarrollo debe activarse: %+v, %v", cfg, err)
	}

	t.Setenv("APP_ENV", "production")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PANEL_DEV_MODE") {
		t.Fatalf("en producción debe negarse a arrancar, error = %v", err)
	}
}

func TestLoadTestOnlyInDevelopment(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("PANEL_DEV_MODE", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("LOAD_TEST", "")

	t.Setenv("APP_ENV", "development")
	cfg, err := Load()
	if err != nil || cfg.LoadTest {
		t.Fatalf("debe venir apagado por defecto: %+v, %v", cfg, err)
	}

	t.Setenv("LOAD_TEST", "true")
	cfg, err = Load()
	if err != nil || !cfg.LoadTest {
		t.Fatalf("en desarrollo debe activarse: %+v, %v", cfg, err)
	}

	t.Setenv("PUBLIC_BASE_URL", "https://pedidos.example.com")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LOAD_TEST") {
		t.Fatalf("con una URL pública debe negarse a arrancar, error = %v", err)
	}

	t.Setenv("APP_ENV", "production")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LOAD_TEST=true solo se permite") {
		t.Fatalf("en producción debe negarse a arrancar, error = %v", err)
	}

	t.Setenv("APP_ENV", "development")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("LOAD_TEST", "quizás")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LOAD_TEST debe ser") {
		t.Fatalf("valor inválido debe fallar, error = %v", err)
	}
}

func TestPublicBaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("APP_ENV", "development")
	t.Setenv("PANEL_DEV_MODE", "")

	t.Setenv("PUBLIC_BASE_URL", "http://192.168.1.20:3000/")
	cfg, err := Load()
	if err != nil || cfg.PublicBaseURL != "http://192.168.1.20:3000" {
		t.Fatalf("PublicBaseURL = %q, %v", cfg.PublicBaseURL, err)
	}

	t.Setenv("PUBLIC_BASE_URL", "localhost:3000")
	if _, err := Load(); err == nil {
		t.Fatal("una URL sin esquema debe dar error")
	}
}

func TestTrustedProxies(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("APP_ENV", "development")
	t.Setenv("PUBLIC_BASE_URL", "")

	t.Setenv("TRUSTED_PROXIES", "172.16.0.0/12, 10.0.0.1/32")
	cfg, err := Load()
	if err != nil || len(cfg.TrustedProxies) != 2 {
		t.Fatalf("TrustedProxies = %v, %v", cfg.TrustedProxies, err)
	}

	t.Setenv("TRUSTED_PROXIES", "cualquiera")
	if _, err := Load(); err == nil {
		t.Fatal("una red inválida debe dar error")
	}
}

// A2: cerrado por defecto. Sin APP_ENV la API no arranca, y el panel sin
// login nunca acepta una URL pública.
func TestClosedByDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_api:secreto-ficticio@localhost/pedidos")
	t.Setenv("TRUSTED_PROXIES", "")

	t.Setenv("APP_ENV", "")
	t.Setenv("PANEL_DEV_MODE", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "APP_ENV") {
		t.Fatalf("sin APP_ENV debe negarse a arrancar, error = %v", err)
	}

	t.Setenv("APP_ENV", "development")
	t.Setenv("PANEL_DEV_MODE", "true")
	for _, base := range []string{"https://pedidos.example.com", "http://203.0.113.5:3000"} {
		t.Setenv("PUBLIC_BASE_URL", base)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PANEL_DEV_MODE") {
			t.Fatalf("modo sin login con %s debe negarse, error = %v", base, err)
		}
	}
	t.Setenv("PUBLIC_BASE_URL", "http://192.168.1.20:3000")
	if _, err := Load(); err != nil {
		t.Fatalf("modo sin login en la red local debe arrancar: %v", err)
	}

	// B4: producción exige https.
	t.Setenv("APP_ENV", "production")
	t.Setenv("PANEL_DEV_MODE", "")
	t.Setenv("PUBLIC_BASE_URL", "http://pedidos.example.com")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("producción con http debe negarse, error = %v", err)
	}
	t.Setenv("PUBLIC_BASE_URL", "https://pedidos.example.com")
	if _, err := Load(); err != nil {
		t.Fatalf("producción con https debe arrancar: %v", err)
	}
}

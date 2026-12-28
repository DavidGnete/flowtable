package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// La llave de una imagen de ejemplo (contracts.md N1.6 y internal/media).
var seedImageKey = regexp.MustCompile(`^demo/pl-[a-z0-9][a-z0-9_-]*\.svg$`)

var seedSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Rutas que la base rechaza para un lugar o evento (is_reserved_city_subpath).
var reservedPageSlugs = map[string]bool{
	"eventos": true, "mapa": true, "buscar": true, "lugares": true,
	"restaurantes": true, "hoteles": true, "sitios-turisticos": true,
}

var pageColors = map[string]bool{"green": true, "wine": true, "blue": true, "yellow": true, "sky": true}

const demoImagesDir = "../../../frontend/public/images"

func TestSeedPlatformRefusesOutsideDevelopment(t *testing.T) {
	for _, env := range []string{"", "production", "staging"} {
		t.Setenv("APP_ENV", env)
		if _, err := seedPlatform(context.Background()); !errors.Is(err, errPlatformEnv) {
			t.Errorf("APP_ENV=%q: got %v, want errPlatformEnv", env, err)
		}
	}
}

func TestSeedRegions(t *testing.T) {
	published, unpublished := 0, 0
	for _, c := range seedCities {
		if c.Published {
			published++
		} else {
			unpublished++
		}
		if !seedSlug.MatchString(c.Slug) || len(c.DaneCode) != 5 || !strings.HasPrefix(c.DaneCode, c.Department) {
			t.Errorf("ciudad %s: slug o código DANE inválido", c.Slug)
		}
		if len(c.Summary) > 600 {
			t.Errorf("ciudad %s: resumen de más de 600 caracteres", c.Slug)
		}
		if c.CoverKey != "" {
			checkImage(t, c.CoverKey, false)
		}
	}
	if published == 0 || unpublished == 0 {
		t.Errorf("se necesita al menos una ciudad publicada y una sin publicar; hay %d y %d", published, unpublished)
	}
	found := false
	for _, c := range seedCities {
		if c.DaneCode == seedCityDane && c.Published {
			found = true
		}
	}
	if !found {
		t.Errorf("la ciudad %s de los lugares debe existir y estar publicada", seedCityDane)
	}
}

func TestSeedPlaces(t *testing.T) {
	byType := map[string]int{}
	threePhotos := map[string]bool{}
	slugs := map[string]bool{}
	for _, p := range seedPlaces {
		byType[p.Type]++
		if slugs[p.Slug] {
			t.Errorf("lugar %s repetido", p.Slug)
		}
		slugs[p.Slug] = true
		checkPage(t, p.Slug, p.Color, p.Lat, p.Lng)
		if n := len(p.Photos); n < 1 || n > 3 {
			t.Errorf("lugar %s: %d fotos, deben ser de 1 a 3", p.Slug, n)
		}
		if len(p.Photos) == 3 {
			threePhotos[p.Type] = true
		}
		for _, ph := range p.Photos {
			checkImage(t, ph.Key, true)
			checkAlt(t, p.Slug, ph.Alt)
		}
		if len(p.Description) > 1000 || len(p.Address) > 200 || p.Address == "" {
			t.Errorf("lugar %s: descripción o dirección inválida", p.Slug)
		}
		if len(p.Hours) == 0 {
			t.Errorf("lugar %s: sin horario", p.Slug)
		}
		for _, h := range p.Hours {
			checkRange(t, p.Slug, h.Opens, h.Closes)
			for _, wd := range h.Weekdays {
				if wd < 1 || wd > 7 {
					t.Errorf("lugar %s: día %d fuera de 1..7", p.Slug, wd)
				}
			}
		}
		for _, sd := range p.SpecialDays {
			if !sd.Closed {
				checkRange(t, p.Slug, sd.Opens, sd.Closes)
			}
		}
	}
	want := map[string]int{"restaurant": 4, "hotel": 3, "tourist-site": 3}
	for typ, n := range want {
		if byType[typ] != n {
			t.Errorf("tipo %s: %d lugares, want %d", typ, byType[typ], n)
		}
		if !threePhotos[typ] {
			t.Errorf("tipo %s: ningún lugar tiene 3 fotos", typ)
		}
	}
	if len(byType) != len(want) {
		t.Errorf("tipos de lugar inesperados: %v", byType)
	}
}

func TestSeedEvents(t *testing.T) {
	upcoming, ended := 0, 0
	places := map[string]bool{}
	for _, p := range seedPlaces {
		places[p.Slug] = true
	}
	for _, e := range seedEvents {
		if places[e.Slug] {
			t.Errorf("evento %s usa la ruta de un lugar", e.Slug)
		}
		if e.Place != "" && !places[e.Place] {
			t.Errorf("evento %s: el lugar %s no está en los datos", e.Slug, e.Place)
		}
		checkPage(t, e.Slug, e.Color, e.Lat, e.Lng)
		if _, err := time.Parse("15:04", e.StartTime); err != nil || e.Minutes <= 0 {
			t.Errorf("evento %s: hora o duración inválida", e.Slug)
		}
		if n := len(e.Photos); n < 1 || n > 3 {
			t.Errorf("evento %s: %d fotos, deben ser de 1 a 3", e.Slug, n)
		}
		for _, ph := range e.Photos {
			checkImage(t, ph.Key, true)
			checkAlt(t, e.Slug, ph.Alt)
		}
		// Un evento termina a más tardar un día después de empezar.
		if e.InDays > 0 {
			upcoming++
		}
		if e.InDays < -1 {
			ended++
		}
	}
	if upcoming != 3 || ended != 1 {
		t.Errorf("eventos: %d próximos y %d terminados, want 3 y 1", upcoming, ended)
	}
}

func checkPage(t *testing.T, slug, color string, lat, lng float64) {
	t.Helper()
	if !seedSlug.MatchString(slug) || reservedPageSlugs[slug] {
		t.Errorf("%s: ruta inválida o reservada", slug)
	}
	if !pageColors[color] {
		t.Errorf("%s: color %q fuera de la lista", slug, color)
	}
	// Caja aproximada del valle urbano de Medellín.
	if lat < 6.17 || lat > 6.32 || lng < -75.64 || lng > -75.53 {
		t.Errorf("%s: coordenadas (%f, %f) fuera de Medellín", slug, lat, lng)
	}
}

func checkImage(t *testing.T, key string, square bool) {
	t.Helper()
	if !seedImageKey.MatchString(key) {
		t.Errorf("llave de imagen inválida: %s", key)
		return
	}
	data, err := os.ReadFile(filepath.Join(demoImagesDir, filepath.FromSlash(key)))
	if err != nil {
		t.Errorf("falta la ilustración %s: %v", key, err)
		return
	}
	svg := string(data)
	if !strings.HasPrefix(svg, "<svg ") || strings.Contains(svg, "<image") || strings.Contains(svg, "href=") || strings.Contains(svg, "<script") {
		t.Errorf("%s: debe ser un SVG plano, sin imágenes, enlaces ni scripts", key)
	}
	if len(data) > 12*1024 {
		t.Errorf("%s: pesa %d bytes, máximo 12 KB", key, len(data))
	}
	// Las fotos de lugares y eventos son cuadradas; las portadas de ciudad no.
	if square && !strings.Contains(svg, `viewBox="0 0 400 400"`) {
		t.Errorf("%s: la foto debe tener viewBox cuadrado 0 0 400 400", key)
	}
}

func checkAlt(t *testing.T, slug, alt string) {
	t.Helper()
	if alt == "" || len([]rune(alt)) > 140 {
		t.Errorf("%s: texto alternativo vacío o de más de 140 caracteres", slug)
	}
}

func checkRange(t *testing.T, slug, opens, closes string) {
	t.Helper()
	o, err1 := time.Parse("15:04", opens)
	c, err2 := time.Parse("15:04", closes)
	if err1 != nil || err2 != nil || o.Equal(c) {
		t.Errorf("%s: franja %s-%s inválida", slug, opens, closes)
	}
}

func TestSeedPersons(t *testing.T) {
	want := map[string]bool{"Laura (prueba)": false, "Andrés (prueba)": false, "Sofía (prueba)": false, "Admin (prueba)": true}
	emails := map[string]bool{}
	owner := false
	for _, p := range seedPersons {
		isAdmin, ok := want[p.Name]
		if !ok || isAdmin != p.Admin {
			t.Errorf("persona inesperada: %+v", p)
		}
		delete(want, p.Name)
		if !strings.HasSuffix(p.Email, "@example.invalid") || emails[p.Email] {
			t.Errorf("%s: el correo debe ser único y @example.invalid", p.Name)
		}
		emails[p.Email] = true
		if p.Email == seedOwnerEmail {
			owner = true
			if p.Admin || p.Name != "Laura (prueba)" {
				t.Errorf("la dueña de los ejemplos es Laura, sin permisos de admin")
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("faltan personas: %v", want)
	}
	if !owner {
		t.Error("la dueña de los ejemplos no está entre las personas")
	}
	// No es un hash argon2id: nadie puede iniciar sesión con estas personas.
	if strings.HasPrefix(devPasswordHash, "$argon2") {
		t.Error("las personas de prueba no deben tener una contraseña válida")
	}
}

package event

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"pedidos-qr/backend/internal/event/eventdb"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/platform/text"
)

// Validaciones y rutas (slugs) de los eventos de la persona (contracts.md N2.4).

// Los textos que escribe la persona pasan por internal/platform/text: sin
// caracteres de control ni de formato bidi (contracts.md N2.8).

func cleanTitle(s string) (string, *apiError) {
	t, ok := text.Line(s, minTitleLen, maxTitleLen)
	if !ok {
		return "", fieldErr("title", "El nombre del evento debe tener entre 2 y 120 caracteres, sin caracteres especiales.")
	}
	return t, nil
}

// cleanAlt valida el texto alternativo de una foto.
func cleanAlt(s string) (string, bool) { return text.Line(s, 0, media.MaxAltRunes) }

func errBadAlt() *apiError {
	return fieldErr("alt", "El texto de la foto puede tener hasta 140 caracteres, sin caracteres especiales.")
}

// rfc3339Strict: time.Parse acepta horas de un dígito y desfases de 24 h o
// más, que luego no se pueden volver a escribir en JSON.
var rfc3339Strict = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`)

// maxUTCOffset: los desfases reales van de -12:00 a +14:00.
const maxUTCOffset = 14 * 60 * 60

// parseTime lee una fecha RFC 3339 estricta (con zona). Acota el año, en UTC,
// para no aceptar fechas absurdas.
func parseTime(field, s string) (time.Time, *apiError) {
	s = strings.TrimSpace(s)
	bad := fieldErr(field, "Escribe una fecha y hora válidas.")
	if !rfc3339Strict.MatchString(s) {
		return time.Time{}, bad
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, bad
	}
	if _, off := t.Zone(); off > maxUTCOffset || off < -maxUTCOffset {
		return time.Time{}, bad
	}
	if y := t.UTC().Year(); y < 2000 || y > 2100 {
		return time.Time{}, bad
	}
	return t, nil
}

// checkTimes: el fin va después del inicio y el evento dura como máximo
// MaxDuration. Si no, 422 INVALID_TIME.
func checkTimes(starts, ends time.Time) *apiError {
	if !ends.After(starts) {
		return &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_TIME",
			message: "El evento debe terminar después de empezar.", details: map[string]any{"field": "endsAt"}}
	}
	if ends.Sub(starts) > MaxDuration {
		return &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_TIME",
			message: "Un evento puede durar como máximo 30 días.", details: map[string]any{"field": "endsAt"}}
	}
	return nil
}

// tzName: forma canónica de un nombre IANA, sin "." ni "//", que en Linux
// LoadLocation aceptaría como ruta de archivo y el navegador rechaza.
var tzName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+\-]*(/[A-Za-z0-9_+\-]+)*$`)

// validTimezone acepta solo zonas IANA (America/Bogota, Europe/Madrid…).
func validTimezone(name string) bool {
	if name == "" || name == "Local" || len(name) > 64 || !tzName.MatchString(name) {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// cleanJoinURL valida el enlace de un evento virtual: https://, sin
// espacios ni caracteres raros, con host y de 500 caracteres o menos. No
// se conecta con ninguna plataforma: solo se guarda y se muestra.
func cleanJoinURL(raw string) (string, *apiError) {
	s := strings.TrimSpace(raw)
	bad := &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_URL",
		message: "Pega el enlace completo del evento, empezando por https://.",
		details: map[string]any{"field": "joinUrl"}}
	if len(s) > maxJoinURLLen || !strings.HasPrefix(s, "https://") {
		return "", bad
	}
	for _, r := range s {
		// unicode.Cf: caracteres de formato invisibles (bidi, espacios de ancho
		// cero) que pueden disfrazar a qué sitio lleva el enlace.
		if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '<' || r == '>' || r == '"' {
			return "", bad
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", bad
	}
	return s, nil
}

// errJoinURLInPerson: el enlace es solo para eventos virtuales.
func errJoinURLInPerson() *apiError {
	return fieldErr("joinUrl", "Solo los eventos virtuales llevan enlace. Marca el evento como virtual para agregarlo.")
}

// fromDBError traduce los CHECK de la tabla events que la validación no
// alcanza a cubrir. Devuelve nil si no es uno de ellos.
func fromDBError(err error) *apiError {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "events_location_ready", "events_join_url_check":
		// Hoy la base exige el enlace en todo evento virtual, también en
		// borrador.
		return &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_URL",
			message: "Para un evento virtual, pega el enlace del evento (https://…).",
			details: map[string]any{"field": "joinUrl"}}
	case "events_check":
		return &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_TIME",
			message: "El evento debe terminar después de empezar.", details: map[string]any{"field": "endsAt"}}
	}
	return &apiError{status: http.StatusUnprocessableEntity, code: "VALIDATION_ERROR",
		message: "Revisa los datos del evento.", details: map[string]any{}}
}

// ---- Rutas (slugs) ----

const maxSlugLen = 60

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c",
)

// Slugify arma la ruta de un título: minúsculas, sin tildes y con guiones.
// Si no queda nada (por ejemplo, solo emojis), usa "evento".
func Slugify(title string) string {
	s := accents.Replace(strings.ToLower(title))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	out := b.String()
	if len(out) > maxSlugLen {
		out = strings.TrimRight(out[:maxSlugLen], "-")
	}
	if out == "" {
		return "evento"
	}
	return out
}

// maxSlugTries: cuántos sufijos (-2, -3…) se prueban antes de uno aleatorio.
const maxSlugTries = 50

// insertWithFreeSlug inserta el evento con la primera ruta libre: la del
// título y luego -2, -3… La unicidad la decide la base (índice único y el
// trigger de rutas de lugares y subrutas reservadas), que ve TODOS los
// eventos aunque la RLS oculte los borradores de otras personas. Cada
// intento va en un savepoint para no abortar la transacción. La ruta queda
// fija: cambiar el título no la cambia (la URL es estable para Google).
func insertWithFreeSlug(ctx context.Context, tx pgx.Tx, in eventdb.InsertMyEventParams) (string, error) {
	base := Slugify(in.Title)
	for i := 1; i <= maxSlugTries+1; i++ {
		slug := base
		switch {
		case i > maxSlugTries:
			slug = fmt.Sprintf("%s-%s", base, strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
		case i > 1:
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		in.Slug = slug
		taken, err := tryInsert(ctx, tx, in)
		if err != nil {
			return "", err
		}
		if !taken {
			return slug, nil
		}
	}
	return "", errors.New("event: no free slug")
}

func tryInsert(ctx context.Context, tx pgx.Tx, in eventdb.InsertMyEventParams) (taken bool, err error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("savepoint: %w", err)
	}
	if _, err := eventdb.New(sp).InsertMyEvent(ctx, in); err != nil {
		_ = sp.Rollback(ctx)
		if slugTaken(err) {
			return true, nil
		}
		return false, err
	}
	if err := sp.Commit(ctx); err != nil {
		return false, fmt.Errorf("release savepoint: %w", err)
	}
	return false, nil
}

// slugTaken: la ruta ya es de otro evento o lugar (23505) o es una subruta
// reservada de la ciudad (23514 del trigger, sin nombre de restricción).
func slugTaken(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	switch pgErr.Code {
	case "23505":
		return true
	case "23514":
		return pgErr.ConstraintName == ""
	}
	return false
}

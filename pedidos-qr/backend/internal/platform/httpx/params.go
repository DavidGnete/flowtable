package httpx

import (
	"strings"
	"unicode/utf8"
)

// maxSlugLen es el largo máximo de una ruta (slug) de la plataforma.
const maxSlugLen = 120

// ValidSlug dice si s puede ser la ruta (slug) de un lugar, evento, ciudad o
// tipo: de 1 a 120 caracteres a-z, 0-9 o guion. Lo que no cumple no existe,
// así que el handler responde 404 (o 422 si viene en el cuerpo) sin consultar
// la base. Así un NUL, que es UTF-8 válido pero PostgreSQL rechaza (SQLSTATE
// 22021), o bytes inválidos no terminan en un 500.
func ValidSlug(s string) bool {
	if s == "" || len(s) > maxSlugLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// ValidText dice si s se puede mandar como texto a PostgreSQL: UTF-8 válido y
// sin NUL (utf8.ValidString acepta el NUL; la base no).
func ValidText(s string) bool {
	return utf8.ValidString(s) && strings.IndexByte(s, 0) < 0
}

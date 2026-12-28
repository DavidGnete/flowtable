package event

import "testing"

// Regresión de un hallazgo de qa-fuzz, ya corregido (28 dic 2026). Antes se podía borrar junto con
// testdata/fuzz/FuzzTimezoneCanonical): validTimezone solo llama a
// time.LoadLocation. Donde Go lee las zonas de una carpeta (Linux con
// /usr/share/zoneinfo, como la imagen distroless de producción), acepta
// nombres no canónicos como "America/./Bogota" o "America//Bogota": el
// sistema de archivos los resuelve. Esos nombres se guardan en
// events.timezone y el navegador (Intl.DateTimeFormat) los rechaza, así que
// la página pública muestra la hora en UTC. En Windows y en la imagen alpine
// de desarrollo (zoneinfo.zip, búsqueda exacta) esta prueba pasa; en Linux
// con tzdata falla con las semillas.

func FuzzTimezoneCanonical(f *testing.F) {
	f.Add("America/./Bogota")
	f.Add("America//Bogota")
	f.Add("./America/Bogota")
	f.Fuzz(func(t *testing.T, tz string) {
		if validTimezone(tz) && !tzRe.MatchString(tz) {
			t.Fatalf("validTimezone aceptó el nombre no canónico %q", tz)
		}
	})
}

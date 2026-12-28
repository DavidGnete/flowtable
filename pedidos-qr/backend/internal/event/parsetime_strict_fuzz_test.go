package event

import (
	"encoding/json"
	"testing"
	"time"
)

// Regresión de un hallazgo de qa-fuzz, ya corregido (28 dic 2026). Antes se podía borrar junto con
// testdata/fuzz/FuzzParseTimeStrict): parseTime usa time.Parse con el
// formato RFC 3339, que es más laxo que la norma. Acepta la hora con un
// dígito ("T0:00:00") y desfases de 24 horas o más ("+24:60" = +25:00).
// El instante resultante tiene un desfase que el propio Go no puede volver a
// leer ni pasar a JSON (Time.MarshalJSON falla con horas de zona fuera de
// 0..23), y el tope de años se revisa con el año local, no el de UTC. Hoy no
// rompe nada visible porque la API guarda y responde en UTC, pero cualquier
// código que serialice la fecha tal como llegó respondería 500. Esta prueba
// falla con la semilla hasta que parseTime rechace lo que no es RFC 3339
// estricto (por ejemplo, exigir que t.Format(time.RFC3339Nano) vuelva a
// leerse, o validar el texto con una regex antes de time.Parse).

func FuzzParseTimeStrict(f *testing.F) {
	f.Add("2000-01-01T0:00:00+24:60")
	f.Add("2026-12-31T20:00:00-05:00")
	f.Fuzz(func(t *testing.T, s string) {
		tm, ae := parseTime("startsAt", s)
		if ae != nil {
			return
		}
		back, err := time.Parse(time.RFC3339, tm.Format(time.RFC3339Nano))
		if err != nil || !back.Equal(tm) {
			t.Fatalf("parseTime(%q) aceptó una fecha que no se puede volver a leer: %v", s, err)
		}
		if _, err := json.Marshal(tm); err != nil {
			t.Fatalf("parseTime(%q) aceptó una fecha que no se puede pasar a JSON: %v", s, err)
		}
	})
}

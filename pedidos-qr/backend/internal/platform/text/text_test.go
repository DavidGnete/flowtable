package text

import "testing"

func TestLine(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"  Fonda La Palma  ", "Fonda La Palma", true},
		{"Café", "Café", true},
		{"a", "", false},                    // menos del mínimo
		{"dos\nlíneas", "", false},          // salto de línea
		{"nul\x00", "", false},              // control
		{"abc\u202Efdp.exe", "", false},     // RLO
		{"marca\u200Finvisible", "", false}, // RLM
		{"aisla\u2067do", "", false},        // RLI
		{"\xff\xfe", "", false},             // UTF-8 inválido
	}
	for _, c := range cases {
		got, ok := Line(c.in, 2, 80)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Line(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if _, ok := Line("abcdef", 2, 5); ok {
		t.Error("Line debe rechazar más del máximo")
	}
}

func TestBlock(t *testing.T) {
	got, ok := Block("  Hola\r\nmundo\tcon tab  ", 100)
	if !ok || got != "Hola\nmundo\tcon tab" {
		t.Errorf("Block = %q, %v", got, ok)
	}
	if got, ok := Block("", 100); !ok || got != "" {
		t.Errorf("Block vacío = %q, %v", got, ok)
	}
	for _, in := range []string{"bell\a", "x\u202Ey", "x\u2066y", "\xff"} {
		if _, ok := Block(in, 100); ok {
			t.Errorf("Block(%q) debía rechazarse", in)
		}
	}
	if _, ok := Block("abcdef", 5); ok {
		t.Error("Block debe rechazar más del máximo")
	}
}

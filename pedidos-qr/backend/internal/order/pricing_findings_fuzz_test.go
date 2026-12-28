package order

import "testing"

// Regresión de dos hallazgos de qa-fuzz, ya corregidos en Compute: la base
// redondeada se acota a la línea y el tope se revisa antes de sumar.

// FuzzComputeAnyCents: la API del catálogo acepta cualquier precio en
// centavos (0..maxPriceCents, sin exigir pesos enteros). Con un precio que no
// es múltiplo de 100 y tarifa 0, la base se redondea hacia arriba y el
// impuesto de la línea sale negativo (150 centavos → base 200, impuesto
// -50). orders.tax_cents tiene CHECK (tax_cents >= 0): el pedido no se
// puede guardar.
func FuzzComputeAnyCents(f *testing.F) {
	f.Add([]byte{0, 0, 150, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		lines, tip := linesFrom(data, anyCents)
		checkCompute(t, lines, tip)
	})
}

// FuzzComputeDBDomain: la base solo exige price_cents >= 0. Si un precio
// guardado es cercano a MaxInt64, Compute suma las opciones antes de revisar
// el tope y el unitario se desborda a negativo sin dar ErrAmountTooLarge.
func FuzzComputeDBDomain(f *testing.F) {
	f.Add([]byte{0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		lines, tip := linesFrom(data, anyNonNeg)
		checkCompute(t, lines, tip)
	})
}

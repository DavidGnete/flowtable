package order

import (
	"encoding/binary"
	"errors"
	"math/big"
	"testing"
)

// Pruebas fuzz del cálculo de totales (qa-fuzz). Un oráculo con enteros de
// precisión arbitraria (math/big) calcula lo que dice contracts.md
// ("Totales") y se compara con Compute: mismo resultado, nunca negativo,
// sin desborde de int64 y el error correcto cuando se pasa del tope.

// catalogMaxPrice es maxPriceCents de internal/catalog (no exportado): el
// tope de precio de un producto o una opción en el panel.
const catalogMaxPrice = 100_000_000_000

// priceDomain dice cómo se leen los precios de los bytes.
type priceDomain int

const (
	wholePesos priceDomain = iota // 0..catalogMaxPrice, múltiplos de 100 (lo que escribe el panel)
	anyCents                      // 0..catalogMaxPrice, cualquier centavo (lo que acepta la API del catálogo)
	anyNonNeg                     // 0..MaxInt64 (lo que acepta el CHECK de la base)
)

type byteReader struct{ b []byte }

func (r *byteReader) u8() uint8 {
	if len(r.b) == 0 {
		return 0
	}
	v := r.b[0]
	r.b = r.b[1:]
	return v
}

func (r *byteReader) u64() uint64 {
	var buf [8]byte
	n := copy(buf[:], r.b)
	r.b = r.b[n:]
	return binary.LittleEndian.Uint64(buf[:])
}

func (r *byteReader) price(d priceDomain) int64 {
	v := r.u64()
	switch d {
	case wholePesos:
		return int64(v%(catalogMaxPrice/100+1)) * 100 // #nosec G115 -- acotado
	case anyCents:
		return int64(v % (catalogMaxPrice + 1)) // #nosec G115 -- acotado
	}
	return int64(v &^ (1 << 63)) // #nosec G115 -- sin el bit de signo
}

// linesFrom arma hasta 50 líneas válidas para Compute: cantidad 1..50,
// tarifa 0..10000 (CHECK de la base) y hasta 20 opciones.
func linesFrom(data []byte, d priceDomain) ([]PriceLine, Tip) {
	r := &byteReader{data}
	tip := Tip{}
	switch r.u8() % 5 {
	case 0:
		tip.Kind = TipNone
	case 1:
		tip.Kind = TipPercent
		tip.Percent = int64(r.u8() % 20)
	case 2:
		tip.Kind = TipAmount
		tip.AmountCents = int64(r.u64()%2_000_000_000_000) - 1000 // #nosec G115 -- acotado
	case 3:
		tip.Kind = ""
	default:
		tip.Kind = "bogus"
	}
	n := int(r.u8()%50) + 1
	lines := make([]PriceLine, 0, n)
	for range n {
		l := PriceLine{BasePriceCents: r.price(d)}
		for range int(r.u8() % 21) {
			l.ModifierCents = append(l.ModifierCents, r.price(d))
		}
		l.Quantity = int64(r.u8()%50) + 1
		l.TaxRateBps = int64(binary.LittleEndian.Uint16([]byte{r.u8(), r.u8()}) % 10001)
		lines = append(lines, l)
	}
	return lines, tip
}

var (
	bigMax  = big.NewInt(MaxOrderCents)
	bigZero = big.NewInt(0)
)

// roundPesoBig es redondeoPeso(num/den) con precisión arbitraria.
func roundPesoBig(num, den *big.Int) *big.Int {
	n := new(big.Int).Add(num, new(big.Int).Mul(big.NewInt(50), den))
	n.Quo(n, new(big.Int).Mul(big.NewInt(100), den))
	return n.Mul(n, big.NewInt(100))
}

// checkCompute compara Compute con el oráculo.
func checkCompute(t *testing.T, lines []PriceLine, tip Tip) {
	t.Helper()
	got, err := Compute(lines, tip)

	sub, tax := new(big.Int), new(big.Int)
	type lineWant struct{ unit, total, tax *big.Int }
	want := make([]lineWant, 0, len(lines))
	tooLarge := false
	for _, l := range lines {
		unit := big.NewInt(l.BasePriceCents)
		for _, m := range l.ModifierCents {
			unit.Add(unit, big.NewInt(m))
		}
		total := new(big.Int).Mul(unit, big.NewInt(l.Quantity))
		if unit.Cmp(bigMax) > 0 || total.Cmp(bigMax) > 0 {
			tooLarge = true
			break
		}
		base := roundPesoBig(new(big.Int).Mul(total, big.NewInt(10000)), big.NewInt(10000+l.TaxRateBps))
		if base.Cmp(total) > 0 { // la base nunca supera la línea: el impuesto no es negativo
			base.Set(total)
		}
		lt := new(big.Int).Sub(total, base)
		want = append(want, lineWant{unit, total, lt})
		sub.Add(sub, total)
		tax.Add(tax, lt)
		if sub.Cmp(bigMax) > 0 {
			tooLarge = true
			break
		}
	}
	if tooLarge {
		if !errors.Is(err, ErrAmountTooLarge) {
			t.Fatalf("Compute debía dar ErrAmountTooLarge, dio %v (%+v)", err, got)
		}
		return
	}
	tipWant := new(big.Int)
	tipOK := true
	switch tip.Kind {
	case TipNone, "":
	case TipPercent:
		tipOK = tip.Percent == 5 || tip.Percent == 10 || tip.Percent == 15
		tipWant = roundPesoBig(new(big.Int).Mul(sub, big.NewInt(tip.Percent)), big.NewInt(100))
	case TipAmount:
		tipOK = tip.AmountCents >= 0 && tip.AmountCents%100 == 0 && big.NewInt(tip.AmountCents).Cmp(sub) <= 0
		tipWant = big.NewInt(tip.AmountCents)
	default:
		tipOK = false
	}
	if !tipOK {
		if !errors.Is(err, ErrInvalidTip) {
			t.Fatalf("Compute debía dar ErrInvalidTip con %+v, dio %v", tip, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("Compute falló sin motivo: %v", err)
	}
	if len(got.Lines) != len(want) {
		t.Fatalf("Compute devolvió %d líneas, quería %d", len(got.Lines), len(want))
	}
	for i, w := range want {
		g := got.Lines[i]
		if big.NewInt(g.UnitPriceCents).Cmp(w.unit) != 0 || big.NewInt(g.TotalCents).Cmp(w.total) != 0 || big.NewInt(g.TaxCents).Cmp(w.tax) != 0 {
			t.Fatalf("línea %d: %+v, quería unit=%v total=%v tax=%v", i, g, w.unit, w.total, w.tax)
		}
		if g.UnitPriceCents < 0 || g.TotalCents < 0 || g.TaxCents < 0 || g.TaxCents > g.TotalCents {
			t.Fatalf("línea %d con valores fuera de rango: %+v (%+v)", i, g, lines[i])
		}
	}
	total := new(big.Int).Add(sub, tipWant)
	if big.NewInt(got.SubtotalCents).Cmp(sub) != 0 || big.NewInt(got.TaxCents).Cmp(tax) != 0 ||
		big.NewInt(got.TipCents).Cmp(tipWant) != 0 || big.NewInt(got.TotalCents).Cmp(total) != 0 {
		t.Fatalf("totales %+v, quería sub=%v tax=%v tip=%v total=%v", got, sub, tax, tipWant, total)
	}
	if got.SubtotalCents < 0 || got.TaxCents < 0 || got.TipCents < 0 || got.TotalCents < got.SubtotalCents || tax.Cmp(bigZero) < 0 {
		t.Fatalf("totales negativos o incoherentes: %+v", got)
	}
}

// FuzzCompute usa precios como los del panel (pesos enteros, hasta el tope
// del catálogo).
func FuzzCompute(f *testing.F) {
	f.Add([]byte{1, 10, 0, 0x40, 0x42, 0x0f, 0, 0, 0, 0, 0, 0, 0, 0x20, 0x03})
	f.Add([]byte{2, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 20})
	f.Add(make([]byte, 64))
	f.Fuzz(func(t *testing.T, data []byte) {
		lines, tip := linesFrom(data, wholePesos)
		checkCompute(t, lines, tip)
	})
}

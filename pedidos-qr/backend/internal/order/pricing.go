package order

import "errors"

// Cálculo de totales (contracts.md, "Totales"). Es la ÚNICA implementación:
// funciones puras, aritmética entera en centavos, sin acceso a la base.

// MaxOrderCents limita el subtotal para que ninguna multiplicación desborde
// int64 (línea × 10000 cabe de sobra). 10 billones de centavos = 100.000
// millones de pesos: ningún pedido real llega ahí.
const MaxOrderCents int64 = 10_000_000_000_000

// Errores del cálculo.
var (
	ErrAmountTooLarge = errors.New("order: amount too large")
	ErrInvalidTip     = errors.New("order: invalid tip")
)

// TipKind es el tipo de propina que elige el cliente.
type TipKind string

// Tipos de propina.
const (
	TipNone    TipKind = "none"
	TipPercent TipKind = "percent"
	TipAmount  TipKind = "amount"
)

// TipPercents son los porcentajes permitidos.
var TipPercents = []int64{5, 10, 15}

// Tip es la propina pedida.
type Tip struct {
	Kind        TipKind
	Percent     int64
	AmountCents int64
}

// PriceLine es una línea del pedido para el cálculo.
type PriceLine struct {
	BasePriceCents int64   // precio del producto
	ModifierCents  []int64 // precio de cada opción elegida
	Quantity       int64
	TaxRateBps     int64 // ya resuelta: la del producto o la del local
}

// LineTotals es el resultado de una línea.
type LineTotals struct {
	UnitPriceCents int64 // precio + opciones
	TotalCents     int64 // unitario × cantidad, impuesto incluido
	TaxCents       int64
}

// Totals es el resultado del pedido.
type Totals struct {
	Lines         []LineTotals
	SubtotalCents int64 // Σ líneas, impuesto incluido
	TaxCents      int64 // informativo, contenido en el subtotal
	TipCents      int64
	TotalCents    int64 // subtotal + propina
}

// RoundPeso devuelve num/den redondeado al múltiplo de 100 centavos más
// cercano, con las mitades hacia arriba. num >= 0 y den > 0.
func RoundPeso(num, den int64) int64 {
	return (num + 50*den) / (100 * den) * 100
}

// TaxRate es la tarifa que aplica: la del producto o, si no tiene, la del local.
func TaxRate(productBps *int32, storeBps int32) int64 {
	if productBps != nil {
		return int64(*productBps)
	}
	return int64(storeBps)
}

// Compute calcula los totales. Las cantidades y precios ya vienen validados
// (no negativos, cantidad 1..50); aquí solo se protege del desborde y se
// valida la propina contra el subtotal.
func Compute(lines []PriceLine, tip Tip) (Totals, error) {
	out := Totals{Lines: make([]LineTotals, 0, len(lines))}
	for _, l := range lines {
		// Se revisa antes de sumar: un precio enorme más una opción no puede
		// desbordar int64 y dar un total negativo.
		unit := l.BasePriceCents
		if unit > MaxOrderCents {
			return Totals{}, ErrAmountTooLarge
		}
		for _, m := range l.ModifierCents {
			if m > MaxOrderCents-unit {
				return Totals{}, ErrAmountTooLarge
			}
			unit += m
		}
		if unit > MaxOrderCents || l.Quantity > 0 && unit > MaxOrderCents/l.Quantity {
			return Totals{}, ErrAmountTooLarge
		}
		line := unit * l.Quantity
		// La base se redondea a pesos enteros; con centavos sueltos podría
		// quedar por encima de la línea y el impuesto saldría negativo.
		base := min(RoundPeso(line*10000, 10000+l.TaxRateBps), line)
		lt := LineTotals{UnitPriceCents: unit, TotalCents: line, TaxCents: line - base}
		out.Lines = append(out.Lines, lt)
		out.SubtotalCents += line
		out.TaxCents += lt.TaxCents
		if out.SubtotalCents > MaxOrderCents {
			return Totals{}, ErrAmountTooLarge
		}
	}

	switch tip.Kind {
	case TipNone, "":
	case TipPercent:
		if !validPercent(tip.Percent) {
			return Totals{}, ErrInvalidTip
		}
		out.TipCents = RoundPeso(out.SubtotalCents*tip.Percent, 100)
	case TipAmount:
		if tip.AmountCents < 0 || tip.AmountCents%100 != 0 || tip.AmountCents > out.SubtotalCents {
			return Totals{}, ErrInvalidTip
		}
		out.TipCents = tip.AmountCents
	default:
		return Totals{}, ErrInvalidTip
	}
	out.TotalCents = out.SubtotalCents + out.TipCents
	return out, nil
}

func validPercent(p int64) bool {
	for _, v := range TipPercents {
		if p == v {
			return true
		}
	}
	return false
}

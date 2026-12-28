package order

import (
	"errors"
	"testing"
	"time"

	"pedidos-qr/backend/internal/order/orderdb"
)

func TestRoundPeso(t *testing.T) {
	cases := []struct{ num, den, want int64 }{
		{0, 1, 0},
		{149, 1, 100},
		{150, 1, 200}, // mitad: hacia arriba
		{250, 1, 300},
		{5_000_000, 1, 5_000_000},
		{54_000_000_000, 10_800, 5_000_000},
		{78_000_000_000, 10_800, 7_222_200}, // 7.222.222,2 -> 7.222.200
	}
	for _, c := range cases {
		if got := RoundPeso(c.num, c.den); got != c.want {
			t.Errorf("RoundPeso(%d, %d) = %d, want %d", c.num, c.den, got, c.want)
		}
	}
}

func TestComputeRequiredExample(t *testing.T) {
	// Ejemplo obligatorio: línea de 5.400.000 al 8 % -> impuesto 400.000.
	got, err := Compute([]PriceLine{{BasePriceCents: 5_400_000, Quantity: 1, TaxRateBps: 800}}, Tip{Kind: TipNone})
	if err != nil {
		t.Fatal(err)
	}
	if got.TaxCents != 400_000 || got.SubtotalCents != 5_400_000 || got.TotalCents != 5_400_000 {
		t.Fatalf("totales = %+v", got)
	}
}

func TestComputeOptionsRatesAndTips(t *testing.T) {
	lines := []PriceLine{
		// 2.800.000 + 800.000 + 300.000 = 3.900.000 × 2 = 7.800.000 al 8 %
		{BasePriceCents: 2_800_000, ModifierCents: []int64{800_000, 300_000}, Quantity: 2, TaxRateBps: 800},
		// 1.000.000 × 1 al 19 %: base 840.336,13 -> 840.300, impuesto 159.700
		{BasePriceCents: 1_000_000, Quantity: 1, TaxRateBps: 1900},
		// sin impuesto
		{BasePriceCents: 250_000, Quantity: 3, TaxRateBps: 0},
	}
	got, err := Compute(lines, Tip{Kind: TipPercent, Percent: 10})
	if err != nil {
		t.Fatal(err)
	}
	wantLines := []LineTotals{
		{UnitPriceCents: 3_900_000, TotalCents: 7_800_000, TaxCents: 577_800},
		{UnitPriceCents: 1_000_000, TotalCents: 1_000_000, TaxCents: 159_700},
		{UnitPriceCents: 250_000, TotalCents: 750_000, TaxCents: 0},
	}
	for i, w := range wantLines {
		if got.Lines[i] != w {
			t.Errorf("línea %d = %+v, want %+v", i, got.Lines[i], w)
		}
	}
	if got.SubtotalCents != 9_550_000 || got.TaxCents != 737_500 {
		t.Errorf("subtotal = %d, impuesto = %d", got.SubtotalCents, got.TaxCents)
	}
	if got.TipCents != 955_000 || got.TotalCents != 10_505_000 {
		t.Errorf("propina = %d, total = %d", got.TipCents, got.TotalCents)
	}

	// Propina en porcentaje con redondeo al peso: 5 % de 1.230.000 = 61.500.
	tip, err := Compute([]PriceLine{{BasePriceCents: 1_230_000, Quantity: 1}}, Tip{Kind: TipPercent, Percent: 5})
	if err != nil || tip.TipCents != 61_500 {
		t.Errorf("propina 5 %% = %d, err %v", tip.TipCents, err)
	}
	// 15 % de 1.010.000 = 151.500 (exacto); 5 % de 1.010.000 = 50.500.
	tip, _ = Compute([]PriceLine{{BasePriceCents: 1_010_000, Quantity: 1}}, Tip{Kind: TipPercent, Percent: 15})
	if tip.TipCents != 151_500 {
		t.Errorf("propina 15 %% = %d", tip.TipCents)
	}
	// 5 % de 1.001.000 = 50.050 -> 50.100 (mitad hacia arriba).
	tip, _ = Compute([]PriceLine{{BasePriceCents: 1_001_000, Quantity: 1}}, Tip{Kind: TipPercent, Percent: 5})
	if tip.TipCents != 50_100 {
		t.Errorf("propina con mitad = %d, want 50100", tip.TipCents)
	}

	fixed, err := Compute([]PriceLine{{BasePriceCents: 1_000_000, Quantity: 1}}, Tip{Kind: TipAmount, AmountCents: 300_000})
	if err != nil || fixed.TipCents != 300_000 || fixed.TotalCents != 1_300_000 {
		t.Errorf("propina fija = %+v, err %v", fixed, err)
	}
}

func TestComputeRejects(t *testing.T) {
	one := []PriceLine{{BasePriceCents: 1_000_000, Quantity: 1}}
	for name, tip := range map[string]Tip{
		"amount above subtotal": {Kind: TipAmount, AmountCents: 1_000_100},
		"amount with cents":     {Kind: TipAmount, AmountCents: 150},
		"negative amount":       {Kind: TipAmount, AmountCents: -100},
		"percent not allowed":   {Kind: TipPercent, Percent: 12},
		"unknown kind":          {Kind: "gift"},
	} {
		if _, err := Compute(one, tip); !errors.Is(err, ErrInvalidTip) {
			t.Errorf("%s: err = %v, want ErrInvalidTip", name, err)
		}
	}
	huge := []PriceLine{{BasePriceCents: MaxOrderCents, Quantity: 2}}
	if _, err := Compute(huge, Tip{}); !errors.Is(err, ErrAmountTooLarge) {
		t.Errorf("err = %v, want ErrAmountTooLarge", err)
	}
}

// counterFacts es un pedido en caja en el estado dado.
func counterFacts(from Status, prep, paid bool) facts {
	return facts{status: from, method: orderdb.PaymentMethodCounter, paid: paid, hasPreparation: prep}
}

func TestNextStateTable(t *testing.T) {
	all := []Status{StatusAwaitingPayment, StatusReceived, StatusPreparing, StatusReady, StatusDelivered, StatusCancelled, StatusExpired}
	type key struct {
		from   Status
		ev     string
		prep   bool
		reason bool
	}
	// Lo permitido (sin pagar); todo lo demás debe dar TransitionError o
	// ErrReasonRequired.
	allowed := map[key]Status{
		{StatusReceived, "preparing", true, false}:  StatusPreparing,
		{StatusPreparing, "ready", true, false}:     StatusReady,
		{StatusReady, "delivered", true, false}:     StatusDelivered,
		{StatusReceived, "delivered", false, false}: StatusDelivered,
		{StatusPreparing, "ready", false, false}:    StatusReady,
		{StatusReady, "delivered", false, false}:    StatusDelivered,
	}
	for _, prep := range []bool{true, false} {
		// Entregado sin pagar se puede cancelar con motivo ("No pagó").
		for _, st := range []Status{StatusReceived, StatusPreparing, StatusReady, StatusAwaitingPayment, StatusDelivered} {
			allowed[key{st, "cancelled", prep, true}] = StatusCancelled
		}
		allowed[key{StatusAwaitingPayment, "cancelled", prep, false}] = StatusCancelled
		allowed[key{StatusAwaitingPayment, "pay", prep, false}] = StatusReceived
		allowed[key{StatusExpired, "pay", prep, false}] = StatusReceived
		allowed[key{StatusCancelled, "pay", prep, false}] = StatusCancelled
		// Preparado o entregado sin pagar: se registra el pago, el estado sigue.
		for _, st := range []Status{StatusReceived, StatusPreparing, StatusReady, StatusDelivered} {
			allowed[key{st, "pay", prep, false}] = st
		}
	}

	for _, paid := range []bool{false, true} {
		for _, from := range all {
			for _, prep := range []bool{true, false} {
				for _, withReason := range []bool{false, true} {
					reason := ""
					if withReason {
						reason = "cliente se fue"
					}
					events := map[string]Event{"pay": PaymentApproved(nil, "")}
					for _, to := range all {
						events[string(to)] = MoveTo(to, reason, nil)
					}
					for name, ev := range events {
						if name == "pay" && withReason {
							continue
						}
						got, late, err := next(counterFacts(from, prep, paid), ev)
						if paid && name == "pay" {
							if !errors.Is(err, ErrAlreadyPaid) {
								t.Errorf("%s pagado --pay--> err = %v, want ErrAlreadyPaid", from, err)
							}
							continue
						}
						want, ok := allowed[key{from, name, prep, withReason && name == "cancelled"}]
						if paid && from == StatusDelivered && name == "cancelled" {
							ok = false // entregado y pagado: ya terminó
						}
						if ok {
							if err != nil || got != want {
								t.Errorf("%s --%s (prep=%v, motivo=%v, pagado=%v)--> %s, %v; want %s", from, name, prep, withReason, paid, got, err, want)
							}
							if late != (from == StatusExpired && name == "pay") {
								t.Errorf("%s --%s--> latePayment = %v", from, name, late)
							}
							continue
						}
						needsReason := name == "cancelled" && !withReason &&
							(from == StatusReceived || from == StatusPreparing || from == StatusReady ||
								(from == StatusDelivered && !paid))
						var te *TransitionError
						switch {
						case needsReason && !errors.Is(err, ErrReasonRequired):
							t.Errorf("%s -> cancelled sin motivo: err = %v, want ErrReasonRequired", from, err)
						case !needsReason && !errors.As(err, &te):
							t.Errorf("%s --%s (prep=%v, pagado=%v)--> %s, err = %v; want TransitionError", from, name, prep, paid, got, err)
						}
					}
				}
			}
		}
	}

	// Vencer: solo awaiting_payment con el plazo cumplido y sin "Ya pagué".
	expiring := facts{status: StatusAwaitingPayment, method: orderdb.PaymentMethodTransfer, pastExpiry: true}
	if to, _, err := next(expiring, Expire()); err != nil || to != StatusExpired {
		t.Errorf("vencer = %s, %v", to, err)
	}
	expiring.claimed = true
	if _, _, err := next(expiring, Expire()); err == nil {
		t.Error("venció un pedido con \"Ya pagué\" sin revisar")
	}
	for _, from := range all {
		if _, _, err := next(facts{status: from}, Expire()); err == nil {
			t.Errorf("%s: venció antes del plazo", from)
		}
		if from != StatusAwaitingPayment {
			if _, _, err := next(facts{status: from, pastExpiry: true}, Expire()); err == nil {
				t.Errorf("%s: venció sin estar por cobrar", from)
			}
		}
	}
}

func TestNextPaymentEvents(t *testing.T) {
	all := []Status{StatusAwaitingPayment, StatusReceived, StatusPreparing, StatusReady, StatusDelivered, StatusCancelled, StatusExpired}
	transfer := func(from Status) facts {
		return facts{status: from, method: orderdb.PaymentMethodTransfer}
	}

	// Aceptar sin pago: solo awaiting_payment y con la opción del local.
	for _, from := range all {
		f := transfer(from)
		if _, _, err := next(f, AcceptUnpaid(nil)); !errors.Is(err, ErrPrepayRequired) {
			t.Errorf("%s sin la opción: err = %v, want ErrPrepayRequired", from, err)
		}
		f.prepareBeforePayment = true
		to, late, err := next(f, AcceptUnpaid(nil))
		if from == StatusAwaitingPayment {
			if err != nil || to != StatusReceived || late {
				t.Errorf("aceptar sin pago = %s %v %v", to, late, err)
			}
			continue
		}
		var te *TransitionError
		if !errors.As(err, &te) {
			t.Errorf("%s: aceptar sin pago err = %v, want TransitionError", from, err)
		}
	}
	online := facts{status: StatusAwaitingPayment, method: orderdb.PaymentMethodOnline, prepareBeforePayment: true}
	if _, _, err := next(online, AcceptUnpaid(nil)); err == nil {
		t.Error("un pedido en línea sin pagar no se acepta sin pago")
	}

	// "Ya pagué": transfer, sin pagar, no cancelado. No cambia el estado.
	for _, from := range all {
		to, _, err := next(transfer(from), PaymentClaimed())
		if from == StatusCancelled {
			if !errors.Is(err, ErrOrderClosed) {
				t.Errorf("reclamar cancelado: err = %v", err)
			}
			continue
		}
		if err != nil || to != from {
			t.Errorf("reclamar desde %s = %s, %v", from, to, err)
		}
	}
	if _, _, err := next(counterFacts(StatusAwaitingPayment, true, false), PaymentClaimed()); !errors.Is(err, ErrNotTransfer) {
		t.Errorf("reclamar en caja: err = %v", err)
	}
	paid := transfer(StatusReceived)
	paid.paid = true
	if _, _, err := next(paid, PaymentClaimed()); !errors.Is(err, ErrAlreadyPaid) {
		t.Errorf("reclamar pagado: err = %v", err)
	}

	// "No llegó": solo transfer sin pagar con "Ya pagué".
	claimed := transfer(StatusAwaitingPayment)
	claimed.claimed = true
	if to, _, err := next(claimed, PaymentRejected("no aparece", nil)); err != nil || to != StatusAwaitingPayment {
		t.Errorf("rechazar = %s, %v", to, err)
	}
	if _, _, err := next(claimed, PaymentRejected("", nil)); !errors.Is(err, ErrReasonRequired) {
		t.Errorf("rechazar sin motivo: err = %v", err)
	}
	for name, f := range map[string]facts{
		"sin reclamar": transfer(StatusAwaitingPayment),
		"pagado":       {status: StatusReceived, method: orderdb.PaymentMethodTransfer, paid: true, claimed: true},
		"en caja":      {status: StatusAwaitingPayment, method: orderdb.PaymentMethodCounter, claimed: true},
	} {
		if _, _, err := next(f, PaymentRejected("x", nil)); !errors.Is(err, ErrNothingToReject) {
			t.Errorf("rechazar %s: err = %v, want ErrNothingToReject", name, err)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := newRateLimiter(3, time.Minute)
	l.SetClock(func() time.Time { return now })
	for i := range 3 {
		if !l.Allow("ip:a", "qr:x") {
			t.Fatalf("intento %d rechazado", i+1)
		}
	}
	if l.Allow("ip:a", "qr:y") {
		t.Error("la IP superó el límite y pasó")
	}
	if l.Allow("ip:b", "qr:x") {
		t.Error("el QR superó el límite y pasó")
	}
	if !l.Allow("ip:b", "qr:y") {
		t.Error("otra IP y otro QR deben pasar")
	}
	now = now.Add(time.Minute + time.Second)
	if !l.Allow("ip:a", "qr:x") {
		t.Error("tras la ventana debe volver a pasar")
	}
}

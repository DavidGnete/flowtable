package order

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/tenant"
)

// Pruebas del endurecimiento del pago por transferencia (contracts.md §6.4).

// setClaimedAgo pone el "Ya pagué" del pedido hace interval (texto SQL) y su
// plazo ya vencido.
func (e *env) setClaimedAgo(t *testing.T, id uuid.UUID, interval string) {
	t.Helper()
	if _, err := e.admin.Exec(t.Context(),
		"UPDATE orders SET payment_claimed_at = now() - $2::interval, expires_at = now() - interval '1 minute' WHERE id = $1",
		id, interval); err != nil {
		t.Fatal(err)
	}
}

func (e *env) pendingCount(t *testing.T, storeID, orderID uuid.UUID) (atPoint, inStore int32) {
	t.Helper()
	var point uuid.UUID
	if err := e.admin.QueryRow(t.Context(), "SELECT service_point_id FROM orders WHERE id = $1", orderID).Scan(&point); err != nil {
		t.Fatal(err)
	}
	if err := db.WithTenant(t.Context(), e.app, storeID, func(tx pgx.Tx) error {
		r, err := orderdb.New(tx).CountPendingOrders(t.Context(), point)
		atPoint, inStore = r.AtPoint, r.InStore
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return atPoint, inStore
}

// Punto 1: un "Ya pagué" protege al pedido de vencer solo ClaimReviewWindow.
func TestClaimReviewWindow(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	respOld, idOld := e.create(t, f.transferOrder())
	respNew, idNew := e.create(t, f.transferOrder())
	e.mustClaim(t, respOld.TrackingToken, nil)
	e.mustClaim(t, respNew.TrackingToken, nil)
	e.setClaimedAgo(t, idOld, "2 hours 1 minute")
	e.setClaimedAgo(t, idNew, "1 hour 59 minutes")

	// Antes de vencer: el viejo ya no cuenta en el tope de pendientes; el nuevo sí.
	if at, in := e.pendingCount(t, f.id, idOld); at != 1 || in != 1 {
		t.Errorf("pendientes = %d en el punto, %d en el local; want 1 y 1", at, in)
	}

	e.expireNow(t, uuid.Nil) // corre la tarea sin tocar ningún pedido
	if st, _ := e.orderStatus(t, idOld); st != StatusExpired {
		t.Errorf("ya pagué de hace más de 2 h: estado = %s, want expired", st)
	}
	if st, _ := e.orderStatus(t, idNew); st != StatusAwaitingPayment {
		t.Errorf("ya pagué de hace menos de 2 h: estado = %s, want awaiting_payment", st)
	}
	// Vencido con "Ya pagué" (24 h): sigue en el tablero para un pago tardío.
	if _, ok := e.board(t, f.id).find(idOld); !ok {
		t.Error("vencido con ya pagué debe seguir en el tablero")
	}
	if ClaimReviewWindow.Hours() != 2 {
		t.Errorf("ClaimReviewWindow = %v; las consultas SQL dicen 2 horas", ClaimReviewWindow)
	}
}

// Punto 2: máximo 3 "Ya pagué" por pedido (también en el pedido vencido).
func TestClaimLimitCountsEvents(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())
	if tr := e.tracking(t, resp.TrackingToken); tr.ClaimsLeft != MaxClaimsPerOrder {
		t.Errorf("claimsLeft inicial = %d", tr.ClaimsLeft)
	}
	e.mustClaim(t, resp.TrackingToken, nil)
	e.mustAction(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "No llegó"})
	e.mustClaim(t, resp.TrackingToken, nil)
	e.mustAction(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "Tampoco"})
	// Un rechazo no devuelve cupo: se cuentan los eventos payment_claimed.
	if tr := e.mustClaim(t, resp.TrackingToken, nil); tr.ClaimsLeft != 0 || !tr.PaymentClaimed {
		t.Errorf("tercer ya pagué = %+v", tr)
	}
	e.mustAction(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "No"})
	wantError(t, e.claim(t, resp.TrackingToken, testImage(t, 40)), http.StatusConflict, "CLAIM_LIMIT")
	var proofs int
	if err := e.admin.QueryRow(t.Context(), "SELECT count(*) FROM payment_proofs WHERE order_id = $1", id).Scan(&proofs); err != nil || proofs != 0 {
		t.Errorf("el 4.º ya pagué no guarda captura: %d %v", proofs, err)
	}
	if tr := e.tracking(t, resp.TrackingToken); tr.PaymentClaimed || tr.ClaimsLeft != 0 {
		t.Errorf("tras CLAIM_LIMIT = %+v", tr)
	}
}

// Punto 3: discard-pending descarta los "Ya pagué" de más de 30 minutos.
func TestDiscardStaleClaims(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	_, plain := e.create(t, f.transferOrder())
	respRecent, recent := e.create(t, f.transferOrder())
	respOld, old := e.create(t, f.transferOrder())
	e.mustClaim(t, respRecent.TrackingToken, nil)
	e.mustClaim(t, respOld.TrackingToken, nil)
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET payment_claimed_at = now() - interval '29 minutes' WHERE id = $1", recent); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET payment_claimed_at = now() - interval '31 minutes' WHERE id = $1", old); err != nil {
		t.Fatal(err)
	}
	bo, _ := e.board(t, f.id).find(plain)
	var out DiscardPendingResponse
	decode(t, e.discard(t, f.id, bo.ServicePointID), &out)
	if out.Cancelled != 2 {
		t.Errorf("cancelados = %d, want 2", out.Cancelled)
	}
	for id, want := range map[uuid.UUID]Status{plain: StatusCancelled, old: StatusCancelled, recent: StatusAwaitingPayment} {
		if st, _ := e.orderStatus(t, id); st != want {
			t.Errorf("%s: estado = %s, want %s", id, st, want)
		}
	}
}

// Punto 4: "No llegó" no rechaza capturas que la caja no ha visto.
func TestRejectPaymentNewProof(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())
	e.mustClaim(t, resp.TrackingToken, testImage(t, 50))
	bo, _ := e.board(t, f.id).find(id)
	first := bo.Proofs[0].ID
	e.mustClaim(t, resp.TrackingToken, testImage(t, 51))
	bo, _ = e.board(t, f.id).find(id)
	latest := bo.Proofs[0].ID
	if latest == first {
		t.Fatal("la más nueva debe ir primero")
	}

	reject := func(seen any) *httptest.ResponseRecorder {
		t.Helper()
		return e.action(t, f.id, id, "reject-payment", map[string]any{"reason": "No llegó", "latestProofId": seen})
	}
	wantError(t, reject(first.String()), http.StatusConflict, "NEW_PROOF")
	wantError(t, reject(nil), http.StatusConflict, "NEW_PROOF")
	wantError(t, reject(uuid.NewString()), http.StatusConflict, "NEW_PROOF") // no es de este pedido
	wantError(t, reject("no-es-uuid"), http.StatusBadRequest, "INVALID_REQUEST")
	bo, _ = e.board(t, f.id).find(id)
	if !bo.PaymentClaimed || bo.Proofs[0].Status != "pending" || bo.Proofs[1].Status != "pending" {
		t.Fatalf("NEW_PROOF no debe cambiar nada: %+v", bo)
	}

	// Con la más nueva: rechaza las dos.
	rec := reject(latest.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("rechazar con la captura correcta: %d %s", rec.Code, rec.Body.String())
	}
	decode(t, rec, &bo)
	if bo.PaymentClaimed || bo.Proofs[0].Status != "rejected" || bo.Proofs[1].Status != "rejected" {
		t.Errorf("tras rechazar = %+v", bo)
	}

	// Sin capturas y con null: rechaza.
	resp2, id2 := e.create(t, f.transferOrder())
	e.mustClaim(t, resp2.TrackingToken, nil)
	rec = e.action(t, f.id, id2, "reject-payment", map[string]any{"reason": "No llegó", "latestProofId": nil})
	if rec.Code != http.StatusOK {
		t.Errorf("sin capturas y null: %d %s", rec.Code, rec.Body.String())
	}

	// Sin el campo: como antes (compatibilidad), aunque haya una pendiente.
	resp3, id3 := e.create(t, f.transferOrder())
	e.mustClaim(t, resp3.TrackingToken, testImage(t, 52))
	if bo := e.mustAction(t, f.id, id3, "reject-payment", map[string]any{"reason": "No llegó"}); bo.PaymentClaimed {
		t.Errorf("sin latestProofId = %+v", bo)
	}
	// Y lo que no es suyo sigue siendo 404 antes que NEW_PROOF.
	g := e.newPayStore(t, payOpts{transfer: true})
	wantError(t, e.action(t, g.id, id, "reject-payment", map[string]any{"reason": "x", "latestProofId": nil}),
		http.StatusNotFound, "ORDER_NOT_FOUND")
}

// Punto 5: el duplicado se guarda al subir: exact por sha256, similar por dHash.
func TestDuplicateKind(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	proofOf := func(id uuid.UUID) BoardProof {
		t.Helper()
		bo, ok := e.board(t, f.id).find(id)
		if !ok || len(bo.Proofs) == 0 {
			t.Fatalf("sin comprobante: %+v", bo)
		}
		return bo.Proofs[0]
	}
	wantDup := func(name string, p BoardProof, kind string, number int32) {
		t.Helper()
		switch {
		case kind == "" && (p.DuplicateKind != nil || p.DuplicateOfNumber != nil):
			t.Errorf("%s: duplicado = %v/%v, want ninguno", name, p.DuplicateKind, p.DuplicateOfNumber)
		case kind != "" && (p.DuplicateKind == nil || *p.DuplicateKind != kind ||
			p.DuplicateOfNumber == nil || *p.DuplicateOfNumber != number):
			t.Errorf("%s: duplicado = %v/%v, want %s de #%d", name, p.DuplicateKind, p.DuplicateOfNumber, kind, number)
		}
	}
	img := testImage(t, 7)
	// Mismos píxeles, otros bytes (un PNG ignora lo que va después de IEND):
	// distinto sha256, misma huella visual.
	sameLook := append(append([]byte{}, img...), 0)

	respA, idA := e.create(t, f.transferOrder())
	e.mustClaim(t, respA.TrackingToken, img)
	wantDup("A (la primera)", proofOf(idA), "", 0)

	respB, idB := e.create(t, f.transferOrder())
	e.mustClaim(t, respB.TrackingToken, img)
	wantDup("B (mismo archivo)", proofOf(idB), DuplicateExact, respA.Number)
	// A no cambia: se calcula una vez, al subir.
	wantDup("A después de B", proofOf(idA), "", 0)

	respC, idC := e.create(t, f.transferOrder())
	e.mustClaim(t, respC.TrackingToken, sameLook)
	wantDup("C (se ve igual)", proofOf(idC), DuplicateSimilar, respB.Number)

	respD, idD := e.create(t, f.transferOrder())
	e.mustClaim(t, respD.TrackingToken, testImage(t, 8))
	wantDup("D (otra imagen)", proofOf(idD), "", 0)

	// La misma captura dos veces en el mismo pedido: no es duplicado.
	e.mustClaim(t, respD.TrackingToken, testImage(t, 8))
	bo, _ := e.board(t, f.id).find(idD)
	if len(bo.Proofs) != 2 {
		t.Fatalf("comprobantes de D = %+v", bo.Proofs)
	}
	wantDup("D otra vez", bo.Proofs[0], "", 0)

	// Otro local con la misma captura: no es duplicado (RLS).
	g := e.newPayStore(t, payOpts{transfer: true})
	respG, idG := e.create(t, g.transferOrder())
	e.mustClaim(t, respG.TrackingToken, img)
	if bo, _ := e.board(t, g.id).find(idG); bo.Proofs[0].DuplicateKind != nil || bo.Proofs[0].DuplicateOfNumber != nil {
		t.Errorf("duplicado entre locales: %+v", bo.Proofs[0])
	}

	// Una captura de hace más de 30 días ya no cuenta.
	if _, err := e.admin.Exec(t.Context(),
		"UPDATE payment_proofs SET created_at = now() - interval '31 days' WHERE order_id = ANY($1)",
		[]uuid.UUID{idA, idB, idC}); err != nil {
		t.Fatal(err)
	}
	respE, idE := e.create(t, f.transferOrder())
	e.mustClaim(t, respE.TrackingToken, img)
	wantDup("E (las iguales son viejas)", proofOf(idE), "", 0)
}

// Punto 7: un token inexistente no crea llaves en el limitador por pedido; uno
// real usa el ID del pedido.
func TestClaimLimiterKeys(t *testing.T) {
	e := newEnv(t)
	e.svc.claimOrderLimiter = newRateLimiter(claimOrderLimit, time.Minute)
	for range 3 {
		wantError(t, e.claim(t, tenant.NewToken(), nil), http.StatusNotFound, "ORDER_NOT_FOUND")
	}
	if n := len(e.svc.claimOrderLimiter.hits); n != 0 {
		t.Errorf("llaves tras tokens inexistentes = %d, want 0", n)
	}
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())
	e.mustClaim(t, resp.TrackingToken, nil)
	if _, ok := e.svc.claimOrderLimiter.hits["order:"+id.String()]; !ok || len(e.svc.claimOrderLimiter.hits) != 1 {
		t.Errorf("llaves = %v, want solo order:%s", e.svc.claimOrderLimiter.hits, id)
	}
}

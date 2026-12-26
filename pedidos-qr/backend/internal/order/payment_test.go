package order

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg" // decodifica la captura servida
	"image/png"
	"io"
	"log/slog"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/tenant"
)

// Pruebas del pago por transferencia con comprobante (contracts.md §6.2).

type payOpts struct {
	transfer, prepay bool
}

// newPayStore crea un local que acepta transferencias (con dos medios activos
// y uno inactivo) y, si se pide, prepara antes del pago. Conecta un
// media.Store en una carpeta temporal.
func (e *env) newPayStore(t *testing.T, o payOpts) fixture {
	t.Helper()
	f := e.newStore(t, defaultOpts)
	if _, err := e.admin.Exec(t.Context(),
		"UPDATE stores SET accepts_transfer = $2, prepare_before_payment = $3 WHERE id = $1",
		f.id, o.transfer, o.prepay); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Exec(t.Context(), `
		INSERT INTO store_payment_methods (store_id, provider, account_type, account_number, holder_name, note, position, is_active)
		VALUES ($1, 'nequi', 'phone', '3001234567', 'Ana Pérez', 'Escribe tu número de pedido', 1, true),
		       ($1, 'bancolombia', 'savings', '12345678901', 'Local SAS', '', 0, true),
		       ($1, 'nu', 'key', 'local@nu', 'Inactivo', '', 2, false)`, f.id); err != nil {
		t.Fatal(err)
	}
	if e.svc.proofs == nil {
		ms, err := media.NewStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		e.svc.proofs = ms
	}
	return f
}

func (f fixture) transferOrder() CreateRequest {
	req := f.basicOrder()
	req.PaymentMethod = "transfer"
	return req
}

// testImage es un PNG de ruido; la misma semilla da los mismos bytes.
func testImage(t *testing.T, seed uint64) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// claimReq arma POST /orders/{token}/payment-claim, con captura si file != nil.
func claimReq(t *testing.T, token string, file []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if file != nil {
		fw, err := mw.CreateFormFile("file", "captura.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/orders/"+token+"/payment-claim", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func (e *env) claim(t *testing.T, token string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, claimReq(t, token, file))
	return rec
}

func (e *env) mustClaim(t *testing.T, token string, file []byte) Tracking {
	t.Helper()
	rec := e.claim(t, token, file)
	if rec.Code != http.StatusOK {
		t.Fatalf("ya pagué: %d %s", rec.Code, rec.Body.String())
	}
	var tr Tracking
	decode(t, rec, &tr)
	return tr
}

func (e *env) action(t *testing.T, storeID, orderID uuid.UUID, name string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return e.panelReq(t, storeID, http.MethodPost, "/orders/"+orderID.String()+"/"+name, body)
}

func (e *env) mustAction(t *testing.T, storeID, orderID uuid.UUID, name string, body any) BoardOrder {
	t.Helper()
	rec := e.action(t, storeID, orderID, name, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", name, rec.Code, rec.Body.String())
	}
	var bo BoardOrder
	decode(t, rec, &bo)
	return bo
}

func (b Board) find(id uuid.UUID) (BoardOrder, bool) {
	for _, o := range b.Orders {
		if o.ID == id {
			return o, true
		}
	}
	return BoardOrder{}, false
}

// events devuelve (from, to, reason) de los eventos del pedido, en orden.
func (e *env) events(t *testing.T, orderID uuid.UUID) [][3]string {
	t.Helper()
	rows, err := e.admin.Query(t.Context(),
		"SELECT coalesce(from_status::text, ''), to_status::text, reason FROM order_events WHERE order_id = $1 ORDER BY created_at, id", orderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][3]string
	for rows.Next() {
		var ev [3]string
		if err := rows.Scan(&ev[0], &ev[1], &ev[2]); err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
	return out
}

func (e *env) hasEvent(t *testing.T, orderID uuid.UUID, status Status, reason string) bool {
	t.Helper()
	for _, ev := range e.events(t, orderID) {
		if ev[0] == string(status) && ev[1] == string(status) && ev[2] == reason {
			return true
		}
	}
	return false
}

func TestCreateTransferOrder(t *testing.T) {
	e := newEnv(t)
	off := e.newPayStore(t, payOpts{transfer: false})
	wantError(t, e.post(t, uuid.NewString(), off.transferOrder()), http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE")

	f := e.newPayStore(t, payOpts{transfer: true})
	resp, _ := e.create(t, f.transferOrder())
	if resp.Status != StatusAwaitingPayment {
		t.Errorf("estado = %s", resp.Status)
	}
	tr := e.tracking(t, resp.TrackingToken)
	if tr.PaymentMethod != "transfer" || tr.Paid || tr.PaymentClaimed || tr.PaymentRejection != nil || tr.ProofsLeft != 3 {
		t.Errorf("seguimiento = %+v", tr)
	}
	if tr.Transfer == nil {
		t.Fatal("transfer = null")
	}
	if want := "Pedido " + strconv.Itoa(int(resp.Number)); tr.Transfer.Reference != want {
		t.Errorf("referencia = %q, want %q", tr.Transfer.Reference, want)
	}
	// Solo los activos y en su orden.
	if len(tr.Transfer.Methods) != 2 || tr.Transfer.Methods[0].Provider != "bancolombia" ||
		tr.Transfer.Methods[1].AccountNumber != "3001234567" || tr.Transfer.Methods[1].Note == "" {
		t.Errorf("medios = %+v", tr.Transfer.Methods)
	}
	if time.Until(tr.ExpiresAt) < 19*time.Minute {
		t.Errorf("vence en %v, want 20 min", time.Until(tr.ExpiresAt))
	}

	// En caja: sin datos de transferencia.
	cresp, _ := e.create(t, f.basicOrder())
	if tr := e.tracking(t, cresp.TrackingToken); tr.Transfer != nil || tr.PaymentMethod != "counter" {
		t.Errorf("pedido en caja: transfer = %+v", tr.Transfer)
	}

	// Solo transferencia: el pago en caja se rechaza.
	if _, err := e.admin.Exec(t.Context(), "UPDATE stores SET accepts_counter = false WHERE id = $1", f.id); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.post(t, uuid.NewString(), f.basicOrder()), http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE")
	e.create(t, f.transferOrder())
}

func TestPaymentClaim(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())

	// Sin captura.
	tr := e.mustClaim(t, resp.TrackingToken, nil)
	if !tr.PaymentClaimed || tr.Paid || tr.ProofsLeft != 3 || tr.Status != StatusAwaitingPayment {
		t.Errorf("tras ya pagué = %+v", tr)
	}
	if !e.hasEvent(t, id, StatusAwaitingPayment, ReasonPaymentClaimed) {
		t.Errorf("eventos = %v", e.events(t, id))
	}
	bo, ok := e.board(t, f.id).find(id)
	if !ok || !bo.PaymentClaimed || bo.PaymentMethod != "transfer" || len(bo.Proofs) != 0 {
		t.Errorf("tablero = %+v", bo)
	}

	if tr.ClaimsLeft != 2 {
		t.Errorf("claimsLeft = %d, want 2", tr.ClaimsLeft)
	}

	// Con captura: el 2.º y el 3.er "Ya pagué" (máximo 3, contracts.md §6.4).
	for i := range 2 {
		tr = e.mustClaim(t, resp.TrackingToken, testImage(t, uint64(100+i)))
		if tr.ProofsLeft != 2-i || tr.ClaimsLeft != 1-i {
			t.Errorf("proofsLeft = %d, claimsLeft = %d, want %d y %d", tr.ProofsLeft, tr.ClaimsLeft, 2-i, 1-i)
		}
	}
	// El 4.º no pasa, con o sin captura, y no deja nada.
	wantError(t, e.claim(t, resp.TrackingToken, testImage(t, 200)), http.StatusConflict, "CLAIM_LIMIT")
	wantError(t, e.claim(t, resp.TrackingToken, nil), http.StatusConflict, "CLAIM_LIMIT")
	if tr := e.tracking(t, resp.TrackingToken); tr.ClaimsLeft != 0 || tr.ProofsLeft != 1 {
		t.Errorf("tras el tope: claimsLeft = %d, proofsLeft = %d", tr.ClaimsLeft, tr.ProofsLeft)
	}

	// Tope de capturas: con 3 ya guardadas, otra responde PROOF_LIMIT.
	respP, idP := e.create(t, f.transferOrder())
	for range 3 {
		if _, err := e.admin.Exec(t.Context(), `INSERT INTO payment_proofs (store_id, order_id, image_key, sha256, dhash)
			VALUES ($1, $2, $3, '\x00'::bytea, 0)`,
			f.id, idP, "private/proofs/"+f.id.String()+"/"+uuid.NewString()+".jpg"); err != nil {
			t.Fatal(err)
		}
	}
	wantError(t, e.claim(t, respP.TrackingToken, testImage(t, 300)), http.StatusConflict, "PROOF_LIMIT")
	// Sin captura sigue funcionando aunque ya no quepan más.
	e.mustClaim(t, respP.TrackingToken, nil)

	bo, _ = e.board(t, f.id).find(id)
	if len(bo.Proofs) != 2 {
		t.Fatalf("comprobantes = %+v", bo.Proofs)
	}
	for i, p := range bo.Proofs {
		if p.Status != "pending" || p.DuplicateOfNumber != nil || p.DuplicateKind != nil {
			t.Errorf("comprobante %d = %+v", i, p)
		}
		if i > 0 && p.CreatedAt.After(bo.Proofs[i-1].CreatedAt) {
			t.Error("los comprobantes deben ir del más nuevo al más viejo")
		}
	}

	// Errores.
	resp2, _ := e.create(t, f.transferOrder())
	wantError(t, e.claim(t, resp2.TrackingToken, []byte("esto no es una imagen")), http.StatusUnprocessableEntity, "INVALID_IMAGE")
	wantError(t, e.claim(t, resp2.TrackingToken, bytes.Repeat([]byte{1}, media.MaxUploadBytes+1)), http.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE")
	if tr := e.tracking(t, resp2.TrackingToken); tr.PaymentClaimed || tr.ProofsLeft != 3 {
		t.Errorf("un comprobante inválido no reclama: %+v", tr)
	}

	cresp, _ := e.create(t, f.basicOrder())
	wantError(t, e.claim(t, cresp.TrackingToken, nil), http.StatusConflict, "NOT_TRANSFER")

	resp3, id3 := e.create(t, f.transferOrder())
	if rec := e.move(t, f.id, id3, "cancelled", ""); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	wantError(t, e.claim(t, resp3.TrackingToken, nil), http.StatusConflict, "ORDER_CLOSED")

	resp4, id4 := e.create(t, f.transferOrder())
	e.mustAction(t, f.id, id4, "confirm-payment", nil)
	wantError(t, e.claim(t, resp4.TrackingToken, nil), http.StatusConflict, "ALREADY_PAID")

	wantError(t, e.claim(t, tenant.NewToken(), nil), http.StatusNotFound, "ORDER_NOT_FOUND")
	wantError(t, e.claim(t, "no-es-token", nil), http.StatusNotFound, "ORDER_NOT_FOUND")

	// Vencido: sí se acepta (la caja puede confirmarlo como pago tardío).
	resp5, id5 := e.create(t, f.transferOrder())
	e.expireNow(t, id5)
	if tr := e.mustClaim(t, resp5.TrackingToken, nil); tr.Status != StatusExpired || !tr.PaymentClaimed {
		t.Errorf("vencido con ya pagué = %+v", tr)
	}
}

// expireNow vence el pedido con la tarea del sistema.
func (e *env) expireNow(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := ExpireDue(t.Context(), e.app, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
}

func TestPaymentClaimRateLimit(t *testing.T) {
	e := newEnv(t)
	e.svc.claimIPLimiter = newRateLimiter(claimIPLimit, time.Minute)
	e.svc.claimOrderLimiter = newRateLimiter(claimOrderLimit, time.Minute)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, _ := e.create(t, f.transferOrder())
	// Los intentos sobre el tope de "Ya pagué" (409 CLAIM_LIMIT) también cuentan.
	for i := range claimOrderLimit {
		if i < MaxClaimsPerOrder {
			e.mustClaim(t, resp.TrackingToken, nil)
		} else {
			wantError(t, e.claim(t, resp.TrackingToken, nil), http.StatusConflict, "CLAIM_LIMIT")
		}
	}
	wantError(t, e.claim(t, resp.TrackingToken, nil), http.StatusTooManyRequests, "RATE_LIMITED")

	// Por IP: 10 en total, repartidos entre pedidos.
	for range claimIPLimit - claimOrderLimit - 1 {
		r, _ := e.create(t, f.transferOrder())
		e.mustClaim(t, r.TrackingToken, nil)
	}
	r, _ := e.create(t, f.transferOrder())
	wantError(t, e.claim(t, r.TrackingToken, nil), http.StatusTooManyRequests, "RATE_LIMITED")
}

func TestClaimedOrderDoesNotExpire(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())
	e.mustClaim(t, resp.TrackingToken, nil)
	e.expireNow(t, id)
	if st, _ := e.orderStatus(t, id); st != StatusAwaitingPayment {
		t.Fatalf("estado = %s, want awaiting_payment (con ya pagué no vence)", st)
	}
	if _, ok := e.board(t, f.id).find(id); !ok {
		t.Error("el pedido con ya pagué y plazo vencido debe seguir en el tablero")
	}
	ok, err := PublicStreamAllowed(t.Context(), e.app, f.id, id)
	if err != nil || !ok {
		t.Errorf("stream = %v %v", ok, err)
	}

	// Cuenta en el tope de pendientes aunque pasó su plazo.
	e.svc.maxPendingPerPoint = 1
	wantError(t, e.post(t, uuid.NewString(), f.transferOrder()), http.StatusTooManyRequests, "TOO_MANY_PENDING")
	e.svc.maxPendingPerPoint = 10_000

	// Vencido y luego "Ya pagué": en el tablero (24 h) y con stream.
	resp2, id2 := e.create(t, f.transferOrder())
	e.expireNow(t, id2)
	if _, ok := e.board(t, f.id).find(id2); ok {
		t.Error("vencido sin ya pagué no va en el tablero")
	}
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET expires_at = now() - interval '5 hours' WHERE id = $1", id2); err != nil {
		t.Fatal(err)
	}
	if ok, _ := PublicStreamAllowed(t.Context(), e.app, f.id, id2); ok {
		t.Error("vencido hace horas sin ya pagué no se sigue")
	}
	e.mustClaim(t, resp2.TrackingToken, nil)
	if _, ok := e.board(t, f.id).find(id2); !ok {
		t.Error("vencido con ya pagué va en el tablero")
	}
	if ok, _ := PublicStreamAllowed(t.Context(), e.app, f.id, id2); !ok {
		t.Error("vencido con ya pagué se sigue")
	}
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET payment_claimed_at = now() - interval '25 hours' WHERE id = $1", id2); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.board(t, f.id).find(id2); ok {
		t.Error("vencido con ya pagué de hace más de 24 h ya no va en el tablero")
	}
	// Pago tardío.
	bo := e.mustAction(t, f.id, id2, "confirm-payment", nil)
	if bo.Status != StatusReceived || !bo.Paid || !bo.LatePayment || bo.PaymentClaimed {
		t.Errorf("pago tardío = %+v", bo)
	}
}

func TestRejectAndReclaim(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())

	wantError(t, e.action(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "x"}), http.StatusConflict, "NOTHING_TO_REJECT")
	e.mustClaim(t, resp.TrackingToken, testImage(t, 1))
	wantError(t, e.action(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "  "}), http.StatusUnprocessableEntity, "REASON_REQUIRED")
	wantError(t, e.action(t, f.id, id, "reject-payment", nil), http.StatusBadRequest, "INVALID_REQUEST")

	// Casi vencido: el rechazo le da 10 minutos más.
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET expires_at = now() + interval '1 minute' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	bo := e.mustAction(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "No aparece en Nequi"})
	if bo.PaymentClaimed || bo.Paid || bo.Status != StatusAwaitingPayment || len(bo.Proofs) != 1 || bo.Proofs[0].Status != "rejected" {
		t.Errorf("tras rechazar = %+v", bo)
	}
	if time.Until(bo.ExpiresAt) < 9*time.Minute {
		t.Errorf("vence en %v, want >= 10 min", time.Until(bo.ExpiresAt))
	}
	var rr string
	if err := e.admin.QueryRow(t.Context(), "SELECT reject_reason FROM payment_proofs WHERE order_id = $1", id).Scan(&rr); err != nil || rr != "No aparece en Nequi" {
		t.Errorf("motivo del comprobante = %q %v", rr, err)
	}
	tr := e.tracking(t, resp.TrackingToken)
	if tr.PaymentClaimed || tr.PaymentRejection == nil || tr.PaymentRejection.Reason != "No aparece en Nequi" || tr.ProofsLeft != 2 || tr.Transfer == nil {
		t.Errorf("seguimiento tras rechazar = %+v", tr)
	}
	if !e.hasEvent(t, id, StatusAwaitingPayment, ReasonPaymentRejected) {
		t.Errorf("eventos = %v", e.events(t, id))
	}
	wantError(t, e.action(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "otra vez"}), http.StatusConflict, "NOTHING_TO_REJECT")

	// Vuelve a reclamar: se limpia el rechazo.
	tr = e.mustClaim(t, resp.TrackingToken, testImage(t, 2))
	if !tr.PaymentClaimed || tr.PaymentRejection != nil || tr.ProofsLeft != 1 {
		t.Errorf("tras reclamar de nuevo = %+v", tr)
	}
	bo = e.mustAction(t, f.id, id, "confirm-payment", nil)
	if bo.Status != StatusReceived || !bo.Paid || bo.PaymentClaimed {
		t.Errorf("tras confirmar = %+v", bo)
	}
	statuses := map[string]int{}
	for _, p := range bo.Proofs {
		statuses[string(p.Status)]++
	}
	if statuses["accepted"] != 1 || statuses["rejected"] != 1 {
		t.Errorf("comprobantes = %+v", bo.Proofs)
	}
	var ref string
	if err := e.admin.QueryRow(t.Context(), "SELECT reference FROM payments WHERE order_id = $1 AND status = 'approved'", id).Scan(&ref); err != nil || ref != "transfer-"+id.String() {
		t.Errorf("pago = %q %v", ref, err)
	}
	if tr := e.tracking(t, resp.TrackingToken); !tr.Paid || tr.Transfer != nil || tr.PaymentRejection != nil {
		t.Errorf("seguimiento pagado = %+v", tr)
	}
	wantError(t, e.action(t, f.id, id, "confirm-payment", nil), http.StatusConflict, "ALREADY_PAID")
	wantError(t, e.action(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "x"}), http.StatusConflict, "NOTHING_TO_REJECT")
}

func TestConfirmPaymentFromEachState(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true, prepay: true})

	// awaiting_payment (caja, por el alias) y expired (transferencia).
	_, c := e.create(t, f.basicOrder())
	if bo := e.mustAction(t, f.id, c, "confirm-cash", nil); bo.Status != StatusReceived || !bo.Paid {
		t.Errorf("confirm-cash = %+v", bo)
	}
	_, x := e.create(t, f.transferOrder())
	e.expireNow(t, x)
	if bo := e.mustAction(t, f.id, x, "confirm-payment", nil); bo.Status != StatusReceived || !bo.LatePayment {
		t.Errorf("desde vencido = %+v", bo)
	}

	// received, preparing, ready, delivered sin pagar: registra sin cambiar el estado.
	path := []string{"", "preparing", "ready", "delivered"}
	for i, want := range []Status{StatusReceived, StatusPreparing, StatusReady, StatusDelivered} {
		_, id := e.create(t, f.transferOrder())
		if bo := e.mustAction(t, f.id, id, "accept-unpaid", nil); bo.Status != StatusReceived || bo.Paid {
			t.Fatalf("aceptar sin pago = %+v", bo)
		}
		for _, to := range path[1 : i+1] {
			if rec := e.move(t, f.id, id, to, ""); rec.Code != http.StatusOK {
				t.Fatalf("-> %s: %s", to, rec.Body.String())
			}
		}
		bo := e.mustAction(t, f.id, id, "confirm-payment", nil)
		if bo.Status != want || !bo.Paid || bo.LatePayment {
			t.Errorf("confirmar en %s = %+v", want, bo)
		}
		if !e.hasEvent(t, id, want, ReasonPaymentRecorded) {
			t.Errorf("%s: eventos = %v", want, e.events(t, id))
		}
	}

	// Cancelado: no se cobra desde la caja.
	_, z := e.create(t, f.transferOrder())
	if rec := e.move(t, f.id, z, "cancelled", ""); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	wantError(t, e.action(t, f.id, z, "confirm-payment", nil), http.StatusConflict, "INVALID_TRANSITION")
}

func TestAcceptUnpaid(t *testing.T) {
	e := newEnv(t)
	no := e.newPayStore(t, payOpts{transfer: true})
	_, id := e.create(t, no.transferOrder())
	wantError(t, e.action(t, no.id, id, "accept-unpaid", nil), http.StatusConflict, "PREPAY_REQUIRED")
	if st, _ := e.orderStatus(t, id); st != StatusAwaitingPayment {
		t.Errorf("estado = %s", st)
	}
	if e.board(t, no.id).PrepareBeforePayment {
		t.Error("prepareBeforePayment = true")
	}

	f := e.newPayStore(t, payOpts{transfer: true, prepay: true})
	if !e.board(t, f.id).PrepareBeforePayment {
		t.Error("prepareBeforePayment = false")
	}
	_, c := e.create(t, f.basicOrder())
	bo := e.mustAction(t, f.id, c, "accept-unpaid", nil)
	if bo.Status != StatusReceived || bo.Paid {
		t.Errorf("aceptar sin pago = %+v", bo)
	}
	wantError(t, e.action(t, f.id, c, "accept-unpaid", nil), http.StatusConflict, "INVALID_TRANSITION")
	var paidAt *time.Time
	if err := e.admin.QueryRow(t.Context(), "SELECT paid_at FROM orders WHERE id = $1", c).Scan(&paidAt); err != nil || paidAt != nil {
		t.Errorf("paid_at = %v %v", paidAt, err)
	}
}

func TestDeliveredUnpaid(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true, prepay: true})
	deliver := func(req CreateRequest) (CreateResponse, uuid.UUID) {
		t.Helper()
		resp, id := e.create(t, req)
		e.mustAction(t, f.id, id, "accept-unpaid", nil)
		for _, to := range []string{"preparing", "ready", "delivered"} {
			if rec := e.move(t, f.id, id, to, ""); rec.Code != http.StatusOK {
				t.Fatal(rec.Body.String())
			}
		}
		return resp, id
	}
	resp, id := deliver(f.transferOrder())
	// Entregado hace mucho y sin pagar: sigue en el tablero.
	if _, err := e.admin.Exec(t.Context(), "UPDATE order_events SET created_at = now() - interval '2 days' WHERE order_id = $1", id); err != nil {
		t.Fatal(err)
	}
	bo, ok := e.board(t, f.id).find(id)
	if !ok || bo.Paid || bo.Status != StatusDelivered {
		t.Errorf("entregado sin pagar en el tablero = %v %+v", ok, bo)
	}
	if ok, _ := PublicStreamAllowed(t.Context(), e.app, f.id, id); !ok {
		t.Error("entregado sin pagar se sigue")
	}
	// El cliente puede decir "Ya pagué" después de comer.
	if tr := e.mustClaim(t, resp.TrackingToken, nil); !tr.PaymentClaimed || tr.Transfer == nil {
		t.Errorf("seguimiento = %+v", tr)
	}

	// "No pagó": cancelar con motivo.
	_, id2 := deliver(f.basicOrder())
	wantError(t, e.move(t, f.id, id2, "cancelled", ""), http.StatusUnprocessableEntity, "REASON_REQUIRED")
	if rec := e.move(t, f.id, id2, "cancelled", "No pagó"); rec.Code != http.StatusOK {
		t.Fatalf("cancelar entregado sin pagar: %s", rec.Body.String())
	}
	if _, ok := e.board(t, f.id).find(id2); ok {
		t.Error("cancelado no va en el tablero")
	}

	// Pagado y viejo: sale del tablero y del stream.
	e.mustAction(t, f.id, id, "confirm-payment", nil)
	if _, ok := e.board(t, f.id).find(id); ok {
		t.Error("entregado y pagado hace días no va en el tablero")
	}
	if ok, _ := PublicStreamAllowed(t.Context(), e.app, f.id, id); ok {
		t.Error("entregado y pagado no se sigue")
	}
	wantError(t, e.move(t, f.id, id, "cancelled", "x"), http.StatusConflict, "INVALID_TRANSITION")
}

func TestDiscardPendingTransfer(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	_, plain := e.create(t, f.transferOrder())
	resp, claimed := e.create(t, f.transferOrder())
	e.mustClaim(t, resp.TrackingToken, nil)
	bo, _ := e.board(t, f.id).find(plain)
	rec := e.discard(t, f.id, bo.ServicePointID)
	var out DiscardPendingResponse
	decode(t, rec, &out)
	if out.Cancelled != 1 {
		t.Errorf("cancelados = %d, want 1", out.Cancelled)
	}
	if st, _ := e.orderStatus(t, plain); st != StatusCancelled {
		t.Errorf("sin ya pagué = %s", st)
	}
	if st, _ := e.orderStatus(t, claimed); st != StatusAwaitingPayment {
		t.Errorf("con ya pagué = %s", st)
	}
}

func TestProofImageAndIsolation(t *testing.T) {
	e := newEnv(t)
	a := e.newPayStore(t, payOpts{transfer: true, prepay: true})
	b := e.newPayStore(t, payOpts{transfer: true, prepay: true})
	resp, idA := e.create(t, a.transferOrder())
	e.mustClaim(t, resp.TrackingToken, testImage(t, 3))
	bo, _ := e.board(t, a.id).find(idA)
	proof := bo.Proofs[0].ID
	path := "/orders/" + idA.String() + "/proofs/" + proof.String()

	rec := e.panelReq(t, a.id, http.MethodGet, path, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		rec.Header().Get("Cache-Control") != "private, no-store" || rec.Body.Len() == 0 {
		t.Errorf("captura: %d %v", rec.Code, rec.Header())
	}
	if _, _, err := image.Decode(rec.Body); err != nil {
		t.Errorf("la captura no es una imagen: %v", err)
	}

	// B no ve, ni descarga, ni confirma, ni rechaza, ni acepta lo de A.
	wantError(t, e.panelReq(t, b.id, http.MethodGet, path, nil), http.StatusNotFound, "PROOF_NOT_FOUND")
	_, idB := e.create(t, b.transferOrder())
	wantError(t, e.panelReq(t, a.id, http.MethodGet, "/orders/"+idB.String()+"/proofs/"+proof.String(), nil), http.StatusNotFound, "PROOF_NOT_FOUND")
	wantError(t, e.panelReq(t, a.id, http.MethodGet, "/orders/"+idA.String()+"/proofs/no-uuid", nil), http.StatusNotFound, "PROOF_NOT_FOUND")
	if _, ok := e.board(t, b.id).find(idA); ok {
		t.Error("el tablero de B muestra un pedido de A")
	}
	wantError(t, e.action(t, b.id, idA, "confirm-payment", nil), http.StatusNotFound, "ORDER_NOT_FOUND")
	wantError(t, e.action(t, b.id, idA, "reject-payment", RejectPaymentRequest{Reason: "x"}), http.StatusNotFound, "ORDER_NOT_FOUND")
	wantError(t, e.action(t, b.id, idA, "accept-unpaid", nil), http.StatusNotFound, "ORDER_NOT_FOUND")
	if tr := e.tracking(t, resp.TrackingToken); !tr.PaymentClaimed || tr.Paid || tr.Status != StatusAwaitingPayment {
		t.Errorf("B cambió el pedido de A: %+v", tr)
	}
	// Los datos de transferencia del seguimiento son los del local del pedido.
	if _, err := e.admin.Exec(t.Context(), "UPDATE store_payment_methods SET holder_name = 'Local B' WHERE store_id = $1", b.id); err != nil {
		t.Fatal(err)
	}
	for _, m := range e.tracking(t, resp.TrackingToken).Transfer.Methods {
		if m.HolderName == "Local B" {
			t.Error("el seguimiento de A muestra cuentas de B")
		}
	}

	// Sin identidad: 401.
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	rec = httptest.NewRecorder()
	e.panel.ServeHTTP(rec, req)
	wantError(t, rec, http.StatusUnauthorized, "NO_STORE")
}

func TestProofRetention(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	respOld, idOld := e.create(t, f.transferOrder())
	respNew, idNew := e.create(t, f.transferOrder())
	e.mustClaim(t, respOld.TrackingToken, testImage(t, 10))
	e.mustClaim(t, respNew.TrackingToken, testImage(t, 11))
	key := func(id uuid.UUID) string {
		t.Helper()
		var k string
		if err := e.admin.QueryRow(t.Context(), "SELECT image_key FROM payment_proofs WHERE order_id = $1", id).Scan(&k); err != nil {
			t.Fatal(err)
		}
		return k
	}
	oldKey, newKey := key(idOld), key(idNew)
	if _, err := e.admin.Exec(t.Context(), "UPDATE payment_proofs SET created_at = now() - interval '31 days' WHERE order_id = $1", idOld); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	n, err := PurgeOldProofs(t.Context(), e.app, e.svc.proofs, log)
	if err != nil || n < 1 {
		t.Fatalf("purgar = %d %v", n, err)
	}
	var left int
	if err := e.admin.QueryRow(t.Context(), "SELECT count(*) FROM payment_proofs WHERE order_id = $1", idOld).Scan(&left); err != nil || left != 0 {
		t.Errorf("filas viejas = %d %v", left, err)
	}
	if _, err := e.svc.proofs.OpenProof(f.id, oldKey); !errors.Is(err, media.ErrProofNotFound) {
		t.Errorf("archivo viejo: err = %v, want ErrProofNotFound", err)
	}
	rc, err := e.svc.proofs.OpenProof(f.id, newKey)
	if err != nil {
		t.Fatalf("el comprobante reciente no debe borrarse: %v", err)
	}
	_ = rc.Close()
	if key(idNew) != newKey {
		t.Error("fila reciente cambiada")
	}
}

func TestPaymentEventsAndNotify(t *testing.T) {
	e := newEnv(t)
	f := e.newPayStore(t, payOpts{transfer: true})
	resp, id := e.create(t, f.transferOrder())

	conn, err := e.app.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), "LISTEN orders"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), "UNLISTEN orders") }()
	waitFor := func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		for {
			n, err := conn.Conn().WaitForNotification(ctx)
			if err != nil {
				t.Fatalf("no llegó el aviso: %v", err)
			}
			if bytes.Contains([]byte(n.Payload), []byte(id.String())) {
				return
			}
		}
	}

	e.mustClaim(t, resp.TrackingToken, nil)
	waitFor()
	e.mustAction(t, f.id, id, "reject-payment", RejectPaymentRequest{Reason: "No llegó"})
	waitFor()
	e.mustClaim(t, resp.TrackingToken, nil)
	waitFor()
	e.mustAction(t, f.id, id, "confirm-payment", nil)
	waitFor()

	got := e.events(t, id)
	want := [][3]string{
		{"", "awaiting_payment", ""},
		{"awaiting_payment", "awaiting_payment", ReasonPaymentClaimed},
		{"awaiting_payment", "awaiting_payment", ReasonPaymentRejected},
		{"awaiting_payment", "awaiting_payment", ReasonPaymentClaimed},
		{"awaiting_payment", "received", "Pago confirmado en caja"},
	}
	if len(got) != len(want) {
		t.Fatalf("eventos = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("evento %d = %v, want %v", i, got[i], want[i])
		}
	}
}

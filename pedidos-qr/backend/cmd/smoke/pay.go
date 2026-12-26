package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Pago por transferencia con comprobante (contracts.md §6). Corre en un local
// nuevo ("Smoke pagos") y usa el local B del principio para el aislamiento.

const (
	ownerPayOwner  = "pay-owner-backend"
	ownerPayOrders = "pay-orders-backend"
)

type payMethod struct {
	ID            string  `json:"id"`
	Provider      string  `json:"provider"`
	AccountType   string  `json:"accountType"`
	AccountNumber string  `json:"accountNumber"`
	HolderName    string  `json:"holderName"`
	QRImageKey    *string `json:"qrImageKey"`
	Note          string  `json:"note"`
	IsActive      bool    `json:"isActive"`
}

type payMethods struct {
	Methods   []payMethod `json:"methods"`
	UpdatedAt *string     `json:"updatedAt"`
}

type payStore struct {
	AcceptsCounter       bool `json:"acceptsCounter"`
	AcceptsTransfer      bool `json:"acceptsTransfer"`
	PrepareBeforePayment bool `json:"prepareBeforePayment"`
}

type payTracking struct {
	Number           int64  `json:"number"`
	Status           string `json:"status"`
	PaymentMethod    string `json:"paymentMethod"`
	Paid             bool   `json:"paid"`
	PaymentClaimed   bool   `json:"paymentClaimed"`
	PaymentRejection *struct {
		Reason string `json:"reason"`
		At     string `json:"at"`
	} `json:"paymentRejection"`
	ProofsLeft int `json:"proofsLeft"`
	Transfer   *struct {
		Reference string      `json:"reference"`
		Methods   []payMethod `json:"methods"`
	} `json:"transfer"`
}

type payProof struct {
	ID                string `json:"id"`
	Status            string `json:"status"`
	CreatedAt         string `json:"createdAt"`
	DuplicateOfNumber *int64 `json:"duplicateOfNumber"`
}

type payBoardOrder struct {
	ID             string     `json:"id"`
	Number         int64      `json:"number"`
	Status         string     `json:"status"`
	PaymentMethod  string     `json:"paymentMethod"`
	Paid           bool       `json:"paid"`
	PaymentClaimed bool       `json:"paymentClaimed"`
	Proofs         []payProof `json:"proofs"`
}

type payBoard struct {
	Orders               []payBoardOrder `json:"orders"`
	PrepareBeforePayment bool            `json:"prepareBeforePayment"`
}

// payOrder es un pedido del local de pagos.
type payOrder struct {
	orderCreated
	id string // id en el tablero
}

// payState guarda lo que los pasos de pago dejan para los siguientes.
type payState struct {
	slug   string
	token  string // QR del punto "Local"
	prodID string
	cash   *sseConn

	o1, o2, o3, o4, oc payOrder // transfer ×4 y uno en caja
	proofA, proofB     []byte   // dos capturas distintas
	proof1ID           string   // primera captura de o1
}

func (f *flow) paySteps() {
	p := &f.p
	p.proofA, p.proofB = makeProofJPEG(1), makeProofJPEG(2)
	defer func() {
		if p.cash != nil {
			p.cash.Close()
		}
	}()
	f.paySetup()
	f.payMethodsSteps()
	f.payStoreSteps()
	f.payOrderSteps()
	f.payClaimSteps()
	f.payProofSteps()
	f.payRejectSteps()
	f.payConfirmSteps()
	f.payPrepareSteps()
	f.payIsolationSteps()
	f.payErrorSteps()
}

// 17. Local nuevo para pagos, abierto y con un producto.
func (f *flow) paySetup() {
	p := &f.p
	f.r.step("17", "local de pagos: crear, abrir, categoría, producto, QR", ownerOwner, func() (string, error) {
		r := f.send(http.MethodPost, "/api/panel/stores", "", map[string]any{
			"name": "Smoke pagos " + time.Now().Format("15:04:05"), "businessType": "restaurant",
		})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		var s struct {
			Slug string `json:"slug"`
		}
		if err := r.decode(&s); err != nil || s.Slug == "" {
			return r.summary(), fmt.Errorf("respuesta sin slug")
		}
		if err := expect(f.send(http.MethodPatch, "/api/panel/store", s.Slug, map[string]any{"isOpen": true}), http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("abrir: %w", err)
		}
		r = f.send(http.MethodPost, "/api/panel/categories", s.Slug, map[string]any{"name": "Platos"})
		var c category
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", fmt.Errorf("categoría: %w", err)
		}
		_ = r.decode(&c)
		r = f.send(http.MethodPost, "/api/panel/products", s.Slug,
			map[string]any{"categoryId": c.ID, "name": "Almuerzo smoke", "priceCents": 4500000})
		var pr product
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", fmt.Errorf("producto: %w", err)
		}
		_ = r.decode(&pr)
		r = f.get("/api/panel/service-points", s.Slug)
		var pts struct {
			Points []point `json:"points"`
		}
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("puntos: %w", err)
		}
		_ = r.decode(&pts)
		for _, pt := range pts.Points {
			if pt.Label == "Local" {
				p.token = pt.QRToken
			}
		}
		if c.ID == "" || pr.ID == "" || p.token == "" {
			return r.summary(), fmt.Errorf("falta categoría, producto o QR")
		}
		p.slug, p.prodID = s.Slug, pr.ID
		return "slug " + p.slug, nil
	})
}

func (f *flow) needPay() error {
	if f.p.slug == "" {
		return skip("no hay local de pagos")
	}
	return nil
}

// 18. Medios de pago del local.
func (f *flow) payMethodsSteps() {
	p := &f.p
	f.r.step("18", "acceptsTransfer sin medios → 422 NO_PAYMENT_METHODS", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		return "", expect(f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"acceptsTransfer": true}),
			http.StatusUnprocessableEntity, "NO_PAYMENT_METHODS")
	})
	f.r.step("18a", "PUT /panel/payment-methods Bancolombia + Nequi (+ Nu inactivo)", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		r := f.send(http.MethodPut, "/api/panel/payment-methods", p.slug, map[string]any{"methods": []map[string]any{
			{"provider": "bancolombia", "accountType": "savings", "accountNumber": "123-456 7890", "holderName": "Smoke SAS",
				"qrImageKey": nil, "note": "Escribe tu número de pedido", "isActive": true},
			{"provider": "nequi", "accountType": "phone", "accountNumber": "+57 300 123 4567", "holderName": "Ana Smoke",
				"qrImageKey": nil, "note": "", "isActive": true},
			{"provider": "nu", "accountType": "key", "accountNumber": "smoke@llave", "holderName": "Ana Smoke",
				"qrImageKey": nil, "note": "", "isActive": false},
		}})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var put payMethods
		if err := r.decode(&put); err != nil {
			return r.summary(), err
		}
		g := f.get("/api/panel/payment-methods", p.slug)
		if err := expect(g, http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("GET: %w", err)
		}
		var got payMethods
		if err := g.decode(&got); err != nil {
			return g.summary(), err
		}
		var bad []string
		if len(got.Methods) != 3 {
			return g.summary(), fmt.Errorf("GET trae %d medios (esperaba 3)", len(got.Methods))
		}
		m0, m1, m2 := got.Methods[0], got.Methods[1], got.Methods[2]
		if m0.Provider != "bancolombia" || m0.AccountType != "savings" || m0.AccountNumber != "1234567890" || !m0.IsActive || m0.ID == "" {
			bad = append(bad, fmt.Sprintf("bancolombia: %+v", m0))
		}
		if m1.Provider != "nequi" || m1.AccountType != "phone" || m1.AccountNumber != "3001234567" || !m1.IsActive {
			bad = append(bad, fmt.Sprintf("nequi: %+v", m1))
		}
		if m2.Provider != "nu" || m2.IsActive {
			bad = append(bad, fmt.Sprintf("nu: %+v", m2))
		}
		if got.UpdatedAt == nil {
			bad = append(bad, "updatedAt null")
		}
		if len(put.Methods) != 3 {
			bad = append(bad, "el PUT no devuelve la lista")
		}
		if len(bad) > 0 {
			return g.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return "3 medios, números normalizados, updatedAt " + *got.UpdatedAt, nil
	})
	f.r.step("18b", "número inválido → 422 VALIDATION_ERROR {index, field}", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		r := f.send(http.MethodPut, "/api/panel/payment-methods", p.slug, map[string]any{"methods": []map[string]any{
			{"provider": "bancolombia", "accountType": "savings", "accountNumber": "1234567890", "holderName": "Smoke", "note": "", "isActive": true},
			{"provider": "nequi", "accountType": "phone", "accountNumber": "2001234567", "holderName": "Smoke", "note": "", "isActive": true},
		}})
		if err := expect(r, http.StatusUnprocessableEntity, "VALIDATION_ERROR"); err != nil {
			return "", err
		}
		d := r.errDetails()
		if fmt.Sprint(d["index"]) != "1" || d["field"] != "accountNumber" {
			return r.summary(), fmt.Errorf("details=%v (esperaba index 1, field accountNumber)", d)
		}
		return "index 1, accountNumber", nil
	})
	f.r.step("18c", "6 medios → 422", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		six := make([]map[string]any, 6)
		for i := range six {
			six[i] = map[string]any{"provider": "bancolombia", "accountType": "savings",
				"accountNumber": fmt.Sprintf("10000000%d", i), "holderName": "Smoke", "note": "", "isActive": true}
		}
		r := f.send(http.MethodPut, "/api/panel/payment-methods", p.slug, map[string]any{"methods": six})
		if err := expect(r, http.StatusUnprocessableEntity, ""); err != nil {
			return "", err
		}
		g := f.get("/api/panel/payment-methods", p.slug)
		var got payMethods
		_ = g.decode(&got)
		if len(got.Methods) != 3 {
			return g.summary(), fmt.Errorf("el PUT rechazado cambió la lista (%d medios)", len(got.Methods))
		}
		return "HTTP 422 " + r.errCode() + ", lista intacta", nil
	})
}

// 19. Interruptores del local y catálogo público.
func (f *flow) payStoreSteps() {
	p := &f.p
	f.r.step("19", "pedido transfer con acceptsTransfer apagado → 422 PAYMENT_METHOD_UNAVAILABLE", ownerPayOrders, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		return "", expect(f.postOrder(uuid.NewString(), f.payOrderBody("transfer")), http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE")
	})
	f.r.step("19a", "PATCH /panel/store {acceptsTransfer:true}", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		r := f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"acceptsTransfer": true})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var s payStore
		_ = r.decode(&s)
		if !s.AcceptsTransfer || !s.AcceptsCounter || s.PrepareBeforePayment {
			return r.summary(), fmt.Errorf("store=%+v", s)
		}
		return "acceptsTransfer=true", nil
	})
	f.r.step("19b", "GET /public/catalog: acceptsTransfer=true y sin datos de cuentas", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		r := f.get("/api/public/catalog/"+p.token, "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Store payStore `json:"store"`
		}
		_ = r.decode(&out)
		if !out.Store.AcceptsTransfer || !out.Store.AcceptsCounter {
			return r.summary(), fmt.Errorf("store=%+v", out.Store)
		}
		if bytes.Contains(r.Body, []byte("1234567890")) || bytes.Contains(r.Body, []byte("3001234567")) {
			return "", fmt.Errorf("el catálogo público trae números de cuenta")
		}
		return "ok", nil
	})
	f.r.step("19c", "dejar el local sin forma de cobrar → 422 NO_PAYMENT_OPTION", ownerPayOwner, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		if err := expect(f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"acceptsCounter": false}), http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("apagar caja: %w", err)
		}
		defer func() {
			_ = f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"acceptsCounter": true})
		}()
		var bad []string
		r := f.send(http.MethodPut, "/api/panel/payment-methods", p.slug, map[string]any{"methods": []any{}})
		if err := expect(r, http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION"); err != nil {
			bad = append(bad, "PUT []: "+err.Error())
		}
		r = f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"acceptsTransfer": false})
		if err := expect(r, http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION"); err != nil {
			bad = append(bad, "PATCH acceptsTransfer=false: "+err.Error())
		}
		var got payMethods
		_ = f.get("/api/panel/payment-methods", p.slug).decode(&got)
		if len(got.Methods) != 3 {
			bad = append(bad, fmt.Sprintf("tras el rechazo quedan %d medios", len(got.Methods)))
		}
		r = f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"acceptsCounter": true})
		if err := expect(r, http.StatusOK, ""); err != nil {
			bad = append(bad, "reactivar caja: "+err.Error())
		}
		if len(bad) > 0 {
			return "", fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return "PUT [] y PATCH rechazados, medios intactos", nil
	})
}

// 20. Pedido por transferencia y su seguimiento.
func (f *flow) payOrderSteps() {
	p := &f.p
	f.r.step("20", "SSE de caja del local de pagos → resync", ownerRealtime, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		s, r := f.c.openSSE(f.ctx, "/api/panel/orders/stream", p.slug)
		if s == nil {
			return "", fmt.Errorf("no abrió: %s", r.summary())
		}
		p.cash = s
		if _, ok := s.waitFor(sseBudget, "resync"); !ok {
			return "", fmt.Errorf("no llegó resync (%s)", s.state())
		}
		return "ok", nil
	})
	f.r.step("20a", "POST /public/orders transfer → Tracking con referencia y medios activos", ownerPayOrders, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		o, err := f.newPayOrder("transfer")
		if err != nil {
			return "", err
		}
		p.o1 = o
		t, r, err := f.payTrack(o.TrackingToken)
		if err != nil {
			return "", err
		}
		var bad []string
		if t.PaymentMethod != "transfer" || t.Paid || t.PaymentClaimed || t.PaymentRejection != nil || t.ProofsLeft != 3 {
			bad = append(bad, fmt.Sprintf("method=%s paid=%v claimed=%v proofsLeft=%d", t.PaymentMethod, t.Paid, t.PaymentClaimed, t.ProofsLeft))
		}
		if t.Transfer == nil {
			bad = append(bad, "transfer=null")
		} else {
			if want := fmt.Sprintf("Pedido %d", o.Number); t.Transfer.Reference != want {
				bad = append(bad, fmt.Sprintf("reference=%q (esperaba %q)", t.Transfer.Reference, want))
			}
			ms := t.Transfer.Methods
			if len(ms) != 2 || ms[0].Provider != "bancolombia" || ms[1].Provider != "nequi" ||
				ms[0].AccountNumber != "1234567890" || ms[1].AccountNumber != "3001234567" || ms[0].HolderName != "Smoke SAS" {
				bad = append(bad, fmt.Sprintf("methods=%+v (esperaba bancolombia y nequi, sin el inactivo)", ms))
			}
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return fmt.Sprintf("#%d, %q, 2 medios", o.Number, t.Transfer.Reference), nil
	})
}

// 21. "Ya pagué" sin captura.
func (f *flow) payClaimSteps() {
	p := &f.p
	var claimAt time.Time
	f.r.step("21", "\"Ya pagué\" sin captura → paymentClaimed", ownerPayOrders, func() (string, error) {
		if p.o1.TrackingToken == "" {
			return "", skip("no hay pedido transfer")
		}
		if p.cash != nil {
			p.cash.drain()
		}
		claimAt = time.Now()
		r := f.claim(p.o1.TrackingToken, nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var t payTracking
		if err := r.decode(&t); err != nil {
			return r.summary(), err
		}
		if !t.PaymentClaimed || t.Paid || t.Status != "awaiting_payment" || t.ProofsLeft != 3 {
			return r.summary(), fmt.Errorf("claimed=%v paid=%v status=%s proofsLeft=%d", t.PaymentClaimed, t.Paid, t.Status, t.ProofsLeft)
		}
		return "claimed, sigue awaiting_payment", nil
	})
	f.r.step("21a", "tablero: paymentClaimed, transfer, sin comprobantes", ownerPayOrders, func() (string, error) {
		if p.o1.TrackingToken == "" {
			return "", skip("no hay pedido transfer")
		}
		o, _, r, err := f.payBoardNumber(p.slug, p.o1.Number)
		if err != nil {
			return "", err
		}
		if o == nil {
			return r.summary(), fmt.Errorf("#%d no está en el tablero", p.o1.Number)
		}
		p.o1.id = o.ID
		if !o.PaymentClaimed || o.PaymentMethod != "transfer" || o.Paid || len(o.Proofs) != 0 {
			return r.summary(), fmt.Errorf("%+v", *o)
		}
		return "ok", nil
	})
	f.r.step("21b", "SSE de caja recibe `order` tras \"Ya pagué\"", ownerPayOrders, func() (string, error) {
		if p.cash == nil || claimAt.IsZero() {
			return "", skip("no hay SSE de caja o reclamo")
		}
		ev, ok := p.cash.waitFor(max(time.Until(claimAt.Add(5*time.Second)), 100*time.Millisecond), "order")
		if !ok {
			return "", fmt.Errorf("no llegó evento order (%s)", p.cash.state())
		}
		d := ev.At.Sub(claimAt)
		if d > sseBudget {
			return "", fmt.Errorf("tardó %d ms", d.Milliseconds())
		}
		return fmt.Sprintf("%d ms", d.Milliseconds()), nil
	})
}

// 22. Comprobantes: subir, ver y detectar duplicados.
func (f *flow) payProofSteps() {
	p := &f.p
	f.r.step("22", "\"Ya pagué\" con captura JPEG → proofs[]", ownerPayOrders, func() (string, error) {
		if p.o1.id == "" {
			return "", skip("no hay pedido transfer en caja")
		}
		r := f.claim(p.o1.TrackingToken, p.proofA)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var t payTracking
		_ = r.decode(&t)
		if !t.PaymentClaimed || t.ProofsLeft != 2 {
			return r.summary(), fmt.Errorf("claimed=%v proofsLeft=%d (esperaba 2)", t.PaymentClaimed, t.ProofsLeft)
		}
		o, _, br, err := f.payBoardNumber(p.slug, p.o1.Number)
		if err != nil {
			return "", err
		}
		if o == nil || len(o.Proofs) != 1 || o.Proofs[0].Status != "pending" || o.Proofs[0].ID == "" {
			return br.summary(), fmt.Errorf("esperaba 1 comprobante pending")
		}
		if o.Proofs[0].DuplicateOfNumber != nil {
			return br.summary(), fmt.Errorf("duplicateOfNumber=%d sin otro pedido con esa captura", *o.Proofs[0].DuplicateOfNumber)
		}
		p.proof1ID = o.Proofs[0].ID
		return fmt.Sprintf("%d bytes, proofsLeft 2", len(p.proofA)), nil
	})
	f.r.step("22a", "GET /panel/orders/{id}/proofs/{proofId} → image/jpeg, no-store", ownerPayOrders, func() (string, error) {
		if p.proof1ID == "" {
			return "", skip("no hay comprobante")
		}
		r := f.get("/api/panel/orders/"+p.o1.id+"/proofs/"+p.proof1ID, p.slug)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var bad []string
		if ct := r.Header.Get("Content-Type"); ct != "image/jpeg" {
			bad = append(bad, "Content-Type="+ct)
		}
		if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") || !strings.Contains(cc, "private") {
			bad = append(bad, "Cache-Control="+cc)
		}
		img, err := jpeg.Decode(bytes.NewReader(r.Body))
		if err != nil {
			bad = append(bad, "no es JPEG válido")
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		b := img.Bounds()
		return fmt.Sprintf("%dx%d, %d bytes", b.Dx(), b.Dy(), len(r.Body)), nil
	})
	f.r.step("22b", "misma captura en otro pedido → duplicateOfNumber", ownerPayOrders, func() (string, error) {
		if p.proof1ID == "" {
			return "", skip("no hay comprobante")
		}
		o, err := f.newPayOrder("transfer")
		if err != nil {
			return "", err
		}
		p.o2 = o
		if err := expect(f.claim(o.TrackingToken, p.proofA), http.StatusOK, ""); err != nil {
			return "", err
		}
		b, _, r, err := f.payBoardNumber(p.slug, o.Number)
		if err != nil {
			return "", err
		}
		if b == nil || len(b.Proofs) != 1 {
			return r.summary(), fmt.Errorf("#%d sin su comprobante en el tablero", o.Number)
		}
		p.o2.id = b.ID
		d := b.Proofs[0].DuplicateOfNumber
		if d == nil || *d != p.o1.Number {
			return r.summary(), fmt.Errorf("duplicateOfNumber=%v (esperaba %d)", d, p.o1.Number)
		}
		return fmt.Sprintf("#%d → duplicado de #%d", o.Number, *d), nil
	})
	f.r.step("22c", "captura distinta en otro pedido → duplicateOfNumber null", ownerPayOrders, func() (string, error) {
		if p.proof1ID == "" {
			return "", skip("no hay comprobante")
		}
		o, err := f.newPayOrder("transfer")
		if err != nil {
			return "", err
		}
		p.o3 = o
		if err := expect(f.claim(o.TrackingToken, p.proofB), http.StatusOK, ""); err != nil {
			return "", err
		}
		b, _, r, err := f.payBoardNumber(p.slug, o.Number)
		if err != nil {
			return "", err
		}
		if b == nil || len(b.Proofs) != 1 {
			return r.summary(), fmt.Errorf("#%d sin su comprobante en el tablero", o.Number)
		}
		p.o3.id = b.ID
		if d := b.Proofs[0].DuplicateOfNumber; d != nil {
			return r.summary(), fmt.Errorf("falso duplicado de #%d", *d)
		}
		return "sin duplicado", nil
	})
}

// 23. Archivo inválido, "No llegó" y volver a reclamar.
func (f *flow) payRejectSteps() {
	p := &f.p
	const motivo = "No aparece en Bancolombia"
	f.r.step("23", "\"Ya pagué\" con un archivo que no es imagen → 422 INVALID_IMAGE", ownerPayOrders, func() (string, error) {
		if p.o3.TrackingToken == "" {
			return "", skip("no hay pedido")
		}
		r := f.claim(p.o3.TrackingToken, []byte("esto no es una imagen, solo texto"))
		if err := expect(r, http.StatusUnprocessableEntity, "INVALID_IMAGE"); err != nil {
			return "", err
		}
		t, _, err := f.payTrack(p.o3.TrackingToken)
		if err == nil && t.ProofsLeft != 2 {
			return "", fmt.Errorf("el archivo inválido gastó un cupo (proofsLeft=%d)", t.ProofsLeft)
		}
		return "ok, cupo intacto", nil
	})
	f.r.step("23a", "reject-payment sin motivo → 422 REASON_REQUIRED", ownerPayOrders, func() (string, error) {
		if p.o1.id == "" {
			return "", skip("no hay pedido en caja")
		}
		return "", expect(f.send(http.MethodPost, "/api/panel/orders/"+p.o1.id+"/reject-payment", p.slug, map[string]any{"reason": "  "}),
			http.StatusUnprocessableEntity, "REASON_REQUIRED")
	})
	f.r.step("23b", "reject-payment con motivo → paymentRejection en el seguimiento", ownerPayOrders, func() (string, error) {
		if p.o1.id == "" {
			return "", skip("no hay pedido en caja")
		}
		r := f.send(http.MethodPost, "/api/panel/orders/"+p.o1.id+"/reject-payment", p.slug, map[string]any{"reason": motivo})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var o payBoardOrder
		_ = r.decode(&o)
		var bad []string
		if o.PaymentClaimed || o.Paid || o.Status != "awaiting_payment" {
			bad = append(bad, fmt.Sprintf("caja: claimed=%v paid=%v status=%s", o.PaymentClaimed, o.Paid, o.Status))
		}
		if len(o.Proofs) != 1 || o.Proofs[0].Status != "rejected" {
			bad = append(bad, fmt.Sprintf("comprobantes=%+v (esperaba 1 rejected)", o.Proofs))
		}
		t, tr, err := f.payTrack(p.o1.TrackingToken)
		if err != nil {
			return "", err
		}
		if t.PaymentRejection == nil || t.PaymentRejection.Reason != motivo || t.PaymentRejection.At == "" || t.PaymentClaimed {
			bad = append(bad, "seguimiento: "+tr.summary())
		}
		if t.Transfer == nil {
			bad = append(bad, "seguimiento sin datos de transferencia")
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return "rechazado: " + motivo, nil
	})
	f.r.step("23c", "volver a reclamar (con captura) limpia el rechazo", ownerPayOrders, func() (string, error) {
		if p.o1.id == "" {
			return "", skip("no hay pedido en caja")
		}
		r := f.claim(p.o1.TrackingToken, p.proofA)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var t payTracking
		_ = r.decode(&t)
		if !t.PaymentClaimed || t.PaymentRejection != nil || t.ProofsLeft != 1 {
			return r.summary(), fmt.Errorf("claimed=%v rejection=%v proofsLeft=%d", t.PaymentClaimed, t.PaymentRejection, t.ProofsLeft)
		}
		return "claimed, sin rechazo, proofsLeft 1", nil
	})
}

// 24. Confirmar el pago y llevar el pedido hasta entregado.
func (f *flow) payConfirmSteps() {
	p := &f.p
	ok := f.r.step("24", "confirm-payment → received, paid, comprobante accepted", ownerPayOrders, func() (string, error) {
		if p.o1.id == "" {
			return "", skip("no hay pedido en caja")
		}
		r := f.send(http.MethodPost, "/api/panel/orders/"+p.o1.id+"/confirm-payment", p.slug, nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var o payBoardOrder
		_ = r.decode(&o)
		var bad []string
		if o.Status != "received" || !o.Paid || o.PaymentClaimed {
			bad = append(bad, fmt.Sprintf("status=%s paid=%v claimed=%v", o.Status, o.Paid, o.PaymentClaimed))
		}
		st := map[string]int{}
		for _, pr := range o.Proofs {
			st[pr.Status]++
		}
		if st["accepted"] != 1 || st["rejected"] != 1 || st["pending"] != 0 {
			bad = append(bad, fmt.Sprintf("comprobantes %v (esperaba 1 accepted y 1 rejected)", st))
		}
		t, _, err := f.payTrack(p.o1.TrackingToken)
		if err != nil {
			return "", err
		}
		if !t.Paid || t.Transfer != nil || t.PaymentClaimed || t.PaymentRejection != nil {
			bad = append(bad, fmt.Sprintf("seguimiento: paid=%v transfer!=nil:%v claimed=%v", t.Paid, t.Transfer != nil, t.PaymentClaimed))
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return "pagado", nil
	})
	f.r.step("24a", "transfer pagado: preparing → ready → delivered", ownerPayOrders, func() (string, error) {
		if !ok {
			return "", skip("no se confirmó el pago")
		}
		if err := f.advance(p.slug, p.o1.id, "preparing", "ready", "delivered"); err != nil {
			return "", err
		}
		t, _, err := f.payTrack(p.o1.TrackingToken)
		if err != nil || t.Status != "delivered" || !t.Paid {
			return "", fmt.Errorf("seguimiento: status=%s paid=%v err=%w", t.Status, t.Paid, err)
		}
		return "entregado", nil
	})
}

// 25. Preparar antes de confirmar el pago.
func (f *flow) payPrepareSteps() {
	p := &f.p
	f.r.step("25", "accept-unpaid sin la opción → 409 PREPAY_REQUIRED", ownerPayOrders, func() (string, error) {
		if p.o2.id == "" {
			return "", skip("no hay pedido pendiente")
		}
		return "", expect(f.send(http.MethodPost, "/api/panel/orders/"+p.o2.id+"/accept-unpaid", p.slug, nil),
			http.StatusConflict, "PREPAY_REQUIRED")
	})
	ok := f.r.step("25a", "prepareBeforePayment + accept-unpaid → received sin pagar", ownerPayOrders, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		r := f.send(http.MethodPatch, "/api/panel/store", p.slug, map[string]any{"prepareBeforePayment": true})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("PATCH: %w", err)
		}
		var s payStore
		_ = r.decode(&s)
		if !s.PrepareBeforePayment {
			return r.summary(), fmt.Errorf("prepareBeforePayment sigue false")
		}
		o, err := f.newPayOrder("transfer")
		if err != nil {
			return "", err
		}
		p.o4 = o
		b, brd, br, err := f.payBoardNumber(p.slug, o.Number)
		if err != nil {
			return "", err
		}
		if b == nil {
			return br.summary(), fmt.Errorf("#%d no está en caja", o.Number)
		}
		if !brd.PrepareBeforePayment {
			return br.summary(), fmt.Errorf("el tablero dice prepareBeforePayment=false")
		}
		p.o4.id = b.ID
		r = f.send(http.MethodPost, "/api/panel/orders/"+b.ID+"/accept-unpaid", p.slug, nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var bo payBoardOrder
		_ = r.decode(&bo)
		if bo.Status != "received" || bo.Paid {
			return r.summary(), fmt.Errorf("status=%s paid=%v", bo.Status, bo.Paid)
		}
		t, _, err := f.payTrack(o.TrackingToken)
		if err != nil {
			return "", err
		}
		if t.Status != "received" || t.Paid || t.Transfer == nil {
			return "", fmt.Errorf("seguimiento: status=%s paid=%v transfer!=nil:%v", t.Status, t.Paid, t.Transfer != nil)
		}
		return fmt.Sprintf("#%d received, sin pagar, con datos de transferencia", o.Number), nil
	})
	ok = f.r.step("25b", "entregado sin pagar: sigue en el tablero y el stream responde 200", ownerPayOrders, func() (string, error) {
		if !ok {
			return "", skip("no hay pedido aceptado sin pago")
		}
		if err := f.advance(p.slug, p.o4.id, "preparing", "ready", "delivered"); err != nil {
			return "", err
		}
		b, _, br, err := f.payBoardNumber(p.slug, p.o4.Number)
		if err != nil {
			return "", err
		}
		if b == nil || b.Status != "delivered" || b.Paid {
			return br.summary(), fmt.Errorf("el entregado sin pagar no está en el tablero")
		}
		s, r := f.c.openSSE(f.ctx, "/api/public/orders/"+p.o4.TrackingToken+"/stream", "")
		if s == nil {
			return "", fmt.Errorf("stream: %s", r.summary())
		}
		s.Close()
		return "en tablero, stream 200", nil
	})
	f.r.step("25c", "confirm-payment después de entregar → paid, sigue delivered", ownerPayOrders, func() (string, error) {
		if !ok {
			return "", skip("no hay entregado sin pagar")
		}
		r := f.send(http.MethodPost, "/api/panel/orders/"+p.o4.id+"/confirm-payment", p.slug, nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var o payBoardOrder
		_ = r.decode(&o)
		if o.Status != "delivered" || !o.Paid {
			return r.summary(), fmt.Errorf("status=%s paid=%v", o.Status, o.Paid)
		}
		t, _, err := f.payTrack(p.o4.TrackingToken)
		if err != nil || !t.Paid || t.Transfer != nil {
			return "", fmt.Errorf("seguimiento: paid=%v err=%w", t.Paid, err)
		}
		_, sr := f.c.openSSE(f.ctx, "/api/public/orders/"+p.o4.TrackingToken+"/stream", "")
		if sr.Status != http.StatusNotFound {
			return sr.summary(), fmt.Errorf("stream de un entregado pagado: esperaba 404")
		}
		return "pagado; stream ya responde 404", nil
	})
}

// 26. Aislamiento: el local B no ve ni confirma lo del local de pagos.
func (f *flow) payIsolationSteps() {
	p := &f.p
	f.r.step("26", "aislamiento: B no ve la captura ni confirma el pago", ownerPayOrders, func() (string, error) {
		if f.slugB == "" || p.proof1ID == "" || p.o2.id == "" {
			return "", skip("no hay local B, comprobante o pedido pendiente")
		}
		var leaks []string
		r := f.get("/api/panel/orders/"+p.o1.id+"/proofs/"+p.proof1ID, f.slugB)
		if err := expect(r, http.StatusNotFound, "PROOF_NOT_FOUND"); err != nil {
			leaks = append(leaks, "captura: "+err.Error())
		}
		for _, a := range []struct {
			path string
			body any
		}{
			{"/confirm-payment", nil},
			{"/reject-payment", map[string]any{"reason": "x"}},
			{"/accept-unpaid", nil},
		} {
			r := f.send(http.MethodPost, "/api/panel/orders/"+p.o2.id+a.path, f.slugB, a.body)
			if r.Err != nil || r.Status < 400 {
				leaks = append(leaks, a.path+" → "+r.summary())
			}
		}
		t, _, err := f.payTrack(p.o2.TrackingToken)
		if err != nil || t.Paid || !t.PaymentClaimed || t.Status != "awaiting_payment" {
			leaks = append(leaks, fmt.Sprintf("el pedido de A cambió: status=%s paid=%v claimed=%v", t.Status, t.Paid, t.PaymentClaimed))
		}
		if len(leaks) > 0 {
			return "", fmt.Errorf("%s", strings.Join(leaks, "; "))
		}
		return "captura 404, 3 acciones rechazadas, pedido intacto", nil
	})
}

// 27. Errores de "Ya pagué" y de caja.
func (f *flow) payErrorSteps() {
	p := &f.p
	f.r.step("27", "\"Ya pagué\" sobre un pedido en caja → 409 NOT_TRANSFER", ownerPayOrders, func() (string, error) {
		if err := f.needPay(); err != nil {
			return "", err
		}
		o, err := f.newPayOrder("counter")
		if err != nil {
			return "", err
		}
		p.oc = o
		return "", expect(f.claim(o.TrackingToken, nil), http.StatusConflict, "NOT_TRANSFER")
	})
	f.r.step("27a", "\"Ya pagué\" sobre uno pagado → 409 ALREADY_PAID", ownerPayOrders, func() (string, error) {
		if p.o1.TrackingToken == "" {
			return "", skip("no hay pedido pagado")
		}
		return "", expect(f.claim(p.o1.TrackingToken, nil), http.StatusConflict, "ALREADY_PAID")
	})
	f.r.step("27b", "confirm-payment otra vez → 409 ALREADY_PAID", ownerPayOrders, func() (string, error) {
		if p.o1.id == "" {
			return "", skip("no hay pedido pagado")
		}
		return "", expect(f.send(http.MethodPost, "/api/panel/orders/"+p.o1.id+"/confirm-payment", p.slug, nil), http.StatusConflict, "ALREADY_PAID")
	})
	f.r.step("27c", "reject-payment sin \"Ya pagué\" → 409 NOTHING_TO_REJECT", ownerPayOrders, func() (string, error) {
		if p.oc.TrackingToken == "" {
			return "", skip("no hay pedido en caja")
		}
		b, _, r, err := f.payBoardNumber(p.slug, p.oc.Number)
		if err != nil {
			return "", err
		}
		if b == nil {
			return r.summary(), fmt.Errorf("#%d no está en caja", p.oc.Number)
		}
		return "", expect(f.send(http.MethodPost, "/api/panel/orders/"+b.ID+"/reject-payment", p.slug, map[string]any{"reason": "x"}),
			http.StatusConflict, "NOTHING_TO_REJECT")
	})
}

// --- ayudantes ---

func (f *flow) payOrderBody(method string) map[string]any {
	return map[string]any{
		"qrToken":       f.p.token,
		"customerName":  "Smoke pagos",
		"paymentMethod": method,
		"tip":           map[string]any{"kind": "none"},
		"notes":         "",
		"items":         []map[string]any{{"productId": f.p.prodID, "modifierIds": []string{}, "quantity": 1}},
	}
}

func (f *flow) newPayOrder(method string) (payOrder, error) {
	r := f.postOrder(uuid.NewString(), f.payOrderBody(method))
	if err := expect(r, http.StatusCreated, ""); err != nil {
		return payOrder{}, fmt.Errorf("crear pedido %s: %w", method, err)
	}
	var o payOrder
	if err := r.decode(&o.orderCreated); err != nil || o.TrackingToken == "" {
		return o, fmt.Errorf("respuesta incompleta: %s", r.summary())
	}
	return o, nil
}

// claim es "Ya pagué": sin cuerpo si file es nil, multipart si no. Si salta
// el límite por minuto (corridas seguidas), espera y reintenta una vez.
func (f *flow) claim(token string, file []byte) resp {
	do := func() resp {
		var body any
		if file != nil {
			mb, err := fileBody("file", "captura.jpg", file)
			if err != nil {
				return resp{Err: err}
			}
			body = mb
		}
		return f.send(http.MethodPost, "/api/public/orders/"+token+"/payment-claim", "", body)
	}
	r := do()
	if r.Status == http.StatusTooManyRequests {
		fmt.Println("  … RATE_LIMITED en \"Ya pagué\": espero 61 s y reintento")
		select {
		case <-time.After(61 * time.Second):
		case <-f.ctx.Done():
			return r
		}
		r = do()
	}
	return r
}

func (f *flow) payTrack(token string) (payTracking, resp, error) {
	var t payTracking
	r := f.get("/api/public/orders/"+token, "")
	if err := expect(r, http.StatusOK, ""); err != nil {
		return t, r, fmt.Errorf("seguimiento: %w", err)
	}
	return t, r, r.decode(&t)
}

func (f *flow) payBoardNumber(slug string, number int64) (*payBoardOrder, payBoard, resp, error) {
	var b payBoard
	r := f.get("/api/panel/orders", slug)
	if err := expect(r, http.StatusOK, ""); err != nil {
		return nil, b, r, fmt.Errorf("tablero: %w", err)
	}
	if err := r.decode(&b); err != nil {
		return nil, b, r, err
	}
	for i := range b.Orders {
		if b.Orders[i].Number == number {
			return &b.Orders[i], b, r, nil
		}
	}
	return nil, b, r, nil
}

// advance aplica transiciones en orden y revisa cada estado.
func (f *flow) advance(slug, id string, states ...string) error {
	if id == "" {
		return skip("no hay pedido")
	}
	for _, to := range states {
		r := f.send(http.MethodPost, "/api/panel/orders/"+id+"/transition", slug, map[string]any{"to": to})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return fmt.Errorf("→ %s: %w", to, err)
		}
		var o payBoardOrder
		_ = r.decode(&o)
		if o.Status != to {
			return fmt.Errorf("→ %s: quedó en %s", to, o.Status)
		}
	}
	return nil
}

// makeProofJPEG genera una "captura" de 360×320: una cuadrícula de 9×8
// bloques con brillos pseudoaleatorios (según seed) y algo de detalle, para
// que la huella visual (dHash 8×8) no sea trivial y dos seeds den huellas
// muy distintas.
func makeProofJPEG(seed uint32) []byte {
	const w, h, bw, bh = 360, 320, 40, 40
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	x := seed*2654435761 + 12345
	lum := make([]uint8, 9*8)
	for i := range lum {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		lum[i] = uint8(x >> 24) //nolint:gosec // se queda con 8 bits a propósito
	}
	for py := range h {
		for px := range w {
			v := int(lum[(py/bh)*9+px/bw]) + (px+py)%7 - 3
			v = min(max(v, 0), 255)
			c := uint8(v) //nolint:gosec // acotado a 0..255
			img.Set(px, py, color.RGBA{R: c, G: c / 2, B: 255 - c, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	return buf.Bytes()
}

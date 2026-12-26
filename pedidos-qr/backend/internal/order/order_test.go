package order

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// fixture es un local de prueba con su catálogo.
type fixture struct {
	id        uuid.UUID
	qrToken   string
	pizza     uuid.UUID // 2.800.000, tarifa del local (8 %)
	normal    uuid.UUID // Tamaño (1..1): Normal 0
	grande    uuid.UUID //                Grande 800.000
	queso     uuid.UUID // Adiciones (0..2): Queso 300.000
	tocineta  uuid.UUID //                   Tocineta 400.000
	agotada   uuid.UUID //                   Agotada (no disponible)
	beer      uuid.UUID // 1.000.000, +18, tarifa propia 19 %
	soldOut   uuid.UUID
	archived  uuid.UUID
	hiddenCat uuid.UUID // en categoría inactiva
}

type storeOpts struct {
	open, prep, tips, counter bool
}

var defaultOpts = storeOpts{open: true, prep: true, tips: true, counter: true}

type env struct {
	app, admin *pgxpool.Pool
	public     http.Handler
	panel      http.Handler
	svc        *service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	app, admin := dbtest.AppPool(t), dbtest.AdminPool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	s := newService(app, log)
	s.limiter = newRateLimiter(10_000, time.Minute) // el límite se prueba aparte
	s.claimIPLimiter = newRateLimiter(10_000, time.Minute)
	s.claimOrderLimiter = newRateLimiter(10_000, time.Minute)
	s.maxPendingPerPoint, s.maxPendingPerStore = 10_000, 10_000 // los topes también
	pub := chi.NewRouter()
	s.publicRoutes(pub)
	pan := chi.NewRouter()
	s.panelRoutes(pan)
	return &env{app: app, admin: admin, public: pub, panel: pan, svc: s}
}

func (e *env) newStore(t *testing.T, o storeOpts) fixture {
	t.Helper()
	ctx := t.Context()
	id, err := tenantdb.New(e.app).InsertStore(ctx, tenantdb.InsertStoreParams{
		Slug: "test-" + uuid.NewString(), Name: "Local de prueba", BusinessType: "other",
		DefaultTaxBps: 800, HasPreparation: o.prep, AcceptsTips: o.tips, AcceptsCounter: o.counter,
		IsOpen: o.open, Theme: []byte(`{"preset":"horno"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			"DELETE FROM payments WHERE store_id = $1",
			"DELETE FROM orders WHERE store_id = $1", // ítems y eventos en cascada
			"DELETE FROM stores WHERE id = $1",
		} {
			if _, err := e.admin.Exec(ctx, q, id); err != nil {
				t.Errorf("limpiar local: %v", err)
			}
		}
	})

	f := fixture{id: id, qrToken: tenant.NewToken()}
	err = db.WithTenant(ctx, e.app, id, func(tx pgx.Tx) error {
		one := func(sql string, args ...any) uuid.UUID {
			t.Helper()
			var out uuid.UUID
			if err := tx.QueryRow(ctx, sql+" RETURNING id", args...).Scan(&out); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
			return out
		}
		sid := "current_setting('app.store_id')::uuid"
		one("INSERT INTO service_points (store_id, label, kind, fulfillment, qr_token) VALUES ("+sid+", 'Mesa 7', 'table', 'serve', $1)", f.qrToken)
		cat := one("INSERT INTO categories (store_id, name) VALUES (" + sid + ", 'Todo')")
		hidden := one("INSERT INTO categories (store_id, name, is_active) VALUES (" + sid + ", 'Oculta', false)")
		prod := func(cat uuid.UUID, name string, price int64, tax *int32, age, avail, archived bool) uuid.UUID {
			return one("INSERT INTO products (store_id, category_id, name, price_cents, tax_rate_bps, is_age_restricted, is_available, is_archived) VALUES ("+sid+", $1, $2, $3, $4, $5, $6, $7)",
				cat, name, price, tax, age, avail, archived)
		}
		group := func(p uuid.UUID, name string, minSel, maxSel, pos int) uuid.UUID {
			return one("INSERT INTO modifier_groups (store_id, product_id, name, min_select, max_select, position) VALUES ("+sid+", $1, $2, $3, $4, $5)", p, name, minSel, maxSel, pos)
		}
		mod := func(g uuid.UUID, name string, price int64, avail bool, pos int) uuid.UUID {
			return one("INSERT INTO modifiers (store_id, group_id, name, price_cents, is_available, position) VALUES ("+sid+", $1, $2, $3, $4, $5)", g, name, price, avail, pos)
		}
		vat := int32(1900)
		f.pizza = prod(cat, "Pizza", 2_800_000, nil, false, true, false)
		size := group(f.pizza, "Tamaño", 1, 1, 0)
		f.normal = mod(size, "Normal", 0, true, 0)
		f.grande = mod(size, "Grande", 800_000, true, 1)
		extras := group(f.pizza, "Adiciones", 0, 2, 1)
		f.queso = mod(extras, "Queso", 300_000, true, 0)
		f.tocineta = mod(extras, "Tocineta", 400_000, true, 1)
		f.agotada = mod(extras, "Agotada", 100_000, false, 2)
		f.beer = prod(cat, "Cerveza", 1_000_000, &vat, true, true, false)
		f.soldOut = prod(cat, "Agotado", 500_000, nil, false, false, false)
		f.archived = prod(cat, "Archivado", 500_000, nil, false, true, true)
		f.hiddenCat = prod(hidden, "Oculto", 500_000, nil, false, true, false)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// basicOrder pide una cerveza: sin opciones.
func (f fixture) basicOrder() CreateRequest {
	return CreateRequest{
		QRToken: f.qrToken, CustomerName: "Ana", PaymentMethod: "counter",
		Items: []ItemRequest{{ProductID: f.beer, Quantity: 1}},
	}
}

func (e *env) post(t *testing.T, key string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return e.postRaw(key, raw)
}

func (e *env) postRaw(key string, raw []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/orders", bytes.NewReader(raw))
	if key != "" {
		req.Header.Set(IdempotencyKeyHeader, key)
	}
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, req)
	return rec
}

// create crea un pedido y devuelve la respuesta y el ID del pedido.
func (e *env) create(t *testing.T, body CreateRequest) (CreateResponse, uuid.UUID) {
	t.Helper()
	rec := e.post(t, uuid.NewString(), body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("crear pedido: status %d: %s", rec.Code, rec.Body.String())
	}
	var resp CreateResponse
	decode(t, rec, &resp)
	target, err := tenant.ResolveTracking(t.Context(), e.app, resp.TrackingToken)
	if err != nil {
		t.Fatal(err)
	}
	return resp, target.OrderID
}

func (e *env) panelReq(t *testing.T, storeID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader = http.NoBody
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	ctx := auth.WithIdentity(context.Background(), auth.Identity{StoreID: storeID, Role: auth.RoleOwner})
	req := httptest.NewRequestWithContext(ctx, method, path, rd)
	rec := httptest.NewRecorder()
	e.panel.ServeHTTP(rec, req)
	return rec
}

func (e *env) confirm(t *testing.T, storeID, orderID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return e.panelReq(t, storeID, http.MethodPost, "/orders/"+orderID.String()+"/confirm-cash", nil)
}

func (e *env) move(t *testing.T, storeID, orderID uuid.UUID, to, reason string) *httptest.ResponseRecorder {
	t.Helper()
	return e.panelReq(t, storeID, http.MethodPost, "/orders/"+orderID.String()+"/transition", TransitionRequest{To: to, Reason: reason})
}

func (e *env) board(t *testing.T, storeID uuid.UUID) Board {
	t.Helper()
	rec := e.panelReq(t, storeID, http.MethodGet, "/orders", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("tablero: %d %s", rec.Code, rec.Body.String())
	}
	var b Board
	decode(t, rec, &b)
	return b
}

func (e *env) tracking(t *testing.T, token string) Tracking {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders/"+token, nil)
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("seguimiento: %d %s", rec.Code, rec.Body.String())
	}
	var tr Tracking
	decode(t, rec, &tr)
	return tr
}

func (e *env) countOrders(t *testing.T, storeID uuid.UUID) int {
	t.Helper()
	var n int
	if err := e.admin.QueryRow(t.Context(), "SELECT count(*) FROM orders WHERE store_id = $1", storeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("json: %v: %s", err, rec.Body.String())
	}
}

// wantError comprueba status y código, y devuelve los details.
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	var body httpx.ErrorBody
	decode(t, rec, &body)
	if rec.Code != status || body.Error.Code != code {
		t.Fatalf("got %d %s, want %d %s: %s", rec.Code, body.Error.Code, status, code, rec.Body.String())
	}
	return body.Error.Details
}

func detailIDs(t *testing.T, d map[string]any) []string {
	t.Helper()
	raw, ok := d["productIds"].([]any)
	if !ok {
		t.Fatalf("details.productIds = %#v", d["productIds"])
	}
	out := make([]string, len(raw))
	for i, v := range raw {
		out[i], _ = v.(string)
	}
	slices.Sort(out)
	return out
}

func TestCreateOrderTotalsAndTracking(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)

	body := CreateRequest{
		QRToken: f.qrToken, CustomerName: "  Ana  ", PaymentMethod: "counter",
		Tip:   &TipRequest{Kind: "percent", Percent: 10},
		Notes: "sin prisa",
		Items: []ItemRequest{
			// el cliente manda las opciones en otro orden: se guardan en el del catálogo
			{ProductID: f.pizza, ModifierIDs: []uuid.UUID{f.queso, f.grande}, Quantity: 2, Notes: "bien asada"},
			{ProductID: f.beer, Quantity: 1},
		},
	}
	resp, orderID := e.create(t, body)
	// pizza: (2.800.000 + 800.000 + 300.000) × 2 = 7.800.000 al 8 % -> 577.800
	// cerveza: 1.000.000 al 19 % -> 159.700. Subtotal 8.800.000, propina 880.000.
	if resp.Number != 1 || resp.Status != StatusAwaitingPayment || resp.TotalCents != 9_680_000 {
		t.Fatalf("respuesta = %+v", resp)
	}

	tr := e.tracking(t, resp.TrackingToken)
	if tr.SubtotalCents != 8_800_000 || tr.TaxCents != 737_500 || tr.TipCents != 880_000 || tr.TotalCents != 9_680_000 {
		t.Errorf("totales = %d/%d/%d/%d", tr.SubtotalCents, tr.TaxCents, tr.TipCents, tr.TotalCents)
	}
	if tr.Store.Name != "Local de prueba" || !tr.Store.HasPreparation || tr.Theme.Preset != "horno" {
		t.Errorf("local/tema = %+v %+v", tr.Store, tr.Theme)
	}
	if tr.QRToken == nil || *tr.QRToken != f.qrToken {
		t.Errorf("qrToken = %v", tr.QRToken)
	}
	if tr.CustomerName != "Ana" || tr.PaymentMethod != "counter" || tr.LatePayment {
		t.Errorf("pedido = %+v", tr)
	}
	if tr.Point.Label != "Mesa 7" || tr.Point.Kind != "table" || tr.Point.Fulfillment != "serve" || !tr.Point.ShowLabel {
		t.Errorf("punto = %+v", tr.Point)
	}
	if !tr.ExpiresAt.After(tr.CreatedAt.Add(19*time.Minute)) || tr.ExpiresAt.After(tr.CreatedAt.Add(21*time.Minute)) {
		t.Errorf("vence = %v, creado = %v", tr.ExpiresAt, tr.CreatedAt)
	}
	wantItems := []Item{
		{Name: "Pizza", Quantity: 2, UnitPriceCents: 3_900_000, TotalCents: 7_800_000, Modifiers: []string{"Grande", "Queso"}, Notes: "bien asada"},
		{Name: "Cerveza", Quantity: 1, UnitPriceCents: 1_000_000, TotalCents: 1_000_000, Modifiers: []string{}, Notes: ""},
	}
	if len(tr.Items) != 2 {
		t.Fatalf("ítems = %+v", tr.Items)
	}
	for i, w := range wantItems {
		g := tr.Items[i]
		if g.Name != w.Name || g.Quantity != w.Quantity || g.UnitPriceCents != w.UnitPriceCents ||
			g.TotalCents != w.TotalCents || !slices.Equal(g.Modifiers, w.Modifiers) || g.Notes != w.Notes {
			t.Errorf("ítem %d = %+v, want %+v", i, g, w)
		}
	}

	// Copia en order_items: tarifa y +18.
	var rates []int32
	var ages []bool
	rows, err := e.admin.Query(t.Context(), "SELECT tax_rate_bps, is_age_restricted FROM order_items WHERE order_id = $1 ORDER BY id", orderID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var r int32
		var a bool
		if err := rows.Scan(&r, &a); err != nil {
			t.Fatal(err)
		}
		rates, ages = append(rates, r), append(ages, a)
	}
	rows.Close()
	if !slices.Equal(rates, []int32{800, 1900}) || !slices.Equal(ages, []bool{false, true}) {
		t.Errorf("copia en ítems: tarifas %v, +18 %v", rates, ages)
	}

	// Editar la carta no cambia el pedido (regla 7).
	if _, err := e.admin.Exec(t.Context(), "UPDATE products SET name = 'Pizza nueva', price_cents = 1 WHERE id = $1", f.pizza); err != nil {
		t.Fatal(err)
	}
	if again := e.tracking(t, resp.TrackingToken); again.Items[0].Name != "Pizza" || again.TotalCents != 9_680_000 {
		t.Errorf("el pedido cambió al editar la carta: %+v", again.Items[0])
	}

	// Tablero: por cobrar, con "Verificar edad".
	b := e.board(t, f.id)
	if len(b.Orders) != 1 || b.Orders[0].ID != orderID || b.Orders[0].Paid || !b.Orders[0].VerifyAge ||
		b.Orders[0].PointLabel != "Mesa 7" || b.Orders[0].Notes != "sin prisa" || !b.HasPreparation {
		t.Errorf("tablero = %+v", b)
	}

	// Consecutivo por local y día.
	second, _ := e.create(t, f.basicOrder())
	if second.Number != 2 {
		t.Errorf("segundo número = %d, want 2", second.Number)
	}

	// Seguimiento inexistente.
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders/"+tenant.NewToken(), nil)
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, req)
	wantError(t, rec, http.StatusNotFound, "ORDER_NOT_FOUND")
}

func TestCreateOrderIdempotency(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)

	t.Run("serial", func(t *testing.T) {
		key := uuid.NewString()
		first := e.post(t, key, f.basicOrder())
		if first.Code != http.StatusCreated {
			t.Fatalf("primero: %d %s", first.Code, first.Body.String())
		}
		second := e.post(t, key, f.basicOrder())
		if second.Code != http.StatusOK {
			t.Fatalf("segundo: %d %s", second.Code, second.Body.String())
		}
		var a, b CreateResponse
		decode(t, first, &a)
		decode(t, second, &b)
		if a != b {
			t.Errorf("respuestas distintas: %+v vs %+v", a, b)
		}
	})
	before := e.countOrders(t, f.id)
	if before != 1 {
		t.Fatalf("pedidos = %d, want 1", before)
	}

	t.Run("parallel", func(t *testing.T) {
		key := uuid.NewString()
		const n = 8
		var wg sync.WaitGroup
		codes := make([]int, n)
		resps := make([]CreateResponse, n)
		for i := range n {
			wg.Go(func() {
				rec := e.post(t, key, f.basicOrder())
				codes[i] = rec.Code
				_ = json.Unmarshal(rec.Body.Bytes(), &resps[i])
			})
		}
		wg.Wait()
		created := 0
		for i, c := range codes {
			switch c {
			case http.StatusCreated:
				created++
			case http.StatusOK:
			default:
				t.Errorf("petición %d: status %d", i, c)
			}
			if resps[i] != resps[0] {
				t.Errorf("respuesta %d = %+v, want %+v", i, resps[i], resps[0])
			}
		}
		if created != 1 {
			t.Errorf("201 = %d, want 1", created)
		}
	})
	if got := e.countOrders(t, f.id); got != before+1 {
		t.Errorf("pedidos = %d, want %d", got, before+1)
	}
	// El número no se gasta en los intentos repetidos.
	next, _ := e.create(t, f.basicOrder())
	if next.Number != 3 {
		t.Errorf("número = %d, want 3", next.Number)
	}
}

func TestCreateOrderErrors(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	closed := e.newStore(t, storeOpts{open: false, prep: true, tips: true, counter: true})
	noTips := e.newStore(t, storeOpts{open: true, prep: true, tips: false, counter: true})
	noCounter := e.newStore(t, storeOpts{open: true, prep: true, tips: true, counter: false})

	key := uuid.NewString
	t.Run("idempotency key", func(t *testing.T) {
		wantError(t, e.post(t, "", f.basicOrder()), http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED")
		wantError(t, e.post(t, "abc", f.basicOrder()), http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED")
	})
	t.Run("malformed and unknown fields", func(t *testing.T) {
		wantError(t, e.postRaw(key(), []byte(`{"qrToken":`)), http.StatusBadRequest, "INVALID_REQUEST")
		wantError(t, e.postRaw(key(), []byte(`{"qrToken":"x","totalCents":1}`)), http.StatusBadRequest, "INVALID_REQUEST")
		wantError(t, e.postRaw(key(), []byte(`{} {}`)), http.StatusBadRequest, "INVALID_REQUEST")
	})
	t.Run("field validation", func(t *testing.T) {
		mut := map[string]func(*CreateRequest){
			"empty name":    func(r *CreateRequest) { r.CustomerName = "  " },
			"long name":     func(r *CreateRequest) { r.CustomerName = string(bytes.Repeat([]byte("a"), 41)) },
			"long notes":    func(r *CreateRequest) { r.Notes = string(bytes.Repeat([]byte("n"), 141)) },
			"no items":      func(r *CreateRequest) { r.Items = nil },
			"quantity 0":    func(r *CreateRequest) { r.Items[0].Quantity = 0 },
			"quantity 51":   func(r *CreateRequest) { r.Items[0].Quantity = 51 },
			"bad method":    func(r *CreateRequest) { r.PaymentMethod = "cash" },
			"bad percent":   func(r *CreateRequest) { r.Tip = &TipRequest{Kind: "percent", Percent: 7} },
			"tip cents":     func(r *CreateRequest) { r.Tip = &TipRequest{Kind: "amount", AmountCents: 150} },
			"tip > subtot.": func(r *CreateRequest) { r.Tip = &TipRequest{Kind: "amount", AmountCents: 1_000_100} },
		}
		for name, m := range mut {
			t.Run(name, func(t *testing.T) {
				body := f.basicOrder()
				m(&body)
				wantError(t, e.post(t, key(), body), http.StatusBadRequest, "INVALID_REQUEST")
			})
		}
		many := f.basicOrder()
		for range 50 {
			many.Items = append(many.Items, many.Items[0])
		}
		wantError(t, e.post(t, key(), many), http.StatusBadRequest, "INVALID_REQUEST")
	})
	t.Run("qr not found", func(t *testing.T) {
		body := f.basicOrder()
		body.QRToken = tenant.NewToken()
		wantError(t, e.post(t, key(), body), http.StatusNotFound, "QR_NOT_FOUND")
	})
	t.Run("store closed", func(t *testing.T) {
		wantError(t, e.post(t, key(), closed.basicOrder()), http.StatusConflict, "STORE_CLOSED")
	})
	t.Run("payment method", func(t *testing.T) {
		body := f.basicOrder()
		body.PaymentMethod = "online"
		wantError(t, e.post(t, key(), body), http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE")
		wantError(t, e.post(t, key(), noCounter.basicOrder()), http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE")
	})
	t.Run("tips disabled", func(t *testing.T) {
		body := noTips.basicOrder()
		body.Tip = &TipRequest{Kind: "percent", Percent: 10}
		wantError(t, e.post(t, key(), body), http.StatusUnprocessableEntity, "TIPS_DISABLED")
		body.Tip = &TipRequest{Kind: "none"}
		if rec := e.post(t, key(), body); rec.Code != http.StatusCreated {
			t.Errorf("sin propina: %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("product unavailable", func(t *testing.T) {
		other := e.newStore(t, defaultOpts)
		body := f.basicOrder()
		body.Items = append(body.Items,
			ItemRequest{ProductID: f.soldOut, Quantity: 1},
			ItemRequest{ProductID: f.archived, Quantity: 1},
			ItemRequest{ProductID: f.hiddenCat, Quantity: 1},
			ItemRequest{ProductID: other.beer, Quantity: 1}, // de otro local: no existe aquí
			ItemRequest{ProductID: f.soldOut, Quantity: 2},
		)
		d := wantError(t, e.post(t, key(), body), http.StatusConflict, "PRODUCT_UNAVAILABLE")
		want := []string{f.soldOut.String(), f.archived.String(), f.hiddenCat.String(), other.beer.String()}
		slices.Sort(want)
		if got := detailIDs(t, d); !slices.Equal(got, want) {
			t.Errorf("productIds = %v, want %v", got, want)
		}
	})
	t.Run("invalid options", func(t *testing.T) {
		other := e.newStore(t, defaultOpts)
		cases := map[string][]uuid.UUID{
			"missing required":   {f.queso},
			"two of max one":     {f.normal, f.grande},
			"three of max two":   {f.normal, f.queso, f.tocineta, f.agotada},
			"sold out option":    {f.normal, f.agotada},
			"duplicated":         {f.normal, f.queso, f.queso},
			"other store option": {other.normal},
			"unknown option":     {f.normal, uuid.New()},
		}
		for name, mods := range cases {
			t.Run(name, func(t *testing.T) {
				body := f.basicOrder()
				body.Items = append(body.Items, ItemRequest{ProductID: f.pizza, ModifierIDs: mods, Quantity: 1})
				d := wantError(t, e.post(t, key(), body), http.StatusUnprocessableEntity, "INVALID_ITEMS")
				if got := detailIDs(t, d); !slices.Equal(got, []string{f.pizza.String()}) {
					t.Errorf("productIds = %v", got)
				}
			})
		}
		// Opción de otro producto del mismo local.
		body := f.basicOrder()
		body.Items[0].ModifierIDs = []uuid.UUID{f.normal}
		wantError(t, e.post(t, key(), body), http.StatusUnprocessableEntity, "INVALID_ITEMS")
	})
	if n := e.countOrders(t, f.id); n != 0 {
		t.Errorf("se crearon %d pedidos con errores", n)
	}
}

func TestRateLimit(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	g := e.newStore(t, defaultOpts)
	s := newService(e.app, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.maxPendingPerPoint, s.maxPendingPerStore = 10_000, 10_000
	r := chi.NewRouter()
	s.publicRoutes(r)

	send := func(token, ip string) int {
		body := f.basicOrder()
		body.QRToken = token
		raw, _ := json.Marshal(body)
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/orders", bytes.NewReader(raw))
		req.Header.Set(IdempotencyKeyHeader, uuid.NewString())
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	// Por punto QR: 10 IPs distintas, el 11.º pedido al mismo QR se rechaza.
	for i := range 10 {
		if c := send(f.qrToken, "10.0.0."+string(rune('a'+i))); c == http.StatusTooManyRequests {
			t.Fatalf("pedido %d limitado", i+1)
		}
	}
	if c := send(f.qrToken, "10.0.1.1"); c != http.StatusTooManyRequests {
		t.Errorf("11.º pedido al mismo QR: %d, want 429", c)
	}
	// Por IP: la misma IP, 10 a otro QR y el 11.º se rechaza.
	for i := range 10 {
		if c := send(g.qrToken, "10.0.2.1"); c == http.StatusTooManyRequests {
			t.Fatalf("pedido %d de la IP limitado", i+1)
		}
	}
	if c := send(tenant.NewToken(), "10.0.2.1"); c != http.StatusTooManyRequests {
		t.Errorf("11.º pedido de la misma IP: %d, want 429", c)
	}
}

func TestPanelFlowWithPreparation(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	_, id := e.create(t, f.basicOrder())

	d := wantError(t, e.move(t, f.id, id, "preparing", ""), http.StatusConflict, "INVALID_TRANSITION")
	if d["from"] != "awaiting_payment" || d["to"] != "preparing" {
		t.Errorf("details = %v", d)
	}

	rec := e.confirm(t, f.id, id)
	if rec.Code != http.StatusOK {
		t.Fatalf("confirmar: %d %s", rec.Code, rec.Body.String())
	}
	var bo BoardOrder
	decode(t, rec, &bo)
	if bo.Status != StatusReceived || !bo.Paid || bo.LatePayment {
		t.Errorf("tras confirmar = %+v", bo)
	}
	var ref string
	var amount int64
	if err := e.admin.QueryRow(t.Context(),
		"SELECT reference, amount_cents FROM payments WHERE order_id = $1 AND status = 'approved' AND account_id IS NULL AND confirmed_by IS NULL", id,
	).Scan(&ref, &amount); err != nil {
		t.Fatalf("pago: %v", err)
	}
	if ref != "counter-"+id.String() || amount != 1_000_000 {
		t.Errorf("pago = %s %d", ref, amount)
	}
	wantError(t, e.confirm(t, f.id, id), http.StatusConflict, "ALREADY_PAID")

	wantError(t, e.move(t, f.id, id, "delivered", ""), http.StatusConflict, "INVALID_TRANSITION")
	wantError(t, e.move(t, f.id, id, "received", ""), http.StatusConflict, "INVALID_TRANSITION")
	wantError(t, e.move(t, f.id, id, "expired", ""), http.StatusConflict, "INVALID_TRANSITION")
	wantError(t, e.move(t, f.id, id, "cancelled", "  "), http.StatusUnprocessableEntity, "REASON_REQUIRED")
	wantError(t, e.move(t, f.id, id, "listo", ""), http.StatusBadRequest, "INVALID_REQUEST")

	for _, to := range []string{"preparing", "ready", "delivered"} {
		rec := e.move(t, f.id, id, to, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("-> %s: %d %s", to, rec.Code, rec.Body.String())
		}
		decode(t, rec, &bo)
		if string(bo.Status) != to {
			t.Errorf("estado = %s, want %s", bo.Status, to)
		}
	}
	wantError(t, e.move(t, f.id, id, "cancelled", "tarde"), http.StatusConflict, "INVALID_TRANSITION")

	// Entregado hace poco: sigue en el tablero.
	if b := e.board(t, f.id); len(b.Orders) != 1 || b.Orders[0].Status != StatusDelivered {
		t.Errorf("tablero = %+v", b.Orders)
	}

	// Cancelar con motivo; y uno por cobrar sin motivo.
	_, id2 := e.create(t, f.basicOrder())
	if rec := e.confirm(t, f.id, id2); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if rec := e.move(t, f.id, id2, "cancelled", "Se fue el cliente"); rec.Code != http.StatusOK {
		t.Errorf("cancelar con motivo: %d %s", rec.Code, rec.Body.String())
	}
	_, id3 := e.create(t, f.basicOrder())
	if rec := e.move(t, f.id, id3, "cancelled", ""); rec.Code != http.StatusOK {
		t.Errorf("cancelar por cobrar: %d %s", rec.Code, rec.Body.String())
	}
	d = wantError(t, e.confirm(t, f.id, id3), http.StatusConflict, "INVALID_TRANSITION")
	if d["from"] != "cancelled" {
		t.Errorf("details = %v", d)
	}

	// Cada cambio dejó su evento.
	var events int
	if err := e.admin.QueryRow(t.Context(), "SELECT count(*) FROM order_events WHERE order_id = $1", id).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 5 { // creado, recibido, preparando, listo, entregado
		t.Errorf("eventos = %d, want 5", events)
	}
}

func TestPanelFlowWithoutPreparation(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, storeOpts{open: true, prep: false, tips: false, counter: true})
	_, id := e.create(t, f.basicOrder())
	if rec := e.confirm(t, f.id, id); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if b := e.board(t, f.id); b.HasPreparation {
		t.Error("hasPreparation = true")
	}
	wantError(t, e.move(t, f.id, id, "preparing", ""), http.StatusConflict, "INVALID_TRANSITION")
	rec := e.move(t, f.id, id, "delivered", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("received -> delivered: %d %s", rec.Code, rec.Body.String())
	}
}

func TestExpiryAndLatePayment(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	resp, late := e.create(t, f.basicOrder())
	_, fresh := e.create(t, f.basicOrder())
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = $1", late); err != nil {
		t.Fatal(err)
	}
	// Antes de la tarea, el vencido ya no sale en el tablero.
	if b := e.board(t, f.id); len(b.Orders) != 1 || b.Orders[0].ID != fresh {
		t.Errorf("tablero = %+v", b.Orders)
	}

	if _, err := ExpireDue(t.Context(), e.app, log); err != nil {
		t.Fatal(err)
	}
	if tr := e.tracking(t, resp.TrackingToken); tr.Status != StatusExpired {
		t.Fatalf("estado = %s, want expired", tr.Status)
	}
	var freshStatus string
	if err := e.admin.QueryRow(t.Context(), "SELECT status FROM orders WHERE id = $1", fresh).Scan(&freshStatus); err != nil {
		t.Fatal(err)
	}
	if freshStatus != "awaiting_payment" {
		t.Errorf("el pedido sin vencer quedó en %s", freshStatus)
	}
	wantError(t, e.move(t, f.id, late, "cancelled", "x"), http.StatusConflict, "INVALID_TRANSITION")

	// Pago tardío.
	rec := e.confirm(t, f.id, late)
	if rec.Code != http.StatusOK {
		t.Fatalf("pago tardío: %d %s", rec.Code, rec.Body.String())
	}
	var bo BoardOrder
	decode(t, rec, &bo)
	if bo.Status != StatusReceived || !bo.LatePayment || !bo.Paid {
		t.Errorf("tras pago tardío = %+v", bo)
	}
	if tr := e.tracking(t, resp.TrackingToken); !tr.LatePayment || tr.Status != StatusReceived {
		t.Errorf("seguimiento = %s late=%v", tr.Status, tr.LatePayment)
	}
	wantError(t, e.confirm(t, f.id, late), http.StatusConflict, "ALREADY_PAID")

	// Una segunda pasada no toca nada.
	if _, err := ExpireDue(t.Context(), e.app, log); err != nil {
		t.Fatal(err)
	}
	if tr := e.tracking(t, resp.TrackingToken); tr.Status != StatusReceived {
		t.Errorf("estado = %s", tr.Status)
	}
}

func TestPanelIsolation(t *testing.T) {
	e := newEnv(t)
	a := e.newStore(t, defaultOpts)
	b := e.newStore(t, defaultOpts)
	_, idA := e.create(t, a.basicOrder())
	respB, idB := e.create(t, b.basicOrder())

	boardA := e.board(t, a.id)
	if len(boardA.Orders) != 1 || boardA.Orders[0].ID != idA {
		t.Errorf("el tablero de A = %+v", boardA.Orders)
	}
	wantError(t, e.confirm(t, a.id, idB), http.StatusNotFound, "ORDER_NOT_FOUND")
	wantError(t, e.move(t, a.id, idB, "cancelled", "x"), http.StatusNotFound, "ORDER_NOT_FOUND")
	wantError(t, e.confirm(t, a.id, uuid.New()), http.StatusNotFound, "ORDER_NOT_FOUND")
	wantError(t, e.panelReq(t, a.id, http.MethodPost, "/orders/no-es-uuid/confirm-cash", nil), http.StatusNotFound, "ORDER_NOT_FOUND")

	if tr := e.tracking(t, respB.TrackingToken); tr.Status != StatusAwaitingPayment {
		t.Errorf("A cambió el pedido de B: %s", tr.Status)
	}
	var payments int
	if err := e.admin.QueryRow(t.Context(), "SELECT count(*) FROM payments WHERE order_id = $1", idB).Scan(&payments); err != nil {
		t.Fatal(err)
	}
	if payments != 0 {
		t.Errorf("A creó un pago en B")
	}

	// Sin identidad: 401.
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders", nil)
	rec := httptest.NewRecorder()
	e.panel.ServeHTTP(rec, req)
	wantError(t, rec, http.StatusUnauthorized, "NO_STORE")
}

func TestNotify(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)

	conn, err := e.app.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), "LISTEN orders"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), "UNLISTEN orders") }()

	// waitFor espera el aviso de ese pedido (la base es compartida: puede
	// haber avisos de otras pruebas).
	waitFor := func(orderID uuid.UUID) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		for {
			n, err := conn.Conn().WaitForNotification(ctx)
			if err != nil {
				t.Fatalf("no llegó el aviso de %s: %v", orderID, err)
			}
			var p struct {
				StoreID string `json:"store_id"`
				OrderID string `json:"order_id"`
			}
			if err := json.Unmarshal([]byte(n.Payload), &p); err != nil {
				t.Fatalf("carga útil %q: %v", n.Payload, err)
			}
			if p.OrderID == orderID.String() {
				if p.StoreID != f.id.String() || n.Channel != "orders" {
					t.Errorf("aviso = %+v en %s", p, n.Channel)
				}
				return
			}
		}
	}

	_, id := e.create(t, f.basicOrder())
	waitFor(id)
	if rec := e.confirm(t, f.id, id); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	waitFor(id)
	if rec := e.move(t, f.id, id, "preparing", ""); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	waitFor(id)

	// Descartar pendientes avisa por cada pedido cancelado.
	_, pending := e.create(t, f.basicOrder())
	waitFor(pending)
	var point uuid.UUID
	for _, o := range e.board(t, f.id).Orders {
		if o.ID == pending {
			point = o.ServicePointID
		}
	}
	if rec := e.discard(t, f.id, point); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	waitFor(pending)
}

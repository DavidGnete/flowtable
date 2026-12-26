package tenant_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/tenant"
)

type paymentMethods struct {
	Methods   []tenant.PaymentMethod `json:"methods"`
	UpdatedAt *time.Time             `json:"updatedAt"`
}

func method(provider, accountType, number string) map[string]any {
	return map[string]any{
		"provider": provider, "accountType": accountType, "accountNumber": number,
		"holderName": "Ana Pérez", "note": "", "isActive": true,
	}
}

func (e *env) getStoreJSON(store uuid.UUID) tenant.PanelStore {
	e.t.Helper()
	return decodeAs[tenant.PanelStore](e.t, e.do(store, http.MethodGet, "/store", nil), http.StatusOK)
}

func TestPaymentMethodValidation(t *testing.T) {
	e := newEnv(t)
	store, _ := e.createStore("restaurant")

	t.Run("normalizes per type", func(t *testing.T) {
		got := decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
			method("bancolombia", "savings", " 123-456 789 01 "),
			method("bancolombia", "checking", "000123"),
			method("nequi", "phone", "+57 300 123-4567"),
			method("nu", "key", "@ana.perez_1+x"),
			method("nequi", "key", "3001234567"),
		}}), http.StatusOK)
		want := []string{"12345678901", "000123", "3001234567", "@ana.perez_1+x", "3001234567"}
		if len(got.Methods) != len(want) {
			t.Fatalf("got %d methods", len(got.Methods))
		}
		for i, m := range got.Methods {
			if m.AccountNumber != want[i] {
				t.Errorf("%d: accountNumber = %q, want %q", i, m.AccountNumber, want[i])
			}
			if m.HolderName != "Ana Pérez" || !m.IsActive || m.QrImageKey != nil {
				t.Errorf("%d: %+v", i, m)
			}
		}
		if got.UpdatedAt == nil || time.Since(*got.UpdatedAt) > time.Minute {
			t.Errorf("updatedAt = %v", got.UpdatedAt)
		}
	})

	long := make([]byte, 141)
	for i := range long {
		long[i] = 'a'
	}
	cases := []struct {
		name  string
		m     map[string]any
		field string
	}{
		{"unknown provider", method("daviplata", "phone", "3001234567"), "provider"},
		{"nequi savings", method("nequi", "savings", "1234567"), "accountType"},
		{"nu checking", method("nu", "checking", "1234567"), "accountType"},
		{"bancolombia phone", method("bancolombia", "phone", "3001234567"), "accountType"},
		{"savings with letters", method("bancolombia", "savings", "12345a7"), "accountNumber"},
		{"savings too short", method("nu", "savings", "12345"), "accountNumber"},
		{"savings too long", method("nu", "savings", "123456789012345678901"), "accountNumber"},
		{"phone not starting with 3", method("nequi", "phone", "6011234567"), "accountNumber"},
		{"phone 9 digits", method("nequi", "phone", "300123456"), "accountNumber"},
		{"phone +58", method("nequi", "phone", "+58 300 123 4567"), "accountNumber"},
		{"key with space", method("nu", "key", "ana perez"), "accountNumber"},
		{"key too short", method("nu", "key", "ab"), "accountNumber"},
		{"key bad char", method("bancolombia", "key", "ana#perez"), "accountNumber"},
		{"no holder", func() map[string]any { m := method("nu", "key", "llave1"); m["holderName"] = "  "; return m }(), "holderName"},
		{"long note", func() map[string]any { m := method("nu", "key", "llave1"); m["note"] = string(long); return m }(), "note"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// El medio malo va segundo: details.index = 1.
			rec := e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
				method("nu", "savings", "123456"), c.m,
			}})
			body := wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
			if body.Error.Details["field"] != c.field || body.Error.Details["index"] != float64(1) {
				t.Errorf("details = %v, want field %q index 1", body.Error.Details, c.field)
			}
		})
	}

	t.Run("qr image key", func(t *testing.T) {
		other := uuid.New()
		m := method("nu", "key", "llave1")
		m["qrImageKey"] = "stores/" + other.String() + "/" + uuid.NewString() + ".jpg"
		body := wantError(t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{m}}),
			http.StatusUnprocessableEntity, "INVALID_IMAGE_KEY")
		if body.Error.Details["index"] != float64(0) {
			t.Errorf("details = %v", body.Error.Details)
		}
		m["qrImageKey"] = "private/proofs/" + store.String() + "/" + uuid.NewString() + ".jpg"
		wantError(t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{m}}),
			http.StatusUnprocessableEntity, "INVALID_IMAGE_KEY")

		own := "stores/" + store.String() + "/" + uuid.NewString() + ".jpg"
		m["qrImageKey"] = own
		got := decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{m}}), http.StatusOK)
		if got.Methods[0].QrImageKey == nil || *got.Methods[0].QrImageKey != own {
			t.Errorf("qrImageKey = %v", got.Methods[0].QrImageKey)
		}
	})

	t.Run("max 5", func(t *testing.T) {
		six := make([]map[string]any, 6)
		for i := range six {
			six[i] = method("nu", "savings", "1234567")
		}
		wantError(t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": six}),
			http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	})
}

func TestPaymentMethodsReplaceAll(t *testing.T) {
	e := newEnv(t)
	store, _ := e.createStore("cafe")

	empty := decodeAs[paymentMethods](t, e.do(store, http.MethodGet, "/payment-methods", nil), http.StatusOK)
	if len(empty.Methods) != 0 || empty.UpdatedAt != nil {
		t.Fatalf("local nuevo: %+v", empty)
	}

	first := decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
		method("bancolombia", "savings", "1111111"),
		method("nequi", "phone", "3001111111"),
		method("nu", "key", "llave-nu"),
	}}), http.StatusOK)
	if len(first.Methods) != 3 {
		t.Fatalf("got %d", len(first.Methods))
	}
	a, b, c := first.Methods[0], first.Methods[1], first.Methods[2]
	rowUpdated := func(id string) time.Time {
		var ts time.Time
		err := db.WithTenant(t.Context(), e.app, store, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), "SELECT updated_at FROM store_payment_methods WHERE id = $1", id).Scan(&ts)
		})
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	aAt, bAt := rowUpdated(a.ID), rowUpdated(b.ID)

	// Mismo contenido con id: nada cambia, ni el updated_at.
	same := func(m tenant.PaymentMethod) map[string]any {
		return map[string]any{"id": m.ID, "provider": m.Provider, "accountType": m.AccountType,
			"accountNumber": m.AccountNumber, "holderName": m.HolderName, "qrImageKey": m.QrImageKey,
			"note": m.Note, "isActive": m.IsActive}
	}
	again := decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
		same(a), same(b), same(c),
	}}), http.StatusOK)
	if !again.UpdatedAt.Equal(*first.UpdatedAt) {
		t.Errorf("updatedAt cambió sin cambios: %v → %v", first.UpdatedAt, again.UpdatedAt)
	}
	if !rowUpdated(a.ID).Equal(aAt) {
		t.Error("updated_at de una fila sin cambios se movió")
	}

	// Reordena (b primero), cambia b, borra c, agrega uno nuevo.
	time.Sleep(10 * time.Millisecond)
	bChanged := same(b)
	bChanged["note"] = "Escribe tu número de pedido"
	got := decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
		bChanged, same(a), method("nu", "savings", "2222222"),
	}}), http.StatusOK)
	if len(got.Methods) != 3 {
		t.Fatalf("got %d", len(got.Methods))
	}
	if got.Methods[0].ID != b.ID || got.Methods[0].Note != "Escribe tu número de pedido" {
		t.Errorf("primero = %+v", got.Methods[0])
	}
	if got.Methods[1].ID != a.ID {
		t.Errorf("segundo = %+v", got.Methods[1])
	}
	if got.Methods[2].ID == c.ID || got.Methods[2].AccountNumber != "2222222" {
		t.Errorf("tercero = %+v", got.Methods[2])
	}
	for _, m := range got.Methods {
		if m.ID == c.ID {
			t.Error("c no se borró")
		}
	}
	if !got.UpdatedAt.After(*first.UpdatedAt) {
		t.Errorf("updatedAt no avanzó: %v", got.UpdatedAt)
	}
	if !rowUpdated(b.ID).After(bAt) {
		t.Error("updated_at de b no cambió")
	}

	// GET devuelve lo mismo.
	read := decodeAs[paymentMethods](t, e.do(store, http.MethodGet, "/payment-methods", nil), http.StatusOK)
	if len(read.Methods) != 3 || read.Methods[0].ID != b.ID || !read.UpdatedAt.Equal(*got.UpdatedAt) {
		t.Errorf("GET = %+v", read)
	}

	// Lista vacía: borra todo.
	none := decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []any{}}), http.StatusOK)
	if len(none.Methods) != 0 {
		t.Errorf("quedaron %d", len(none.Methods))
	}
}

func TestPaymentMethodsIsolation(t *testing.T) {
	e := newEnv(t)
	a, _ := e.createStore("restaurant")
	b, _ := e.createStore("restaurant")

	bm := decodeAs[paymentMethods](t, e.do(b, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
		method("nequi", "phone", "3009999999"),
	}}), http.StatusOK).Methods[0]

	// A no ve los de B.
	if got := decodeAs[paymentMethods](t, e.do(a, http.MethodGet, "/payment-methods", nil), http.StatusOK); len(got.Methods) != 0 {
		t.Fatalf("A ve %d medios de B", len(got.Methods))
	}
	// A manda el id de B: se crea uno nuevo en A; el de B no cambia.
	hijack := method("nequi", "phone", "3000000000")
	hijack["id"] = bm.ID
	gotA := decodeAs[paymentMethods](t, e.do(a, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{hijack}}), http.StatusOK)
	if len(gotA.Methods) != 1 || gotA.Methods[0].ID == bm.ID {
		t.Errorf("A = %+v", gotA.Methods)
	}
	// A vacía su lista: no borra los de B.
	decodeAs[paymentMethods](t, e.do(a, http.MethodPut, "/payment-methods", map[string]any{"methods": []any{}}), http.StatusOK)

	gotB := decodeAs[paymentMethods](t, e.do(b, http.MethodGet, "/payment-methods", nil), http.StatusOK)
	if len(gotB.Methods) != 1 || gotB.Methods[0].ID != bm.ID || gotB.Methods[0].AccountNumber != "3009999999" {
		t.Errorf("B cambió: %+v", gotB.Methods)
	}
	// Ni con la base: la fila de B sigue en B.
	var n int
	if err := e.admin.QueryRow(context.Background(),
		"SELECT count(*) FROM store_payment_methods WHERE store_id = $1", b).Scan(&n); err != nil || n != 1 {
		t.Errorf("filas de B = %d, err %v", n, err)
	}
}

func TestStorePaymentOptions(t *testing.T) {
	e := newEnv(t)
	store, _ := e.createStore("restaurant")

	st := e.getStoreJSON(store)
	if st.AcceptsTransfer || st.PrepareBeforePayment || !st.AcceptsCounter {
		t.Fatalf("valores iniciales: %+v", st)
	}

	// Sin medios: no se puede activar la transferencia.
	wantError(t, e.do(store, http.MethodPatch, "/store", map[string]any{"acceptsTransfer": true}),
		http.StatusUnprocessableEntity, "NO_PAYMENT_METHODS")
	// Ni quitar el pago en caja si es la única forma.
	wantError(t, e.do(store, http.MethodPatch, "/store", map[string]any{"acceptsCounter": false}),
		http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION")

	// Un medio inactivo no cuenta.
	inactive := method("nu", "key", "llave-nu")
	inactive["isActive"] = false
	decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{inactive}}), http.StatusOK)
	wantError(t, e.do(store, http.MethodPatch, "/store", map[string]any{"acceptsTransfer": true}),
		http.StatusUnprocessableEntity, "NO_PAYMENT_METHODS")

	// Con un medio activo sí; y ya se puede quitar la caja.
	decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{
		method("nequi", "phone", "3001234567"),
	}}), http.StatusOK)
	st = decodeAs[tenant.PanelStore](t, e.do(store, http.MethodPatch, "/store", map[string]any{
		"acceptsTransfer": true, "prepareBeforePayment": true,
	}), http.StatusOK)
	if !st.AcceptsTransfer || !st.PrepareBeforePayment {
		t.Fatalf("store = %+v", st)
	}
	st = decodeAs[tenant.PanelStore](t, e.do(store, http.MethodPatch, "/store", map[string]any{"acceptsCounter": false}), http.StatusOK)
	if st.AcceptsCounter || !st.AcceptsTransfer {
		t.Fatalf("store = %+v", st)
	}
	// Las dos apagadas a la vez: no.
	wantError(t, e.do(store, http.MethodPatch, "/store", map[string]any{"acceptsTransfer": false}),
		http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION")
	// Quitar el último medio activo dejaría el local sin forma de cobrar.
	wantError(t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []any{}}),
		http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION")
	if got := decodeAs[paymentMethods](t, e.do(store, http.MethodGet, "/payment-methods", nil), http.StatusOK); len(got.Methods) != 1 {
		t.Errorf("el PUT rechazado borró medios: %d", len(got.Methods))
	}

	// Con caja activa, quitar el último medio activo apaga la transferencia.
	decodeAs[tenant.PanelStore](t, e.do(store, http.MethodPatch, "/store", map[string]any{"acceptsCounter": true}), http.StatusOK)
	decodeAs[paymentMethods](t, e.do(store, http.MethodPut, "/payment-methods", map[string]any{"methods": []map[string]any{inactive}}), http.StatusOK)
	st = e.getStoreJSON(store)
	if st.AcceptsTransfer {
		t.Error("accepts_transfer debió apagarse sin medios activos")
	}
	if !st.PrepareBeforePayment || !st.AcceptsCounter {
		t.Errorf("store = %+v", st)
	}
}

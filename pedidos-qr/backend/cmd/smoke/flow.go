package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// sseBudget es el máximo aceptado entre la acción y el evento (criterio de aceptación).
const sseBudget = 2 * time.Second

var imageKeyRe = regexp.MustCompile(`^stores/[0-9a-f-]{36}/[0-9a-f-]{36}\.jpg$`)

// Formas mínimas de contracts.md que el smoke necesita leer.
type store struct {
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	BusinessType   string `json:"businessType"`
	IsOpen         bool   `json:"isOpen"`
	AcceptsTips    bool   `json:"acceptsTips"`
	HasPreparation bool   `json:"hasPreparation"`
	AcceptsCounter bool   `json:"acceptsCounter"`
	DefaultTaxBps  int64  `json:"defaultTaxBps"`
}

type modifier struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceCents  int64  `json:"priceCents"`
	IsAvailable bool   `json:"isAvailable"`
}

type group struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	MinSelect int        `json:"minSelect"`
	MaxSelect int        `json:"maxSelect"`
	Modifiers []modifier `json:"modifiers"`
}

type product struct {
	ID             string  `json:"id"`
	CategoryID     string  `json:"categoryId"`
	Name           string  `json:"name"`
	PriceCents     int64   `json:"priceCents"`
	ImageKey       *string `json:"imageKey"`
	IsAvailable    bool    `json:"isAvailable"`
	ModifierGroups []group `json:"modifierGroups"`
}

type category struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	IsActive bool      `json:"isActive"`
	Products []product `json:"products"`
}

type point struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Kind        string `json:"kind"`
	Fulfillment string `json:"fulfillment"`
	IsActive    bool   `json:"isActive"`
	QRToken     string `json:"qrToken"`
	URL         string `json:"url"`
}

type themeT struct {
	Preset string `json:"preset"`
	Brand  string `json:"brand"`
	Layout string `json:"layout"`
}

type orderCreated struct {
	TrackingToken string `json:"trackingToken"`
	Number        int64  `json:"number"`
	Status        string `json:"status"`
	TotalCents    int64  `json:"totalCents"`
}

type item struct {
	Name           string   `json:"name"`
	Quantity       int64    `json:"quantity"`
	UnitPriceCents int64    `json:"unitPriceCents"`
	TotalCents     int64    `json:"totalCents"`
	Modifiers      []string `json:"modifiers"`
}

type tracking struct {
	Store struct {
		Name           string `json:"name"`
		HasPreparation bool   `json:"hasPreparation"`
	} `json:"store"`
	Theme   *themeT `json:"theme"`
	QRToken *string `json:"qrToken"`
	Number  int64   `json:"number"`
	Status  string  `json:"status"`
	Point   struct {
		Label       string `json:"label"`
		Kind        string `json:"kind"`
		Fulfillment string `json:"fulfillment"`
	} `json:"point"`
	CustomerName  string `json:"customerName"`
	Items         []item `json:"items"`
	SubtotalCents int64  `json:"subtotalCents"`
	TaxCents      int64  `json:"taxCents"`
	TipCents      int64  `json:"tipCents"`
	TotalCents    int64  `json:"totalCents"`
	ExpiresAt     string `json:"expiresAt"`
}

type boardOrder struct {
	ID            string `json:"id"`
	Number        int64  `json:"number"`
	Status        string `json:"status"`
	PointLabel    string `json:"pointLabel"`
	PointKind     string `json:"pointKind"`
	Fulfillment   string `json:"fulfillment"`
	CustomerName  string `json:"customerName"`
	PaymentMethod string `json:"paymentMethod"`
	Paid          bool   `json:"paid"`
	LatePayment   bool   `json:"latePayment"`
	Items         []item `json:"items"`
	TotalCents    int64  `json:"totalCents"`
	ExpiresAt     string `json:"expiresAt"`
}

type board struct {
	Orders         []boardOrder `json:"orders"`
	HasPreparation bool         `json:"hasPreparation"`
	ServerTime     string       `json:"serverTime"`
}

// flow guarda lo que cada paso deja para los siguientes.
type flow struct {
	c    *client
	r    *runner
	ctx  context.Context
	wait time.Duration

	slug, slugB string
	st          store
	catID       string
	prod        product // con opciones e imagen
	soldOut     product // agotado
	imageKey    string
	points      []point // Mesa 1..4
	token       string  // QR de Mesa 1
	modMedio    string
	modQueso    string

	cashSSE  *sseConn
	trackSSE *sseConn
	orderKey string
	created  orderCreated
	orderID  string

	p payState // pago por transferencia (pay.go)
}

// expect revisa la respuesta: sin error de red, el código HTTP y, si se pide, error.code.
func expect(r resp, status int, code string) error {
	if r.Err != nil {
		return fmt.Errorf("sin respuesta: %w", r.Err)
	}
	if r.Status != status {
		return fmt.Errorf("esperaba HTTP %d, llegó %s", status, r.summary())
	}
	if code != "" && r.errCode() != code {
		return fmt.Errorf("esperaba código %s, llegó %s", code, r.summary())
	}
	return nil
}

func (f *flow) get(path, slug string) resp {
	return f.c.do(f.ctx, http.MethodGet, path, nil, reqOpts{slug: slug})
}

func (f *flow) send(method, path, slug string, body any) resp {
	return f.c.do(f.ctx, method, path, body, reqOpts{slug: slug})
}

// postOrder crea un pedido. Si el límite de 10 por minuto salta (corridas
// seguidas), espera un minuto y reintenta una vez.
func (f *flow) postOrder(key string, body any) resp {
	h := map[string]string{}
	if key != "" {
		h["Idempotency-Key"] = key
	}
	r := f.c.do(f.ctx, http.MethodPost, "/api/public/orders", body, reqOpts{headers: h})
	if r.Status == http.StatusTooManyRequests {
		fmt.Println("  … RATE_LIMITED (10 pedidos/min): espero 61 s y reintento")
		select {
		case <-time.After(61 * time.Second):
		case <-f.ctx.Done():
			return r
		}
		r = f.c.do(f.ctx, http.MethodPost, "/api/public/orders", body, reqOpts{headers: h})
	}
	return r
}

func (f *flow) orderBody(items []map[string]any) map[string]any {
	return map[string]any{
		"qrToken":       f.token,
		"customerName":  "Smoke",
		"paymentMethod": "counter",
		"tip":           map[string]any{"kind": "none"},
		"notes":         "",
		"items":         items,
	}
}

func (f *flow) mainItems() []map[string]any {
	return []map[string]any{{
		"productId":   f.prod.ID,
		"modifierIds": []string{f.modMedio, f.modQueso},
		"quantity":    2,
		"notes":       "sin cebolla",
	}}
}

func (f *flow) run() {
	defer func() {
		if f.cashSSE != nil {
			f.cashSSE.Close()
		}
		if f.trackSSE != nil {
			f.trackSSE.Close()
		}
	}()
	if !f.health() {
		return // sin API no tiene sentido seguir
	}
	f.stores()
	f.themeSteps()
	f.catalogSteps()
	f.pointSteps()
	f.publicCatalog()
	f.orderSteps()
	f.lifecycle()
	f.errorSteps()
	f.r.info("16", "vencimiento a los 20 min", ownerOrders, "no verificado por tiempo")
	f.paySteps()
	f.plataformaSteps()
}

// 1. Salud (espera a que la API termine de reiniciar).
func (f *flow) health() bool {
	return f.r.step("1", "GET /api/health", ownerCoord, func() (string, error) {
		deadline := time.Now().Add(f.wait)
		var last resp
		for {
			last = f.get("/api/health", "")
			if last.Err == nil && last.Status == http.StatusOK {
				return "HTTP 200", nil
			}
			if time.Now().After(deadline) || f.ctx.Err() != nil {
				return "", fmt.Errorf("la API no responde tras %s: %s", f.wait, last.summary())
			}
			time.Sleep(2 * time.Second)
		}
	})
}

// 2 y 3. Locales.
func (f *flow) stores() {
	now := time.Now().Format("15:04:05")
	f.r.step("2", "POST /panel/stores (restaurant)", ownerOwner, func() (string, error) {
		r := f.send(http.MethodPost, "/api/panel/stores", "", map[string]any{"name": "Smoke " + now, "businessType": "restaurant"})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		var out struct {
			Slug string `json:"slug"`
		}
		if err := r.decode(&out); err != nil || out.Slug == "" {
			return r.summary(), fmt.Errorf("respuesta sin slug")
		}
		f.slug = out.Slug
		return "slug " + f.slug, nil
	})
	// Segundo local para probar aislamiento.
	f.r.step("2b", "POST /panel/stores (bar, para aislamiento)", ownerOwner, func() (string, error) {
		r := f.send(http.MethodPost, "/api/panel/stores", "", map[string]any{"name": "Smoke B " + now, "businessType": "bar"})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		var out struct {
			Slug string `json:"slug"`
		}
		_ = r.decode(&out)
		if out.Slug == "" || out.Slug == f.slug {
			return r.summary(), fmt.Errorf("slug vacío o repetido")
		}
		f.slugB = out.Slug
		return "slug " + f.slugB, nil
	})
	f.r.step("2c", "GET /panel/stores lista el local", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.get("/api/panel/stores", "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Stores []store `json:"stores"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		if !slices.ContainsFunc(out.Stores, func(s store) bool { return s.Slug == f.slug }) {
			return fmt.Sprintf("%d locales", len(out.Stores)), fmt.Errorf("no aparece %s", f.slug)
		}
		return fmt.Sprintf("%d locales", len(out.Stores)), nil
	})
	f.r.step("3", "GET /panel/store (valores iniciales de restaurant)", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.get("/api/panel/store", f.slug)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(&f.st); err != nil {
			return r.summary(), err
		}
		var bad []string
		if f.st.IsOpen {
			bad = append(bad, "arranca abierto (debe arrancar cerrado)")
		}
		if f.st.BusinessType != "restaurant" {
			bad = append(bad, "businessType="+f.st.BusinessType)
		}
		if !f.st.AcceptsTips || !f.st.HasPreparation {
			bad = append(bad, "restaurant debe tener propina y preparación")
		}
		if f.st.DefaultTaxBps != 800 {
			bad = append(bad, fmt.Sprintf("defaultTaxBps=%d (esperaba 800)", f.st.DefaultTaxBps))
		}
		if !f.st.AcceptsCounter {
			bad = append(bad, "acceptsCounter=false")
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return "cerrado, propina y preparación, 8 %", nil
	})
	f.r.step("3b", "PATCH /panel/store {isOpen:true}", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.send(http.MethodPatch, "/api/panel/store", f.slug, map[string]any{"isOpen": true})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var s store
		if err := r.decode(&s); err != nil {
			return r.summary(), err
		}
		if !s.IsOpen {
			return r.summary(), fmt.Errorf("sigue cerrado")
		}
		f.st = s
		return "abierto", nil
	})
	f.r.step("3c", "punto inicial \"Local\" (storefront, pickup)", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.get("/api/panel/service-points", f.slug)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Points []point `json:"points"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		if !slices.ContainsFunc(out.Points, func(p point) bool {
			return p.Label == "Local" && p.Kind == "storefront" && p.Fulfillment == "pickup"
		}) {
			return r.summary(), fmt.Errorf("no está el punto Local")
		}
		return "ok", nil
	})
	f.r.step("3d", "sin X-Store-Slug → 401 NO_STORE", ownerCoord, func() (string, error) {
		r := f.get("/api/panel/store", "")
		if err := expect(r, http.StatusUnauthorized, "NO_STORE"); err != nil {
			return "", err
		}
		r = f.get("/api/panel/store", "no-existe-"+uuid.NewString()[:8])
		return "", expect(r, http.StatusUnauthorized, "NO_STORE")
	})
}

// 4. Tema.
func (f *flow) themeSteps() {
	f.r.step("4", "PUT /panel/theme válido", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.send(http.MethodPut, "/api/panel/theme", f.slug, map[string]any{"preset": "horno", "brand": "#1f4e8c", "layout": "lista"})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var t themeT
		if err := r.decode(&t); err != nil {
			return r.summary(), err
		}
		if t.Preset != "horno" || t.Brand != "#1f4e8c" || t.Layout != "lista" {
			return r.summary(), fmt.Errorf("el tema devuelto no refleja lo enviado")
		}
		g := f.get("/api/panel/theme", f.slug)
		var t2 themeT
		if err := expect(g, http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("GET /panel/theme: %w", err)
		}
		_ = g.decode(&t2)
		if t2.Brand != "#1f4e8c" {
			return g.summary(), fmt.Errorf("GET /panel/theme no guarda el color")
		}
		return "horno #1f4e8c lista", nil
	})
	f.r.step("4b", "PUT /panel/theme contraste malo → 422 THEME_CONTRAST", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		// Gris medio: ni blanco ni casi negro encima llegan a 4,5:1.
		r := f.send(http.MethodPut, "/api/panel/theme", f.slug, map[string]any{"preset": "horno", "brand": "#777777"})
		if err := expect(r, http.StatusUnprocessableEntity, "THEME_CONTRAST"); err != nil {
			return "", err
		}
		pairs, _ := r.errDetails()["pairs"].([]any)
		if len(pairs) == 0 {
			return r.summary(), fmt.Errorf("falta details.pairs")
		}
		return fmt.Sprintf("%d par(es) fallan", len(pairs)), nil
	})
}

// 5 y 6. Catálogo e imágenes.
func (f *flow) catalogSteps() {
	f.r.step("5", "POST /panel/categories", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.send(http.MethodPost, "/api/panel/categories", f.slug, map[string]any{"name": "Platos"})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		var c category
		if err := r.decode(&c); err != nil || c.ID == "" {
			return r.summary(), fmt.Errorf("respuesta sin id")
		}
		f.catID = c.ID
		return "id " + c.ID[:8], nil
	})
	f.r.step("5b", "POST /panel/images (PNG generado)", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		body, err := fileBody("file", "foto.png", makePNG())
		if err != nil {
			return "", err
		}
		r := f.send(http.MethodPost, "/api/panel/images", f.slug, body)
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		var out struct {
			ImageKey string `json:"imageKey"`
		}
		_ = r.decode(&out)
		if !imageKeyRe.MatchString(out.ImageKey) {
			return r.summary(), fmt.Errorf("imageKey %q no es stores/<uuid>/<uuid>.jpg", out.ImageKey)
		}
		f.imageKey = out.ImageKey
		return out.ImageKey, nil
	})
	f.r.step("5c", "GET /public/images/{key} (JPEG, caché de 1 hora)", ownerOwner, func() (string, error) {
		if f.imageKey == "" {
			return "", skip("no hay imagen")
		}
		r := f.get("/api/public/images/"+f.imageKey, "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var bad []string
		if _, err := jpeg.Decode(bytes.NewReader(r.Body)); err != nil {
			bad = append(bad, "no es un JPEG válido")
		}
		// Las fotos de stores/ y events/ se guardan en caché máximo una hora, para
		// que lo que un admin elimina deje de verse pronto (contracts.md N2.8).
		if cc := r.Header.Get("Cache-Control"); strings.Contains(cc, "immutable") || !strings.Contains(cc, "max-age=3600") {
			bad = append(bad, "Cache-Control="+cc)
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return fmt.Sprintf("%d bytes", len(r.Body)), nil
	})
	f.r.step("5d", "POST /panel/products con imagen", ownerOwner, func() (string, error) {
		if f.catID == "" {
			return "", skip("no hay categoría")
		}
		in := map[string]any{"categoryId": f.catID, "name": "Hamburguesa smoke", "description": "Prueba",
			"priceCents": 2800000}
		if f.imageKey != "" {
			in["imageKey"] = f.imageKey
		}
		r := f.send(http.MethodPost, "/api/panel/products", f.slug, in)
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		if err := r.decode(&f.prod); err != nil || f.prod.ID == "" {
			return r.summary(), fmt.Errorf("respuesta sin id")
		}
		if f.imageKey != "" && (f.prod.ImageKey == nil || *f.prod.ImageKey != f.imageKey) {
			return r.summary(), fmt.Errorf("no guardó imageKey")
		}
		if !f.prod.IsAvailable {
			return r.summary(), fmt.Errorf("producto nuevo no disponible")
		}
		return "id " + f.prod.ID[:8], nil
	})
	f.r.step("5e", "PUT /panel/products/{id}/modifier-groups", ownerOwner, func() (string, error) {
		if f.prod.ID == "" {
			return "", skip("no hay producto")
		}
		in := map[string]any{"groups": []map[string]any{
			{"name": "Término", "minSelect": 1, "maxSelect": 1, "modifiers": []map[string]any{
				{"name": "Medio", "priceCents": 0}, {"name": "Bien asado", "priceCents": 0}}},
			{"name": "Adiciones", "minSelect": 0, "maxSelect": 2, "modifiers": []map[string]any{
				{"name": "Queso", "priceCents": 300000}, {"name": "Tocineta", "priceCents": 500000}}},
		}}
		r := f.send(http.MethodPut, "/api/panel/products/"+f.prod.ID+"/modifier-groups", f.slug, in)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var p product
		if err := r.decode(&p); err != nil {
			return r.summary(), err
		}
		for _, g := range p.ModifierGroups {
			for _, m := range g.Modifiers {
				switch m.Name {
				case "Medio":
					f.modMedio = m.ID
				case "Queso":
					f.modQueso = m.ID
				}
			}
		}
		if len(p.ModifierGroups) != 2 || f.modMedio == "" || f.modQueso == "" {
			return r.summary(), fmt.Errorf("los grupos devueltos no coinciden")
		}
		f.prod = p
		return "2 grupos, 4 opciones", nil
	})
	f.r.step("5f", "producto agotado (PATCH availability)", ownerOwner, func() (string, error) {
		if f.catID == "" {
			return "", skip("no hay categoría")
		}
		r := f.send(http.MethodPost, "/api/panel/products", f.slug,
			map[string]any{"categoryId": f.catID, "name": "Agotado smoke", "priceCents": 1000000})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		_ = r.decode(&f.soldOut)
		if f.soldOut.ID == "" {
			return r.summary(), fmt.Errorf("respuesta sin id")
		}
		r = f.send(http.MethodPatch, "/api/panel/products/"+f.soldOut.ID+"/availability", f.slug, map[string]any{"isAvailable": false})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var p product
		_ = r.decode(&p)
		if p.IsAvailable {
			return r.summary(), fmt.Errorf("sigue disponible")
		}
		return "ok", nil
	})
	f.r.step("5g", "GET /panel/catalog incluye ambos (agotado también)", ownerOwner, func() (string, error) {
		if f.prod.ID == "" {
			return "", skip("no hay producto")
		}
		r := f.get("/api/panel/catalog", f.slug)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Categories []category `json:"categories"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		found := map[string]bool{}
		for _, c := range out.Categories {
			for _, p := range c.Products {
				found[p.ID] = true
			}
		}
		if !found[f.prod.ID] || (f.soldOut.ID != "" && !found[f.soldOut.ID]) {
			return r.summary(), fmt.Errorf("faltan productos")
		}
		return fmt.Sprintf("%d categoría(s)", len(out.Categories)), nil
	})
	f.r.step("6", "POST /panel/images con texto → 422 INVALID_IMAGE", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		body, err := fileBody("file", "falsa.png", []byte("esto no es una imagen, solo texto"))
		if err != nil {
			return "", err
		}
		return "", expect(f.send(http.MethodPost, "/api/panel/images", f.slug, body), http.StatusUnprocessableEntity, "INVALID_IMAGE")
	})
}

// 7. Puntos QR.
func (f *flow) pointSteps() {
	f.r.step("7", "POST /panel/service-points Mesa 1 a 4", ownerOwner, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		r := f.send(http.MethodPost, "/api/panel/service-points", f.slug,
			map[string]any{"prefix": "Mesa", "from": 1, "to": 4, "kind": "table", "fulfillment": "serve"})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		var out struct {
			Points []point `json:"points"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		if len(out.Points) != 4 {
			return r.summary(), fmt.Errorf("esperaba 4 puntos, llegaron %d", len(out.Points))
		}
		f.points = out.Points
		for _, p := range out.Points {
			if p.Label == "Mesa 1" {
				f.token = p.QRToken
			}
			if p.QRToken == "" || !strings.HasSuffix(p.URL, "/m/"+p.QRToken) {
				return r.summary(), fmt.Errorf("punto %q sin token o url mal armada (%s)", p.Label, p.URL)
			}
		}
		if f.token == "" {
			return r.summary(), fmt.Errorf("no está \"Mesa 1\"")
		}
		return "4 puntos, url " + out.Points[0].URL[:strings.Index(out.Points[0].URL, "/m/")] + "/m/…", nil
	})
	f.r.step("7b", "etiqueta repetida → 409 LABEL_TAKEN", ownerOwner, func() (string, error) {
		if f.token == "" {
			return "", skip("no hay puntos")
		}
		r := f.send(http.MethodPost, "/api/panel/service-points", f.slug,
			map[string]any{"label": "Mesa 1", "kind": "table", "fulfillment": "serve"})
		return "", expect(r, http.StatusConflict, "LABEL_TAKEN")
	})
	f.r.step("7c", "GET qr.png es un PNG", ownerOwner, func() (string, error) {
		if len(f.points) == 0 {
			return "", skip("no hay puntos")
		}
		r := f.get("/api/panel/service-points/"+f.points[0].ID+"/qr.png", f.slug)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		img, err := png.Decode(bytes.NewReader(r.Body))
		if err != nil {
			return r.summary(), fmt.Errorf("no es PNG: %w", err)
		}
		b := img.Bounds()
		return fmt.Sprintf("%dx%d px", b.Dx(), b.Dy()), nil
	})
	f.r.step("7d", "regenerar invalida el token viejo", ownerOwner, func() (string, error) {
		var p *point
		for i := range f.points {
			if f.points[i].Label == "Mesa 4" {
				p = &f.points[i]
			}
		}
		if p == nil {
			return "", skip("no está Mesa 4")
		}
		old := p.QRToken
		if err := expect(f.get("/api/public/catalog/"+old, ""), http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("antes de regenerar el token no servía: %w", err)
		}
		r := f.send(http.MethodPost, "/api/panel/service-points/"+p.ID+"/regenerate", f.slug, nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var np point
		_ = r.decode(&np)
		if np.QRToken == "" || np.QRToken == old {
			return r.summary(), fmt.Errorf("el token no cambió")
		}
		if err := expect(f.get("/api/public/catalog/"+old, ""), http.StatusNotFound, ""); err != nil {
			return "", fmt.Errorf("token viejo: %w", err)
		}
		if err := expect(f.get("/api/public/catalog/"+np.QRToken, ""), http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("token nuevo: %w", err)
		}
		return "viejo 404, nuevo 200", nil
	})
}

// 8. Catálogo público.
func (f *flow) publicCatalog() {
	f.r.step("8", "GET /public/catalog/{token} muestra el producto", ownerOwner, func() (string, error) {
		if f.token == "" || f.prod.ID == "" {
			return "", skip("no hay QR o producto")
		}
		r := f.get("/api/public/catalog/"+f.token, "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Theme      themeT     `json:"theme"`
			Point      point      `json:"point"`
			Categories []category `json:"categories"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		var got *product
		for _, c := range out.Categories {
			for i := range c.Products {
				if c.Products[i].ID == f.prod.ID {
					got = &c.Products[i]
				}
			}
		}
		var bad []string
		if got == nil {
			bad = append(bad, "no aparece el producto")
		} else {
			if len(got.ModifierGroups) != 2 {
				bad = append(bad, fmt.Sprintf("%d grupos de opciones", len(got.ModifierGroups)))
			}
			if f.imageKey != "" && (got.ImageKey == nil || *got.ImageKey != f.imageKey) {
				bad = append(bad, "sin imageKey")
			}
		}
		if out.Theme.Brand != "#1f4e8c" {
			bad = append(bad, "tema sin el color guardado ("+out.Theme.Brand+")")
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return "producto, opciones, foto y tema", nil
	})
}

// 9 a 13. Pedido, idempotencia, caja en tiempo real y seguimiento.
func (f *flow) orderSteps() {
	f.r.step("9", "SSE de caja /panel/orders/stream → resync", ownerRealtime, func() (string, error) {
		if f.slug == "" {
			return "", skip("no hay local")
		}
		start := time.Now()
		s, r := f.c.openSSE(f.ctx, "/api/panel/orders/stream", f.slug)
		if s == nil {
			return "", fmt.Errorf("no abrió: %s", r.summary())
		}
		f.cashSSE = s
		if !strings.HasPrefix(s.ContentType, "text/event-stream") {
			return "", fmt.Errorf("Content-Type=%q", s.ContentType)
		}
		ev, ok := s.waitFor(sseBudget, "resync")
		if !ok {
			return "", fmt.Errorf("no llegó resync en %s (%s)", sseBudget, s.state())
		}
		return fmt.Sprintf("resync en %d ms", ev.At.Sub(start).Milliseconds()), nil
	})

	var postAt time.Time
	f.r.step("10", "POST /public/orders → 201", ownerOrders, func() (string, error) {
		if f.token == "" || f.modQueso == "" {
			return "", skip("no hay QR o producto con opciones")
		}
		f.orderKey = uuid.NewString()
		if f.cashSSE != nil {
			f.cashSSE.drain()
		}
		postAt = time.Now()
		r := f.postOrder(f.orderKey, f.orderBody(f.mainItems()))
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		if err := r.decode(&f.created); err != nil || f.created.TrackingToken == "" || f.created.Number == 0 {
			return r.summary(), fmt.Errorf("respuesta incompleta")
		}
		want := int64((2800000 + 300000) * 2)
		if f.created.TotalCents != want || f.created.Status != "awaiting_payment" {
			return r.summary(), fmt.Errorf("esperaba total %d y awaiting_payment", want)
		}
		return fmt.Sprintf("pedido #%d, total %d", f.created.Number, f.created.TotalCents), nil
	})
	f.r.step("10b", "repetir con la misma Idempotency-Key → 200 mismo pedido", ownerOrders, func() (string, error) {
		if f.created.TrackingToken == "" {
			return "", skip("no hay pedido")
		}
		r := f.postOrder(f.orderKey, f.orderBody(f.mainItems()))
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var again orderCreated
		_ = r.decode(&again)
		if again != f.created {
			return r.summary(), fmt.Errorf("respuesta distinta a la primera")
		}
		return fmt.Sprintf("#%d", again.Number), nil
	})
	f.r.step("11", "SSE de caja recibe `order` en < 2 s", ownerRealtime, func() (string, error) {
		if f.cashSSE == nil || postAt.IsZero() {
			return "", skip("no hay SSE de caja o pedido")
		}
		// Se espera hasta 5 s después del POST para medir aunque se pase de 2 s.
		ev, ok := f.cashSSE.waitFor(max(time.Until(postAt.Add(5*time.Second)), 100*time.Millisecond), "order")
		if !ok {
			return "", fmt.Errorf("no llegó evento order (%s)", f.cashSSE.state())
		}
		d := ev.At.Sub(postAt)
		detail := fmt.Sprintf("%d ms, data %s", d.Milliseconds(), ev.Data)
		if d > sseBudget {
			return detail, fmt.Errorf("tardó %d ms (> 2 s)", d.Milliseconds())
		}
		return detail, nil
	})
	f.r.step("12", "GET /panel/orders muestra el pedido con su mesa", ownerOrders, func() (string, error) {
		if f.created.Number == 0 {
			return "", skip("no hay pedido")
		}
		o, b, r, err := f.boardOrder(f.slug)
		if err != nil {
			return "", err
		}
		if o == nil {
			return r.summary(), fmt.Errorf("el pedido #%d no aparece", f.created.Number)
		}
		f.orderID = o.ID
		var bad []string
		if o.PointLabel != "Mesa 1" {
			bad = append(bad, "pointLabel="+o.PointLabel)
		}
		if o.Status != "awaiting_payment" || o.Paid || o.PaymentMethod != "counter" {
			bad = append(bad, fmt.Sprintf("status=%s paid=%v method=%s", o.Status, o.Paid, o.PaymentMethod))
		}
		if o.TotalCents != f.created.TotalCents || len(o.Items) != 1 || len(o.Items[0].Modifiers) != 2 {
			bad = append(bad, "total o ítems no coinciden")
		}
		if !b.HasPreparation || b.ServerTime == "" {
			bad = append(bad, "hasPreparation/serverTime")
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return fmt.Sprintf("#%d Mesa 1, %s", o.Number, o.Status), nil
	})
	f.r.step("13", "GET /public/orders/{tracking} (totales e impuesto)", ownerOrders, func() (string, error) {
		if f.created.TrackingToken == "" {
			return "", skip("no hay pedido")
		}
		t, r, err := f.tracking()
		if err != nil {
			return "", err
		}
		line := int64((2800000 + 300000) * 2)
		wantTax := line - roundPeso(line*10000, 10000+f.st.DefaultTaxBps)
		var bad []string
		if t.Number != f.created.Number || t.Status != "awaiting_payment" {
			bad = append(bad, fmt.Sprintf("number=%d status=%s", t.Number, t.Status))
		}
		if t.Point.Label != "Mesa 1" || t.Point.Fulfillment != "serve" {
			bad = append(bad, "point="+t.Point.Label+"/"+t.Point.Fulfillment)
		}
		if t.SubtotalCents != line || t.TotalCents != line || t.TipCents != 0 {
			bad = append(bad, fmt.Sprintf("subtotal=%d total=%d tip=%d", t.SubtotalCents, t.TotalCents, t.TipCents))
		}
		if t.TaxCents != wantTax {
			bad = append(bad, fmt.Sprintf("tax=%d (esperaba %d)", t.TaxCents, wantTax))
		}
		if t.Theme == nil || t.Theme.Brand == "" || t.QRToken == nil || *t.QRToken != f.token || t.ExpiresAt == "" {
			bad = append(bad, "faltan theme, qrToken o expiresAt")
		}
		if len(bad) > 0 {
			return r.summary(), fmt.Errorf("%s", strings.Join(bad, "; "))
		}
		return fmt.Sprintf("total %d, impuesto %d", t.TotalCents, t.TaxCents), nil
	})
	f.r.step("13b", "SSE de seguimiento → resync", ownerRealtime, func() (string, error) {
		if f.created.TrackingToken == "" {
			return "", skip("no hay pedido")
		}
		start := time.Now()
		s, r := f.c.openSSE(f.ctx, "/api/public/orders/"+f.created.TrackingToken+"/stream", "")
		if s == nil {
			return "", fmt.Errorf("no abrió: %s", r.summary())
		}
		f.trackSSE = s
		if !strings.HasPrefix(s.ContentType, "text/event-stream") {
			return "", fmt.Errorf("Content-Type=%q", s.ContentType)
		}
		ev, ok := s.waitFor(sseBudget, "resync")
		if !ok {
			return "", fmt.Errorf("no llegó resync (%s)", s.state())
		}
		return fmt.Sprintf("resync en %d ms", ev.At.Sub(start).Milliseconds()), nil
	})
}

// 14. Caja lleva el pedido hasta entregado; el seguimiento se entera de cada paso.
func (f *flow) lifecycle() {
	steps := []struct {
		id, name, path string
		body           any
		want           string
	}{
		{"14a", "confirm-cash → received", "/confirm-cash", nil, "received"},
		{"14b", "transition → preparing", "/transition", map[string]any{"to": "preparing"}, "preparing"},
		{"14c", "transition → ready", "/transition", map[string]any{"to": "ready"}, "ready"},
		{"14d", "transition → delivered", "/transition", map[string]any{"to": "delivered"}, "delivered"},
	}
	for _, s := range steps {
		ok := f.r.step(s.id, s.name, ownerOrders, func() (string, error) {
			if f.orderID == "" {
				return "", skip("no hay pedido en caja")
			}
			if f.trackSSE != nil {
				f.trackSSE.drain()
			}
			r := f.send(http.MethodPost, "/api/panel/orders/"+f.orderID+s.path, f.slug, s.body)
			if err := expect(r, http.StatusOK, ""); err != nil {
				return "", err
			}
			var o boardOrder
			_ = r.decode(&o)
			if o.Status != s.want {
				return r.summary(), fmt.Errorf("status=%s", o.Status)
			}
			if s.want == "received" && !o.Paid {
				return r.summary(), fmt.Errorf("paid=false tras confirmar pago")
			}
			t, tr, err := f.tracking()
			if err != nil {
				return "", fmt.Errorf("seguimiento: %w", err)
			}
			if t.Status != s.want {
				return tr.summary(), fmt.Errorf("el seguimiento dice %s", t.Status)
			}
			return "caja y seguimiento en " + s.want, nil
		})
		f.r.step(s.id+"'", "SSE de seguimiento recibe "+s.want, ownerRealtime, func() (string, error) {
			if !ok {
				return "", skip("la acción %s no pasó", s.id)
			}
			if f.trackSSE == nil {
				return "", skip("no hay SSE de seguimiento")
			}
			ev, got := f.trackSSE.waitFor(sseBudget, "order")
			if !got {
				return "", fmt.Errorf("no llegó evento order en %s (%s)", sseBudget, f.trackSSE.state())
			}
			return "data " + ev.Data, nil
		})
	}
}

// 15. Errores principales y aislamiento.
func (f *flow) errorSteps() {
	f.r.step("15a", "transición inválida → 409 INVALID_TRANSITION", ownerOrders, func() (string, error) {
		if f.orderID == "" {
			return "", skip("no hay pedido")
		}
		r := f.send(http.MethodPost, "/api/panel/orders/"+f.orderID+"/transition", f.slug, map[string]any{"to": "preparing"})
		if err := expect(r, http.StatusConflict, "INVALID_TRANSITION"); err != nil {
			return "", err
		}
		d := r.errDetails()
		if d["from"] == nil || d["to"] == nil {
			return r.summary(), fmt.Errorf("faltan details.from/to")
		}
		return fmt.Sprintf("%v → %v", d["from"], d["to"]), nil
	})
	f.r.step("15b", "confirm-cash otra vez → 409 ALREADY_PAID", ownerOrders, func() (string, error) {
		if f.orderID == "" {
			return "", skip("no hay pedido")
		}
		return "", expect(f.send(http.MethodPost, "/api/panel/orders/"+f.orderID+"/confirm-cash", f.slug, nil), http.StatusConflict, "ALREADY_PAID")
	})
	f.r.step("15c", "cancelar received sin motivo → 422, con motivo → cancelled", ownerOrders, func() (string, error) {
		if f.token == "" || f.prod.ID == "" {
			return "", skip("no hay QR o producto")
		}
		r := f.postOrder(uuid.NewString(), f.orderBody([]map[string]any{{"productId": f.prod.ID, "modifierIds": []string{f.modMedio}, "quantity": 1}}))
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", fmt.Errorf("segundo pedido: %w", err)
		}
		var oc orderCreated
		_ = r.decode(&oc)
		o, _, br, err := f.boardOrderNumber(f.slug, oc.Number)
		if err != nil {
			return "", fmt.Errorf("tablero: %w", err)
		}
		if o == nil {
			return br.summary(), fmt.Errorf("el segundo pedido #%d no está en caja", oc.Number)
		}
		if err := expect(f.send(http.MethodPost, "/api/panel/orders/"+o.ID+"/confirm-cash", f.slug, nil), http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("confirm-cash: %w", err)
		}
		if err := expect(f.send(http.MethodPost, "/api/panel/orders/"+o.ID+"/transition", f.slug, map[string]any{"to": "cancelled"}),
			http.StatusUnprocessableEntity, "REASON_REQUIRED"); err != nil {
			return "", err
		}
		r = f.send(http.MethodPost, "/api/panel/orders/"+o.ID+"/transition", f.slug, map[string]any{"to": "cancelled", "reason": "Prueba smoke"})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var c boardOrder
		_ = r.decode(&c)
		if c.Status != "cancelled" {
			return r.summary(), fmt.Errorf("status=%s", c.Status)
		}
		return fmt.Sprintf("#%d cancelado", oc.Number), nil
	})
	f.r.step("15d", "producto agotado → 409 PRODUCT_UNAVAILABLE", ownerOrders, func() (string, error) {
		if f.token == "" || f.soldOut.ID == "" {
			return "", skip("no hay producto agotado")
		}
		r := f.postOrder(uuid.NewString(), f.orderBody([]map[string]any{{"productId": f.soldOut.ID, "modifierIds": []string{}, "quantity": 1}}))
		if err := expect(r, http.StatusConflict, "PRODUCT_UNAVAILABLE"); err != nil {
			return "", err
		}
		ids, _ := r.errDetails()["productIds"].([]any)
		if !slices.Contains(ids, any(f.soldOut.ID)) {
			return r.summary(), fmt.Errorf("details.productIds no trae el agotado")
		}
		return "ok", nil
	})
	f.r.step("15e", "sin Idempotency-Key → 400 IDEMPOTENCY_KEY_REQUIRED", ownerOrders, func() (string, error) {
		if f.token == "" {
			return "", skip("no hay QR")
		}
		return "", expect(f.postOrder("", f.orderBody(f.mainItems())), http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED")
	})
	f.r.step("15f", "campo desconocido → 400 INVALID_REQUEST", ownerOrders, func() (string, error) {
		if f.token == "" {
			return "", skip("no hay QR")
		}
		b := f.orderBody(f.mainItems())
		b["totalCents"] = 1
		return "", expect(f.postOrder(uuid.NewString(), b), http.StatusBadRequest, "INVALID_REQUEST")
	})
	f.r.step("15g", "pago online → 422 PAYMENT_METHOD_UNAVAILABLE", ownerOrders, func() (string, error) {
		if f.token == "" {
			return "", skip("no hay QR")
		}
		b := f.orderBody(f.mainItems())
		b["paymentMethod"] = "online"
		return "", expect(f.postOrder(uuid.NewString(), b), http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE")
	})
	f.r.step("15h", "aislamiento: el local B no ve ni toca el pedido de A", ownerOrders, func() (string, error) {
		if f.slugB == "" || f.orderID == "" {
			return "", skip("no hay local B o pedido")
		}
		o, _, r, err := f.boardOrderNumber(f.slugB, f.created.Number)
		if err != nil {
			return "", fmt.Errorf("tablero de B: %w", err)
		}
		if o != nil && o.ID == f.orderID {
			return r.summary(), fmt.Errorf("el local B ve el pedido de A")
		}
		a := f.send(http.MethodPost, "/api/panel/orders/"+f.orderID+"/transition", f.slugB, map[string]any{"to": "cancelled", "reason": "x"})
		if a.Err != nil || a.Status < 400 {
			return a.summary(), fmt.Errorf("el local B pudo actuar sobre el pedido de A")
		}
		return fmt.Sprintf("B: tablero sin el pedido; acción → HTTP %d %s", a.Status, a.errCode()), nil
	})
	f.r.step("15i", "aislamiento: el local B no toca el catálogo ni los QR de A", ownerOwner, func() (string, error) {
		if f.slugB == "" || f.prod.ID == "" || len(f.points) == 0 {
			return "", skip("no hay local B, producto o puntos")
		}
		var leaks []string
		for _, c := range []struct {
			name   string
			method string
			path   string
			body   any
		}{
			{"PATCH producto", http.MethodPatch, "/api/panel/products/" + f.prod.ID, map[string]any{"name": "Hackeado"}},
			{"availability", http.MethodPatch, "/api/panel/products/" + f.prod.ID + "/availability", map[string]any{"isAvailable": false}},
			{"qr.png", http.MethodGet, "/api/panel/service-points/" + f.points[0].ID + "/qr.png", nil},
			{"regenerar", http.MethodPost, "/api/panel/service-points/" + f.points[0].ID + "/regenerate", nil},
		} {
			r := f.send(c.method, c.path, f.slugB, c.body)
			if r.Err != nil || r.Status < 400 {
				leaks = append(leaks, fmt.Sprintf("%s → %s", c.name, r.summary()))
			}
		}
		r := f.get("/api/panel/catalog", f.slugB)
		if strings.Contains(string(r.Body), f.prod.ID) {
			leaks = append(leaks, "GET /panel/catalog de B incluye el producto de A")
		}
		if len(leaks) > 0 {
			return "", fmt.Errorf("%s", strings.Join(leaks, "; "))
		}
		return "4 intentos rechazados", nil
	})
	f.r.step("15j", "local cerrado → 409 STORE_CLOSED", ownerOrders, func() (string, error) {
		if f.token == "" || f.slug == "" {
			return "", skip("no hay QR")
		}
		if err := expect(f.send(http.MethodPatch, "/api/panel/store", f.slug, map[string]any{"isOpen": false}), http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("cerrar el local [owner-backend]: %w", err)
		}
		return "", expect(f.postOrder(uuid.NewString(), f.orderBody(f.mainItems())), http.StatusConflict, "STORE_CLOSED")
	})
}

func (f *flow) tracking() (tracking, resp, error) {
	var t tracking
	r := f.get("/api/public/orders/"+f.created.TrackingToken, "")
	if err := expect(r, http.StatusOK, ""); err != nil {
		return t, r, err
	}
	if err := r.decode(&t); err != nil {
		return t, r, err
	}
	return t, r, nil
}

func (f *flow) boardOrder(slug string) (*boardOrder, board, resp, error) {
	return f.boardOrderNumber(slug, f.created.Number)
}

func (f *flow) boardOrderNumber(slug string, number int64) (*boardOrder, board, resp, error) {
	var b board
	r := f.get("/api/panel/orders", slug)
	if err := expect(r, http.StatusOK, ""); err != nil {
		return nil, b, r, err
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

// roundPeso es redondeoPeso(n/d) de contracts.md: múltiplo de 100 más cercano, mitades hacia arriba.
func roundPeso(n, d int64) int64 {
	return (2*n + 100*d) / (200 * d) * 100
}

// makePNG genera una foto de prueba de 64×48 con un degradado.
func makePNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(y * 5), B: 120, A: 255}) //nolint:gosec // valores < 256
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

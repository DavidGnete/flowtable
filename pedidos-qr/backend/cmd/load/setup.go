package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Formas mínimas de contracts.md.
type modifier struct {
	ID         string `json:"id"`
	PriceCents int64  `json:"priceCents"`
}

type group struct {
	MinSelect int        `json:"minSelect"`
	MaxSelect int        `json:"maxSelect"`
	Modifiers []modifier `json:"modifiers"`
}

type product struct {
	ID             string  `json:"id"`
	PriceCents     int64   `json:"priceCents"`
	IsAvailable    bool    `json:"isAvailable"`
	ModifierGroups []group `json:"modifierGroups"`
}

type point struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	QRToken string `json:"qrToken"`
}

type orderCreated struct {
	TrackingToken string `json:"trackingToken"`
	Number        int64  `json:"number"`
	Status        string `json:"status"`
	TotalCents    int64  `json:"totalCents"`
}

type tracking struct {
	Number     int64  `json:"number"`
	Status     string `json:"status"`
	TotalCents int64  `json:"totalCents"`
}

type boardOrder struct {
	ID           string `json:"id"`
	Number       int64  `json:"number"`
	Status       string `json:"status"`
	CustomerName string `json:"customerName"`
	PointLabel   string `json:"pointLabel"`
	TotalCents   int64  `json:"totalCents"`
}

type board struct {
	Orders         []boardOrder `json:"orders"`
	HasPreparation bool         `json:"hasPreparation"`
}

// testStore es un local creado para la prueba.
type testStore struct {
	idx    int
	slug   string
	tag    string // va en el nombre del cliente: así la caja detecta pedidos ajenos
	points []point
}

// expect falla si la respuesta no trae ese código.
func expect(r resp, status int) error {
	if r.Err != nil || r.Status != status {
		return fmt.Errorf("esperaba HTTP %d, llegó %s", status, r.summary())
	}
	return nil
}

// createStore arma un local completo: catálogo con opciones, puntos QR y abierto.
func createStore(ctx context.Context, c *client, run string, idx, points int) (*testStore, error) {
	r := c.do(ctx, http.MethodPost, "/api/panel/stores", map[string]any{
		"name": fmt.Sprintf("Carga %s L%02d", run, idx), "businessType": "restaurant",
	}, who{})
	if err := expect(r, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("crear local: %w", err)
	}
	var created struct {
		Slug string `json:"slug"`
	}
	if err := r.decode(&created); err != nil {
		return nil, err
	}
	s := &testStore{idx: idx, slug: created.Slug, tag: fmt.Sprintf("L%02d", idx)}
	w := who{slug: s.slug}

	r = c.do(ctx, http.MethodPost, "/api/panel/categories", map[string]any{"name": "Carta"}, w)
	if err := expect(r, http.StatusCreated); err != nil {
		return nil, fmt.Errorf("categoría: %w", err)
	}
	var cat struct {
		ID string `json:"id"`
	}
	if err := r.decode(&cat); err != nil {
		return nil, err
	}

	products := []struct {
		name  string
		price int64
		mods  bool
	}{
		{"Hamburguesa", 2800000, true},
		{"Pizza personal", 2200000, true},
		{"Limonada", 800000, false},
		{"Papas", 900000, false},
		{"Postre", 1200000, false},
		{"Café", 500000, false},
	}
	for _, p := range products {
		r = c.do(ctx, http.MethodPost, "/api/panel/products", map[string]any{
			"categoryId": cat.ID, "name": p.name, "priceCents": p.price,
		}, w)
		if err := expect(r, http.StatusCreated); err != nil {
			return nil, fmt.Errorf("producto: %w", err)
		}
		if !p.mods {
			continue
		}
		var prod product
		if err := r.decode(&prod); err != nil {
			return nil, err
		}
		r = c.do(ctx, http.MethodPut, "/api/panel/products/"+prod.ID+"/modifier-groups", map[string]any{
			"groups": []map[string]any{
				{"name": "Término", "minSelect": 1, "maxSelect": 1, "modifiers": []map[string]any{
					{"name": "Medio", "priceCents": 0}, {"name": "Bien asado", "priceCents": 0}}},
				{"name": "Adiciones", "minSelect": 0, "maxSelect": 2, "modifiers": []map[string]any{
					{"name": "Queso", "priceCents": 300000}, {"name": "Tocineta", "priceCents": 500000}}},
			},
		}, w)
		if err := expect(r, http.StatusOK); err != nil {
			return nil, fmt.Errorf("opciones: %w", err)
		}
	}

	for from := 1; from <= points; from += 100 {
		to := min(from+99, points)
		r = c.do(ctx, http.MethodPost, "/api/panel/service-points", map[string]any{
			"prefix": "Mesa", "from": from, "to": to, "kind": "table", "fulfillment": "serve",
		}, w)
		if err := expect(r, http.StatusCreated); err != nil {
			return nil, fmt.Errorf("puntos QR: %w", err)
		}
		var out struct {
			Points []point `json:"points"`
		}
		if err := r.decode(&out); err != nil {
			return nil, err
		}
		s.points = append(s.points, out.Points...)
	}

	r = c.do(ctx, http.MethodPatch, "/api/panel/store", map[string]any{"isOpen": true}, w)
	if err := expect(r, http.StatusOK); err != nil {
		return nil, fmt.Errorf("abrir local: %w", err)
	}
	return s, nil
}

// waitHealth espera a que la API responda.
func waitHealth(ctx context.Context, c *client, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		r := c.do(ctx, http.MethodGet, "/api/health", nil, who{})
		if r.Err == nil && r.Status == http.StatusOK {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("la API no responde: %s", r.summary())
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

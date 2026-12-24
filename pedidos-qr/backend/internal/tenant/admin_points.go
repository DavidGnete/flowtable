package tenant

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"

	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// Límites de los puntos QR.
const (
	maxPointLabel  = 40
	maxPointsBatch = 100
	qrSizePx       = 512
)

// labelConstraint es la restricción UNIQUE (store_id, label) de service_points.
const labelConstraint = "service_points_store_id_label_key"

// AdminPoint es un punto QR en el panel (contracts.md, Point).
type AdminPoint struct {
	ID          uuid.UUID `json:"id"`
	Label       string    `json:"label"`
	Kind        string    `json:"kind"`
	Fulfillment string    `json:"fulfillment"`
	IsActive    bool      `json:"isActive"`
	QRToken     string    `json:"qrToken"`
	URL         string    `json:"url"`
}

func (h *adminHandler) point(row tenantdb.AdminGetServicePointRow) AdminPoint {
	return AdminPoint{
		ID: row.ID, Label: row.Label, Kind: string(row.Kind), Fulfillment: string(row.Fulfillment),
		IsActive: row.IsActive, QRToken: row.QrToken, URL: h.publicBaseURL + "/m/" + row.QrToken,
	}
}

var errPointNotFound = errors.New("service point not found")

func (h *adminHandler) listPoints(w http.ResponseWriter, r *http.Request) {
	sid, ok := storeID(w, r)
	if !ok {
		return
	}
	out := []AdminPoint{}
	err := db.WithTenant(r.Context(), h.pool, sid, func(tx pgx.Tx) error {
		rows, err := tenantdb.New(tx).AdminListServicePoints(r.Context())
		for _, p := range rows {
			out = append(out, h.point(tenantdb.AdminGetServicePointRow(p)))
		}
		return err
	})
	if err != nil {
		h.internal(w, r, "list points", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"points": out})
}

type createPointsInput struct {
	Label       *string `json:"label"`
	Prefix      *string `json:"prefix"`
	From        *int    `json:"from"`
	To          *int    `json:"to"`
	Kind        string  `json:"kind"`
	Fulfillment string  `json:"fulfillment"`
}

func validKind(k string) bool {
	switch tenantdb.PointKind(k) {
	case tenantdb.PointKindTable, tenantdb.PointKindBar, tenantdb.PointKindCounter, tenantdb.PointKindStorefront:
		return true
	}
	return false
}

func validFulfillment(f string) bool {
	return f == string(tenantdb.FulfillmentServe) || f == string(tenantdb.FulfillmentPickup)
}

func (h *adminHandler) createPoints(w http.ResponseWriter, r *http.Request) {
	sid, ok := storeID(w, r)
	if !ok {
		return
	}
	var in createPointsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validKind(in.Kind) {
		invalid(w, "kind", "Elige qué tipo de punto es: mesa, barra, mostrador o local.")
		return
	}
	if !validFulfillment(in.Fulfillment) {
		invalid(w, "fulfillment", "Elige si el pedido se lleva al cliente o se recoge.")
		return
	}

	var labels []string
	switch {
	case in.Prefix != nil:
		prefix, ok := cleanText(*in.Prefix, maxPointLabel-6)
		if !ok {
			invalid(w, "prefix", "Escribe el nombre de los puntos, por ejemplo «Mesa».")
			return
		}
		if in.From == nil || in.To == nil || *in.From < 1 || *in.To < *in.From {
			invalid(w, "from", "Revisa los números: «desde» debe ser 1 o más y no mayor que «hasta».")
			return
		}
		if *in.To-*in.From+1 > maxPointsBatch {
			invalid(w, "to", "Puedes crear hasta 100 puntos a la vez.")
			return
		}
		if *in.To > 99999 {
			invalid(w, "to", "El número es demasiado grande.")
			return
		}
		for n := *in.From; n <= *in.To; n++ {
			labels = append(labels, prefix+" "+strconv.Itoa(n))
		}
	case in.Label != nil:
		label, ok := cleanText(*in.Label, maxPointLabel)
		if !ok {
			invalid(w, "label", "Escribe el nombre del punto (máximo 40 caracteres).")
			return
		}
		labels = []string{label}
	default:
		invalid(w, "label", "Escribe el nombre del punto.")
		return
	}

	out := make([]AdminPoint, 0, len(labels))
	var taken []string
	err := db.WithTenant(r.Context(), h.pool, sid, func(tx pgx.Tx) error {
		q := tenantdb.New(tx)
		var err error
		if taken, err = q.AdminTakenLabels(r.Context(), labels); err != nil || len(taken) > 0 {
			return err
		}
		for _, l := range labels {
			p, err := q.AdminCreateServicePoint(r.Context(), tenantdb.AdminCreateServicePointParams{
				Label: l, Kind: tenantdb.PointKind(in.Kind),
				Fulfillment: tenantdb.Fulfillment(in.Fulfillment), QrToken: NewToken(),
			})
			if err != nil {
				return err
			}
			out = append(out, h.point(tenantdb.AdminGetServicePointRow(p)))
		}
		return nil
	})
	if len(taken) > 0 || isUniqueViolation(err, labelConstraint) {
		writeLabelTaken(w, taken)
		return
	}
	if err != nil {
		h.internal(w, r, "create points", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"points": out})
}

func writeLabelTaken(w http.ResponseWriter, labels []string) {
	if labels == nil {
		labels = []string{}
	}
	writeErrorDetails(w, http.StatusConflict, "LABEL_TAKEN",
		"Ya tienes un punto con ese nombre. Usa otro.", map[string]any{"labels": labels})
}

func (h *adminHandler) patchPoint(w http.ResponseWriter, r *http.Request) {
	sid, ok := storeID(w, r)
	if !ok {
		return
	}
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		writePointNotFound(w)
		return
	}
	var in struct {
		Label    *string `json:"label"`
		IsActive *bool   `json:"isActive"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Label != nil {
		label, ok := cleanText(*in.Label, maxPointLabel)
		if !ok {
			invalid(w, "label", "Escribe el nombre del punto (máximo 40 caracteres).")
			return
		}
		in.Label = &label
	}
	var out AdminPoint
	err := db.WithTenant(r.Context(), h.pool, sid, func(tx pgx.Tx) error {
		p, err := tenantdb.New(tx).AdminUpdateServicePoint(r.Context(), tenantdb.AdminUpdateServicePointParams{
			ID: id, Label: in.Label, IsActive: in.IsActive,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errPointNotFound
		}
		out = h.point(tenantdb.AdminGetServicePointRow(p))
		return err
	})
	switch {
	case errors.Is(err, errPointNotFound):
		writePointNotFound(w)
	case isUniqueViolation(err, labelConstraint):
		writeLabelTaken(w, []string{*in.Label})
	case err != nil:
		h.internal(w, r, "update point", err)
	default:
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

func (h *adminHandler) regeneratePoint(w http.ResponseWriter, r *http.Request) {
	sid, ok := storeID(w, r)
	if !ok {
		return
	}
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		writePointNotFound(w)
		return
	}
	p, err := RegenerateQR(r.Context(), h.pool, sid, id)
	switch {
	case errors.Is(err, ErrNotFound):
		writePointNotFound(w)
	case err != nil:
		h.internal(w, r, "regenerate point", err)
	default:
		httpx.WriteJSON(w, http.StatusOK, h.point(p))
	}
}

// RegenerateQR le da un token nuevo al punto: el QR viejo deja de servir.
func RegenerateQR(ctx context.Context, pool db.Beginner, storeID, pointID uuid.UUID) (tenantdb.AdminGetServicePointRow, error) {
	var out tenantdb.AdminGetServicePointRow
	err := db.WithTenant(ctx, pool, storeID, func(tx pgx.Tx) error {
		p, err := tenantdb.New(tx).AdminSetServicePointToken(ctx, tenantdb.AdminSetServicePointTokenParams{
			ID: pointID, QrToken: NewToken(),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		out = tenantdb.AdminGetServicePointRow(p)
		return err
	})
	return out, err
}

func (h *adminHandler) pointQR(w http.ResponseWriter, r *http.Request) {
	sid, ok := storeID(w, r)
	if !ok {
		return
	}
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		writePointNotFound(w)
		return
	}
	var p tenantdb.AdminGetServicePointRow
	err := db.WithTenant(r.Context(), h.pool, sid, func(tx pgx.Tx) error {
		var err error
		p, err = tenantdb.New(tx).AdminGetServicePoint(r.Context(), id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writePointNotFound(w)
		return
	}
	if err != nil {
		h.internal(w, r, "get point", err)
		return
	}
	png, err := qrcode.Encode(h.point(p).URL, qrcode.Medium, qrSizePx)
	if err != nil {
		h.internal(w, r, "encode qr", err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	// El token puede cambiar (regenerar): no se guarda en caché.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(png)
}

func writePointNotFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "POINT_NOT_FOUND", "No encontramos ese punto QR.")
}

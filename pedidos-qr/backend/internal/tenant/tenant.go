// Package tenant resuelve a qué local pertenece cada petición y guarda los
// datos del local. Es el único módulo, junto con auth, que consulta stores.
package tenant

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/tenant/tenantdb"
	"pedidos-qr/backend/internal/tenant/theme"
)

// ErrNotFound indica un QR o un local que no existe, está inactivo o no se
// puede mostrar. Hacia afuera siempre se responde igual, sin dar pistas.
var ErrNotFound = errors.New("tenant: not found")

// Los tokens de QR y de seguimiento son 128 bits aleatorios en base64url.
var tokenFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

// ValidToken comprueba el formato sin tocar la base.
func ValidToken(s string) bool { return tokenFormat.MatchString(s) }

// NewToken genera un token de 128 bits aleatorios en base64url (22 caracteres).
func NewToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read nunca devuelve error desde Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

// QRTarget es el local y el punto de un QR.
type QRTarget struct {
	StoreID        uuid.UUID
	ServicePointID uuid.UUID
}

// ResolveQR traduce un token de QR al local y punto. Es la única entrada
// pública que cruza locales (función resolve_qr de la base).
func ResolveQR(ctx context.Context, db tenantdb.DBTX, token string) (QRTarget, error) {
	if !ValidToken(token) {
		return QRTarget{}, ErrNotFound
	}
	row, err := tenantdb.New(db).ResolveQR(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return QRTarget{}, ErrNotFound
	}
	if err != nil {
		return QRTarget{}, fmt.Errorf("resolve qr: %w", err)
	}
	return QRTarget{StoreID: row.StoreID, ServicePointID: row.ServicePointID}, nil
}

// TrackingTarget es el local y el pedido de un token de seguimiento.
type TrackingTarget struct {
	StoreID uuid.UUID
	OrderID uuid.UUID
}

// ResolveTracking traduce un token de seguimiento al local y pedido
// (función resolve_tracking de la base). Igual que ResolveQR, no da pistas.
func ResolveTracking(ctx context.Context, db tenantdb.DBTX, token string) (TrackingTarget, error) {
	if !ValidToken(token) {
		return TrackingTarget{}, ErrNotFound
	}
	row, err := tenantdb.New(db).ResolveTracking(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return TrackingTarget{}, ErrNotFound
	}
	if err != nil {
		return TrackingTarget{}, fmt.Errorf("resolve tracking: %w", err)
	}
	return TrackingTarget{StoreID: row.StoreID, OrderID: row.OrderID}, nil
}

// ResolveSlug devuelve el ID de un local activo por su slug. Solo lo usa el
// modo de desarrollo del panel (auth.Panel); con login lo reemplaza la sesión.
func ResolveSlug(ctx context.Context, db tenantdb.DBTX, slug string) (uuid.UUID, error) {
	if slug == "" || len(slug) > 80 {
		return uuid.Nil, ErrNotFound
	}
	id, err := tenantdb.New(db).GetActiveStoreIDBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("resolve slug: %w", err)
	}
	return id, nil
}

// PublicStore son los datos del local que ve el cliente.
type PublicStore struct {
	Name           string `json:"name"`
	BusinessType   string `json:"businessType"`
	Currency       string `json:"currency"`
	IsOpen         bool   `json:"isOpen"`
	AcceptsTips    bool   `json:"acceptsTips"`
	AcceptsOnline  bool   `json:"acceptsOnline"`
	AcceptsCounter bool   `json:"acceptsCounter"`
	// AcceptsTransfer: el local recibe transferencias (Bancolombia, Nequi, Nu)
	// y tiene al menos un medio de pago activo (lo garantiza owner-backend).
	AcceptsTransfer      bool        `json:"acceptsTransfer"`
	PrepareBeforePayment bool        `json:"prepareBeforePayment"`
	HasPreparation       bool        `json:"hasPreparation"`
	Theme                theme.Theme `json:"-"`
}

// GetPublicStore lee un local activo. storeID debe venir de una fuente
// confiable (ResolveQR, sesión o cuenta de pago), nunca de la petición.
func GetPublicStore(ctx context.Context, db tenantdb.DBTX, storeID uuid.UUID) (PublicStore, error) {
	row, err := tenantdb.New(db).GetPublicStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicStore{}, ErrNotFound
	}
	if err != nil {
		return PublicStore{}, fmt.Errorf("get store: %w", err)
	}
	return PublicStore{
		Name:                 row.Name,
		BusinessType:         row.BusinessType,
		Currency:             row.Currency,
		IsOpen:               row.IsOpen,
		AcceptsTips:          row.AcceptsTips,
		AcceptsOnline:        row.AcceptsOnline,
		AcceptsCounter:       row.AcceptsCounter,
		AcceptsTransfer:      row.AcceptsTransfer,
		PrepareBeforePayment: row.PrepareBeforePayment,
		HasPreparation:       row.HasPreparation,
		Theme:                theme.Resolve(row.Theme),
	}, nil
}

// Point es el punto QR desde donde se pide.
type Point struct {
	Label       string `json:"label"`
	Kind        string `json:"kind"`
	Fulfillment string `json:"fulfillment"`
	// ShowLabel es false cuando el QR es del local completo: no se muestra "Local".
	ShowLabel bool `json:"showLabel"`
}

// GetPoint lee un punto activo. Debe correr dentro de WithTenant.
func GetPoint(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Point, error) {
	row, err := tenantdb.New(tx).GetServicePoint(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Point{}, ErrNotFound
	}
	if err != nil {
		return Point{}, fmt.Errorf("get service point: %w", err)
	}
	return Point{
		Label:       row.Label,
		Kind:        string(row.Kind),
		Fulfillment: string(row.Fulfillment),
		ShowLabel:   row.Kind != tenantdb.PointKindStorefront,
	}, nil
}

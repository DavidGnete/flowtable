package tenant

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// Medios de pago por transferencia (contracts.md §6.1). El cliente le paga
// directo al local; la plataforma nunca recibe el dinero (regla 5).

const (
	maxPaymentMethods = 5
	maxHolderName     = 80
	maxPaymentNote    = 140
)

// accountTypesByProvider: tipos de cuenta permitidos por cada banco o billetera.
var accountTypesByProvider = map[string]map[string]bool{
	"bancolombia": {"savings": true, "checking": true, "key": true},
	"nequi":       {"phone": true, "key": true},
	"nu":          {"savings": true, "key": true},
}

// PaymentMethod es un medio de pago del local como lo ve el dueño.
type PaymentMethod struct {
	ID            string  `json:"id"`
	Provider      string  `json:"provider"`
	AccountType   string  `json:"accountType"`
	AccountNumber string  `json:"accountNumber"`
	HolderName    string  `json:"holderName"`
	QrImageKey    *string `json:"qrImageKey"`
	Note          string  `json:"note"`
	IsActive      bool    `json:"isActive"`
}

type paymentMethodsResponse struct {
	Methods   []PaymentMethod `json:"methods"`
	UpdatedAt *time.Time      `json:"updatedAt"`
}

type paymentMethodInput struct {
	ID            *string `json:"id"`
	Provider      string  `json:"provider"`
	AccountType   string  `json:"accountType"`
	AccountNumber string  `json:"accountNumber"`
	HolderName    string  `json:"holderName"`
	QrImageKey    *string `json:"qrImageKey"`
	Note          string  `json:"note"`
	IsActive      *bool   `json:"isActive"`
}

// methodError es un error de validación de un medio (índice y campo).
type methodError struct {
	status  int
	code    string
	index   int
	field   string
	message string
}

func (e *methodError) Error() string { return e.code + ": " + e.message }

// NormalizeAccountNumber limpia y valida el número según el tipo de cuenta.
// Devuelve el valor normalizado y si es válido.
func NormalizeAccountNumber(accountType, raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	switch accountType {
	case "savings", "checking":
		s = stripSeparators(s)
		return s, allDigits(s) && len(s) >= 6 && len(s) <= 20
	case "phone":
		s = stripSeparators(s)
		s = strings.TrimPrefix(s, "+57")
		return s, allDigits(s) && len(s) == 10 && s[0] == '3'
	case "key":
		if len(s) < 3 || len(s) > 60 {
			return s, false
		}
		for _, c := range s {
			if !isKeyChar(c) {
				return s, false
			}
		}
		return s, true
	}
	return s, false
}

func stripSeparators(s string) string {
	return strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(s)
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func isKeyChar(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
		strings.ContainsRune("@._+-", c)
}

// validateMethod normaliza un medio. storeID decide qué imágenes puede usar.
func validateMethod(i int, in paymentMethodInput, storeID uuid.UUID) (tenantdb.InsertPaymentMethodParams, *methodError) {
	bad := func(field, msg string) *methodError {
		return &methodError{status: http.StatusUnprocessableEntity, code: "VALIDATION_ERROR", index: i, field: field, message: msg}
	}
	var out tenantdb.InsertPaymentMethodParams
	types, ok := accountTypesByProvider[in.Provider]
	if !ok {
		return out, bad("provider", "Elige Bancolombia, Nequi o Nu.")
	}
	if !types[in.AccountType] {
		return out, bad("accountType", "Ese tipo de cuenta no existe para ese banco.")
	}
	num, ok := NormalizeAccountNumber(in.AccountType, in.AccountNumber)
	if !ok {
		msg := "Revisa el número de cuenta: solo números, entre 6 y 20."
		switch in.AccountType {
		case "phone":
			msg = "Revisa el celular: 10 números que empiezan por 3."
		case "key":
			msg = "Revisa la llave: entre 3 y 60 caracteres, sin espacios."
		}
		return out, bad("accountNumber", msg)
	}
	holder, ok := cleanText(in.HolderName, maxHolderName)
	if !ok {
		return out, bad("holderName", "Escribe a nombre de quién está la cuenta (máximo 80 caracteres).")
	}
	note := strings.TrimSpace(in.Note)
	if !utf8.ValidString(note) || utf8.RuneCountInString(note) > maxPaymentNote {
		return out, bad("note", "La nota puede tener máximo 140 caracteres.")
	}
	var qr *string
	if in.QrImageKey != nil {
		if k := strings.TrimSpace(*in.QrImageKey); k != "" {
			if !media.KeyAllowedFor(k, storeID) {
				return out, &methodError{status: http.StatusUnprocessableEntity, code: "INVALID_IMAGE_KEY", index: i,
					field: "qrImageKey", message: "Esa imagen no es de tu local. Súbela de nuevo."}
			}
			qr = &k
		}
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	return tenantdb.InsertPaymentMethodParams{
		Provider: in.Provider, AccountType: in.AccountType, AccountNumber: num,
		HolderName: holder, QrImageKey: qr, Note: note, Position: int32(i), // #nosec G115 -- i < maxPaymentMethods
		IsActive: active,
	}, nil
}

func (h *adminHandler) getPaymentMethods(w http.ResponseWriter, r *http.Request) {
	id, ok := storeID(w, r)
	if !ok {
		return
	}
	var out paymentMethodsResponse
	err := db.WithTenant(r.Context(), h.pool, id, func(tx pgx.Tx) error {
		var err error
		out, err = listPaymentMethods(r.Context(), tenantdb.New(tx))
		return err
	})
	if err != nil {
		h.internal(w, r, "list payment methods", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func listPaymentMethods(ctx context.Context, q *tenantdb.Queries) (paymentMethodsResponse, error) {
	rows, err := q.ListPaymentMethods(ctx)
	if err != nil {
		return paymentMethodsResponse{}, fmt.Errorf("list payment methods: %w", err)
	}
	out := paymentMethodsResponse{Methods: make([]PaymentMethod, 0, len(rows))}
	for _, m := range rows {
		out.Methods = append(out.Methods, PaymentMethod{
			ID: m.ID.String(), Provider: m.Provider, AccountType: m.AccountType,
			AccountNumber: m.AccountNumber, HolderName: m.HolderName, QrImageKey: m.QrImageKey,
			Note: m.Note, IsActive: m.IsActive,
		})
		if out.UpdatedAt == nil || m.UpdatedAt.After(*out.UpdatedAt) {
			t := m.UpdatedAt.UTC()
			out.UpdatedAt = &t
		}
	}
	return out, nil
}

var errNoPaymentOption = errors.New("no payment option left")

func (h *adminHandler) putPaymentMethods(w http.ResponseWriter, r *http.Request) {
	id, ok := storeID(w, r)
	if !ok {
		return
	}
	var in struct {
		Methods []paymentMethodInput `json:"methods"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Methods) > maxPaymentMethods {
		invalid(w, "methods", "Puedes tener máximo 5 medios de pago.")
		return
	}
	params := make([]tenantdb.InsertPaymentMethodParams, len(in.Methods))
	for i, m := range in.Methods {
		p, verr := validateMethod(i, m, id)
		if verr != nil {
			writeErrorDetails(w, verr.status, verr.code, verr.message, map[string]any{"index": verr.index, "field": verr.field})
			return
		}
		params[i] = p
	}

	var out paymentMethodsResponse
	err := db.WithTenant(r.Context(), h.pool, id, func(tx pgx.Tx) error {
		ctx := r.Context()
		q := tenantdb.New(tx)
		opts, err := q.LockStorePaymentOptions(ctx, id)
		if err != nil {
			return fmt.Errorf("lock store: %w", err)
		}
		current, err := q.ListPaymentMethods(ctx)
		if err != nil {
			return fmt.Errorf("list payment methods: %w", err)
		}
		existing := make(map[uuid.UUID]bool, len(current))
		for _, m := range current {
			existing[m.ID] = true
		}
		keep := make([]uuid.UUID, 0, len(params))
		used := map[uuid.UUID]bool{}
		for i, p := range params {
			// Un id que no es de este local (o repetido) se trata como medio nuevo.
			if raw := in.Methods[i].ID; raw != nil {
				if mid, ok := parseID(*raw); ok && existing[mid] && !used[mid] {
					used[mid] = true
					keep = append(keep, mid)
					if _, err := q.UpdatePaymentMethodIfChanged(ctx, tenantdb.UpdatePaymentMethodIfChangedParams{
						ID: mid, Provider: p.Provider, AccountType: p.AccountType, AccountNumber: p.AccountNumber,
						HolderName: p.HolderName, QrImageKey: p.QrImageKey, Note: p.Note,
						Position: p.Position, IsActive: p.IsActive,
					}); err != nil {
						return fmt.Errorf("update payment method: %w", err)
					}
					continue
				}
			}
			newID, err := q.InsertPaymentMethod(ctx, p)
			if err != nil {
				return fmt.Errorf("insert payment method: %w", err)
			}
			keep = append(keep, newID)
		}
		deleted, err := q.DeletePaymentMethodsExcept(ctx, keep)
		if err != nil {
			return fmt.Errorf("delete payment methods: %w", err)
		}
		if deleted > 0 {
			if err := q.TouchPaymentMethods(ctx); err != nil {
				return fmt.Errorf("touch payment methods: %w", err)
			}
		}
		active, err := q.CountActivePaymentMethods(ctx)
		if err != nil {
			return fmt.Errorf("count payment methods: %w", err)
		}
		if active == 0 && opts.AcceptsTransfer {
			if !opts.AcceptsCounter {
				return errNoPaymentOption
			}
			if err := q.DisableStoreTransfer(ctx, id); err != nil {
				return fmt.Errorf("disable transfer: %w", err)
			}
		}
		out, err = listPaymentMethods(ctx, q)
		return err
	})
	if errors.Is(err, errNoPaymentOption) {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION",
			"Tu local se quedaría sin forma de cobrar. Activa el pago en caja antes de quitar el último medio de transferencia.")
		return
	}
	if err != nil {
		h.internal(w, r, "put payment methods", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

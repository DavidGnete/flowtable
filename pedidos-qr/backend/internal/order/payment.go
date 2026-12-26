package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
)

// Pago por transferencia con comprobante (contracts.md §6.2). El comprobante
// no confirma nada (regla 3): solo ayuda a la caja a buscar el pago.

// Límites de "Ya pagué": por IP y por pedido, por minuto.
const (
	claimIPLimit    = 10
	claimOrderLimit = 5
)

// RejectPaymentRequest es el cuerpo de POST /panel/orders/{id}/reject-payment.
// LatestProofID es la captura más nueva que la caja tenía en pantalla
// (contracts.md §6.4): string, null (no había ninguna) o ausente (como antes).
type RejectPaymentRequest struct {
	Reason        string    `json:"reason"`
	LatestProofID SeenProof `json:"latestProofId,omitzero"`
}

// SeenProof distingue un campo JSON ausente (Set = false) de uno en null
// (Set = true, ID = nil).
type SeenProof struct {
	Set bool
	ID  *uuid.UUID
}

// UnmarshalJSON marca el campo como presente; null deja ID en nil.
func (p *SeenProof) UnmarshalJSON(b []byte) error {
	p.Set = true
	if string(b) == "null" {
		p.ID = nil
		return nil
	}
	var id uuid.UUID
	if err := json.Unmarshal(b, &id); err != nil {
		return err
	}
	p.ID = &id
	return nil
}

// MarshalJSON escribe el ID o null (ausente lo maneja omitzero).
func (p SeenProof) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.ID)
}

// DuplicateKind dice cómo se parece una captura a la de otro pedido
// (payment_proofs.duplicate_kind, contracts.md §6.4).
const (
	DuplicateExact   = "exact"   // mismo archivo (sha256)
	DuplicateSimilar = "similar" // se ve casi igual (dHash a distancia <= 6)
)

var (
	errClaimTooLarge = errors.New("order: proof too large")
	errClaimBadBody  = errors.New("order: bad claim body")
)

func errProofNotFound() *apiError {
	return newAPIError(http.StatusNotFound, "PROOF_NOT_FOUND", "No encontramos ese comprobante.")
}

// paymentClaim es POST /public/orders/{trackingToken}/payment-claim: el
// cliente dice "Ya pagué", con o sin captura (campo multipart "file").
func (s *service) paymentClaim(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "trackingToken")
	if !tenant.ValidToken(token) {
		writeError(w, r, s.log, "payment claim", errOrderNotFound())
		return
	}
	// Por IP antes de tocar la base; por pedido con su ID real, después de
	// resolver el token: un token inexistente no crea llaves (contracts.md §6.4).
	if !s.claimIPLimiter.Allow("ip:" + clientIP(r)) {
		writeRateLimited(w)
		return
	}
	target, err := tenant.ResolveTracking(r.Context(), s.pool, token)
	if errors.Is(err, tenant.ErrNotFound) {
		writeError(w, r, s.log, "payment claim", errOrderNotFound())
		return
	}
	if err != nil {
		writeError(w, r, s.log, "payment claim", err)
		return
	}
	if !s.claimOrderLimiter.Allow("order:" + target.OrderID.String()) {
		writeRateLimited(w)
		return
	}
	data, err := readOptionalFile(w, r)
	switch {
	case errors.Is(err, errClaimTooLarge):
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "La captura pesa más de 5 MB. Elige una más liviana.")
		return
	case err != nil:
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Adjunta la captura en el campo «file» o envía sin captura.")
		return
	}
	if err := s.claim(r.Context(), target, data); err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			switch ae.code {
			case "BUSY":
				w.Header().Set("Retry-After", "5")
			case "RATE_LIMITED":
				w.Header().Set("Retry-After", "60")
			}
		}
		writeError(w, r, s.log, "payment claim", err)
		return
	}
	t, err := GetTracking(r.Context(), s.pool, token)
	if err != nil {
		writeError(w, r, s.log, "payment claim", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, t)
}

func writeRateLimited(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED",
		"Lo intentaste muchas veces seguidas. Espera un minuto e intenta de nuevo.")
}

// readOptionalFile lee el campo "file" del multipart, si viene. Un cuerpo
// vacío o sin ese campo (o con un archivo vacío) es "sin captura".
func readOptionalFile(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return nil, nil
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return nil, errClaimBadBody
	}
	// Margen para los encabezados del multipart; el archivo se mide aparte.
	r.Body = http.MaxBytesReader(w, r.Body, media.MaxUploadBytes+64<<10)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errClaimBadBody
	}
	var data []byte
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return data, nil
		}
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, errClaimTooLarge
		}
		if err != nil {
			return nil, errClaimBadBody
		}
		if part.FormName() != "file" || data != nil {
			_, err = io.Copy(io.Discard, part)
		} else {
			data, err = io.ReadAll(io.LimitReader(part, media.MaxUploadBytes+1))
			if err == nil && len(data) > media.MaxUploadBytes {
				return nil, errClaimTooLarge
			}
			if err == nil && len(data) == 0 {
				data = nil
			}
		}
		if errors.As(err, &tooBig) {
			return nil, errClaimTooLarge
		}
		if err != nil {
			return nil, errClaimBadBody
		}
	}
}

// claim registra el "Ya pagué" y, si viene, el comprobante. El archivo se
// procesa fuera de la transacción (decodificar puede tardar y no debe
// bloquear el pedido); antes y después se revisan las reglas con el pedido
// bloqueado.
func (s *service) claim(ctx context.Context, target tenant.TrackingTarget, data []byte) error {
	// check revisa las reglas con el pedido bloqueado.
	check := func(ctx context.Context, q *orderdb.Queries) (orderdb.LockOrderRow, error) {
		o, err := q.LockOrder(ctx, target.OrderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return o, errOrderNotFound()
		}
		if err != nil {
			return o, fmt.Errorf("lock order: %w", err)
		}
		st, err := q.GetOrderStreamState(ctx, orderdb.GetOrderStreamStateParams{
			ID: o.ID, MaxAgeDays: TrackingMaxAgeDays, LatePaymentMinutes: lateStreamMinutes,
		})
		if err != nil {
			return o, fmt.Errorf("order age: %w", err)
		}
		if !st.Recent {
			return o, errOrderNotFound()
		}
		claims, err := q.CountOrderClaims(ctx, o.ID)
		if err != nil {
			return o, fmt.Errorf("count claims: %w", err)
		}
		if _, _, err := next(facts{
			status: o.Status, method: o.PaymentMethod, paid: o.PaidAt.Valid, claimed: o.PaymentClaimed,
			claims: int(claims),
		}, PaymentClaimed()); err != nil {
			return o, fromMachine(err)
		}
		if data != nil {
			n, err := q.CountOrderProofs(ctx, o.ID)
			if err != nil {
				return o, fmt.Errorf("count proofs: %w", err)
			}
			if n >= MaxProofsPerOrder {
				return o, newAPIError(http.StatusConflict, "PROOF_LIMIT", "Ya subiste 3 capturas para este pedido.")
			}
		}
		return o, nil
	}

	var (
		img media.ProofImage
		err error
	)
	if data != nil {
		if err := db.WithTenant(ctx, s.pool, target.StoreID, func(tx pgx.Tx) error {
			_, err := check(ctx, orderdb.New(tx))
			return err
		}); err != nil {
			return err
		}
		if s.proofs == nil {
			return errors.New("order: proof store not configured")
		}
		img, err = s.proofs.SaveProof(target.StoreID, data)
		switch {
		case errors.Is(err, media.ErrTooLarge):
			return newAPIError(http.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "La captura pesa más de 5 MB. Elige una más liviana.")
		case errors.Is(err, media.ErrInvalidImage):
			return newAPIError(http.StatusUnprocessableEntity, "INVALID_IMAGE", "No pudimos leer la captura. Usa una imagen JPG, PNG o WebP.")
		case errors.Is(err, media.ErrImageTooBig):
			return newAPIError(http.StatusUnprocessableEntity, "IMAGE_TOO_MANY_PIXELS", "La captura es demasiado grande. Usa una de máximo 24 megapíxeles.")
		case errors.Is(err, media.ErrBusy):
			return newAPIError(http.StatusServiceUnavailable, "BUSY", "Estamos procesando muchas imágenes. Intenta de nuevo en unos segundos.")
		case errors.Is(err, media.ErrRateLimited):
			return newAPIError(http.StatusTooManyRequests, "RATE_LIMITED",
				"Lo intentaste muchas veces seguidas. Espera un minuto e intenta de nuevo.")
		case err != nil:
			return fmt.Errorf("save proof: %w", err)
		}
	}

	err = db.WithTenant(ctx, s.pool, target.StoreID, func(tx pgx.Tx) error {
		q := orderdb.New(tx)
		o, err := check(ctx, q)
		if err != nil {
			return err
		}
		if data != nil {
			p := orderdb.InsertPaymentProofParams{
				OrderID:  o.ID,
				ImageKey: img.Key,
				Sha256:   img.SHA256[:],
				Dhash:    int64(img.DHash), //nolint:gosec // se guarda el patrón de bits tal cual (bigint)
			}
			// Duplicado, una sola vez al subir (contracts.md §6.4).
			dup, err := q.FindProofDuplicate(ctx, orderdb.FindProofDuplicateParams{
				Sha256: p.Sha256, OrderID: o.ID, Dhash: p.Dhash,
			})
			switch {
			case errors.Is(err, pgx.ErrNoRows):
			case err != nil:
				return fmt.Errorf("find duplicate proof: %w", err)
			default:
				kind := DuplicateSimilar
				if dup.Exact {
					kind = DuplicateExact
				}
				p.DuplicateOfNumber, p.DuplicateKind = &dup.Number, &kind
			}
			if _, err := q.InsertPaymentProof(ctx, p); err != nil {
				return fmt.Errorf("insert proof: %w", err)
			}
		}
		_, err = applyLocked(ctx, q, target.StoreID, o, PaymentClaimed())
		return fromMachine(err)
	})
	if err != nil && data != nil {
		// El comprobante no quedó registrado: no se deja el archivo huérfano.
		if derr := s.proofs.DeleteProof(img.Key); derr != nil {
			s.log.ErrorContext(ctx, "delete orphan proof", "store_id", target.StoreID, "error", derr)
		}
	}
	return err
}

func (s *service) rejectPayment(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, s.log, "reject payment", errOrderNotFound())
		return
	}
	var req RejectPaymentRequest
	if err := decodeStrict(w, r, &req); err != nil {
		writeError(w, r, s.log, "reject payment", err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeError(w, r, s.log, "reject payment", newAPIError(http.StatusUnprocessableEntity, "REASON_REQUIRED",
			"Escribe qué pasó con el pago. Tu cliente lo va a ver."))
		return
	}
	if utf8.RuneCountInString(reason) > MaxReasonLen {
		writeError(w, r, s.log, "reject payment", invalidRequest("reason", "El motivo puede tener máximo 200 caracteres."))
		return
	}
	out, err := RejectPayment(r.Context(), s.pool, who, orderID, reason, req.LatestProofID)
	if err != nil {
		writeError(w, r, s.log, "reject payment", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// RejectPayment es el "No llegó" de la caja: el pago por transferencia que el
// cliente reclamó no aparece. Rechaza los comprobantes pendientes con el
// motivo y el pedido vuelve a esperar el pago. Con seen.Set, si llegó una
// captura pendiente más nueva que seen.ID (o cualquiera con seen.ID nil),
// responde NEW_PROOF sin cambiar nada: la caja no rechaza lo que no ha visto.
func RejectPayment(ctx context.Context, pool db.Beginner, who auth.Identity, orderID uuid.UUID, reason string, seen SeenProof) (BoardOrder, error) {
	var out BoardOrder
	err := db.WithTenant(ctx, pool, who.StoreID, func(tx pgx.Tx) error {
		q := orderdb.New(tx)
		o, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errOrderNotFound()
		}
		if err != nil {
			return fmt.Errorf("lock order: %w", err)
		}
		if seen.Set {
			// Con el pedido bloqueado: un "Ya pagué" en curso espera aquí.
			newer, err := q.HasNewerPendingProof(ctx, orderdb.HasNewerPendingProofParams{SeenID: seen.ID, OrderID: orderID})
			if err != nil {
				return fmt.Errorf("newer proof: %w", err)
			}
			if newer {
				return errNewProof()
			}
		}
		if _, err := applyLocked(ctx, q, who.StoreID, o, PaymentRejected(reason, who.UserID)); err != nil {
			return fromMachine(err)
		}
		if err := q.RejectPendingProofs(ctx, orderdb.RejectPendingProofsParams{OrderID: orderID, Reason: reason}); err != nil {
			return fmt.Errorf("reject proofs: %w", err)
		}
		out, err = loadBoardOrder(ctx, q, orderID)
		return err
	})
	return out, err
}

func (s *service) acceptUnpaid(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, s.log, "accept unpaid", errOrderNotFound())
		return
	}
	out, err := AcceptUnpaidOrder(r.Context(), s.pool, who, orderID)
	if err != nil {
		writeError(w, r, s.log, "accept unpaid", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// AcceptUnpaidOrder manda a preparar un pedido que aún no se paga (solo en
// locales con prepare_before_payment). El pago se confirma después.
func AcceptUnpaidOrder(ctx context.Context, pool db.Beginner, who auth.Identity, orderID uuid.UUID) (BoardOrder, error) {
	var out BoardOrder
	err := db.WithTenant(ctx, pool, who.StoreID, func(tx pgx.Tx) error {
		if _, err := Apply(ctx, tx, who.StoreID, orderID, AcceptUnpaid(who.UserID)); err != nil {
			return fromMachine(err)
		}
		var err error
		out, err = loadBoardOrder(ctx, orderdb.New(tx), orderID)
		return err
	})
	return out, err
}

// proofImage es GET /panel/orders/{id}/proofs/{proofId}: la captura, solo
// para el local del pedido y sin guardarse en caché.
func (s *service) proofImage(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	orderID, err1 := uuid.Parse(chi.URLParam(r, "id"))
	proofID, err2 := uuid.Parse(chi.URLParam(r, "proofId"))
	if err1 != nil || err2 != nil {
		writeError(w, r, s.log, "proof image", errProofNotFound())
		return
	}
	var key string
	err := db.WithTenant(r.Context(), s.pool, who.StoreID, func(tx pgx.Tx) error {
		var err error
		key, err = orderdb.New(tx).GetProofKey(r.Context(), orderdb.GetProofKeyParams{ID: proofID, OrderID: orderID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errProofNotFound()
		}
		return err
	})
	if err != nil {
		writeError(w, r, s.log, "proof image", err)
		return
	}
	if s.proofs == nil {
		writeError(w, r, s.log, "proof image", errors.New("order: proof store not configured"))
		return
	}
	rc, err := s.proofs.OpenProof(who.StoreID, key)
	if errors.Is(err, media.ErrProofNotFound) {
		writeError(w, r, s.log, "proof image", errProofNotFound())
		return
	}
	if err != nil {
		writeError(w, r, s.log, "proof image", fmt.Errorf("open proof: %w", err))
		return
	}
	defer func() { _ = rc.Close() }()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, rc); err != nil {
		s.log.WarnContext(r.Context(), "proof image copy", "error", err)
	}
}

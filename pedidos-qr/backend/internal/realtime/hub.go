// Package realtime reparte los cambios de pedidos por SSE a partir de
// LISTEN/NOTIFY en el canal "orders" (contracts.md, sección 3). Dueño: agente
// realtime.
//
// Una sola conexión dedicada (no del pool) escucha el canal. Cada aviso se
// reparte a los suscriptores del local, y si se filtró, solo a los de ese
// pedido. Si la conexión se cae, se reconecta con espera creciente y manda
// "resync" a todos: pudo perderse algún aviso mientras tanto.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Channel es el canal de PostgreSQL que emite la máquina de estados.
const Channel = "orders"

// Tipos de evento.
const (
	KindOrder  = "order"
	KindResync = "resync"
)

// Event avisa que algo cambió. El cliente no confía en su contenido: vuelve
// a pedir el tablero o el seguimiento.
type Event struct {
	Kind    string // "order" | "resync"
	OrderID uuid.UUID
}

// subscriberBuffer es cuántos eventos espera un cliente lento antes de que se
// le descarten y se le mande un resync en su lugar.
const subscriberBuffer = 16

// Valores por defecto del hub.
const (
	defaultAppName    = "pedidos-qr-realtime"
	defaultMinBackoff = 500 * time.Millisecond
	defaultMaxBackoff = 30 * time.Second
	// healthInterval: sin avisos en este tiempo, se comprueba la conexión con
	// una consulta, para no quedar esperando en un socket muerto.
	defaultHealthInterval = 30 * time.Second
	// stableAfter: si la conexión duró al menos esto, la espera vuelve al mínimo.
	stableAfter = 10 * time.Second
)

type subscriber struct {
	ch      chan Event
	orderID *uuid.UUID
}

// Hub mantiene una conexión LISTEN y reparte eventos a los suscriptores.
// Es seguro para usar desde varias goroutines.
type Hub struct {
	databaseURL string
	log         *slog.Logger

	// Ajustables en pruebas.
	appName        string
	minBackoff     time.Duration
	maxBackoff     time.Duration
	healthInterval time.Duration

	mu    sync.Mutex
	subs  map[uuid.UUID]map[*subscriber]struct{}
	total int
}

// NewHub prepara el hub; la conexión se abre en Run.
func NewHub(databaseURL string, log *slog.Logger) *Hub {
	return &Hub{
		databaseURL:    databaseURL,
		log:            log,
		appName:        defaultAppName,
		minBackoff:     defaultMinBackoff,
		maxBackoff:     defaultMaxBackoff,
		healthInterval: defaultHealthInterval,
		subs:           make(map[uuid.UUID]map[*subscriber]struct{}),
	}
}

// Run escucha hasta que ctx termina, reconectando con espera creciente.
// Cada vez que el LISTEN queda activo (también la primera) manda resync a
// todos los suscriptores.
func (h *Hub) Run(ctx context.Context) {
	backoff := h.minBackoff
	for ctx.Err() == nil {
		conn, err := h.connect(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			h.log.Warn("realtime: no se pudo escuchar el canal; reintentando", "error", err, "wait", backoff)
			if !sleep(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, h.maxBackoff)
			continue
		}

		h.log.Info("realtime: escuchando el canal", "channel", Channel)
		h.broadcastResync()
		started := time.Now()
		err = h.listen(ctx, conn)
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = conn.Close(closeCtx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) >= stableAfter {
			backoff = h.minBackoff
		}
		h.log.Warn("realtime: se perdió la conexión del canal; reconectando", "error", err, "wait", backoff)
		if !sleep(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, h.maxBackoff)
	}
}

func (h *Hub) connect(ctx context.Context) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(h.databaseURL)
	if err != nil {
		// No se incluye el error: podría repetir partes de la URL.
		return nil, errors.New("DATABASE_URL no es una URL válida de PostgreSQL")
	}
	cfg.RuntimeParams["application_name"] = h.appName
	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = 10 * time.Second
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = conn.Close(closeCtx)
		cancel()
		return nil, err
	}
	return conn, nil
}

// listen reparte avisos hasta que la conexión falla o ctx termina.
func (h *Hub) listen(ctx context.Context, conn *pgx.Conn) error {
	for {
		waitCtx, cancel := context.WithTimeout(ctx, h.healthInterval)
		n, err := conn.WaitForNotification(waitCtx)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, context.DeadlineExceeded) && !conn.IsClosed() {
				// Nada en un rato: ¿sigue viva la conexión?
				pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				err = conn.Ping(pingCtx)
				cancel()
				if err != nil {
					return err
				}
				continue
			}
			return err
		}
		h.dispatch(n.Payload)
	}
}

type payload struct {
	StoreID uuid.UUID `json:"store_id"`
	OrderID uuid.UUID `json:"order_id"`
}

func (h *Hub) dispatch(raw string) {
	var p payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.StoreID == uuid.Nil {
		h.log.Warn("realtime: aviso con formato inválido; se ignora")
		return
	}
	ev := Event{Kind: KindOrder, OrderID: p.OrderID}
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs[p.StoreID] {
		if s.orderID != nil && *s.orderID != p.OrderID {
			continue
		}
		send(s.ch, ev)
	}
}

func (h *Hub) broadcastResync() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.subs {
		for s := range set {
			send(s.ch, Event{Kind: KindResync})
		}
	}
}

// send nunca bloquea. Si el cliente está lleno, descarta un evento viejo y
// deja un resync: el cliente vuelve a pedir todo y no pierde nada.
// Se llama con h.mu tomado.
func send(ch chan Event, ev Event) {
	select {
	case ch <- ev:
		return
	default:
	}
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- Event{Kind: KindResync}:
	default:
	}
}

// Subscribe recibe los eventos de un local; con orderID, solo los de ese
// pedido. La función devuelta cancela la suscripción (se puede llamar varias
// veces). El canal no se cierra nunca: el lector termina por su contexto.
func (h *Hub) Subscribe(storeID uuid.UUID, orderID *uuid.UUID) (<-chan Event, func()) {
	ch, cancel, _ := h.subscribe(storeID, orderID, func(map[*subscriber]struct{}, int) bool { return true })
	return ch, cancel
}

// allowFunc decide si entra un suscriptor más, viendo los que ya tiene el
// local y el total del hub. Corre con h.mu tomado: no debe llamar al hub.
type allowFunc func(store map[*subscriber]struct{}, total int) bool

// subscribe es Subscribe con un límite que se revisa bajo el candado, para
// que dos conexiones a la vez no se pasen.
func (h *Hub) subscribe(storeID uuid.UUID, orderID *uuid.UUID, allow allowFunc) (<-chan Event, func(), bool) {
	if orderID != nil {
		id := *orderID // copia: el llamador puede reutilizar su variable
		orderID = &id
	}
	s := &subscriber{ch: make(chan Event, subscriberBuffer), orderID: orderID}

	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.subs[storeID]
	if !allow(set, h.total) {
		return nil, func() {}, false
	}
	if set == nil {
		set = make(map[*subscriber]struct{})
		h.subs[storeID] = set
	}
	set[s] = struct{}{}
	h.total++

	var once sync.Once
	return s.ch, func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			delete(set, s)
			h.total--
			if len(h.subs[storeID]) == 0 {
				delete(h.subs, storeID)
			}
		})
	}, true
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

# Agentes y propiedad de archivos

Rutas relativas a `pedidos-qr/`. Cada archivo tiene **un solo dueño**. Los
agentes trabajan en paralelo sobre la misma carpeta: tocar un archivo ajeno
puede pisar el trabajo de otro.

## Coordinador (sesión principal)

Prepara la base antes de lanzar a los agentes e integra al final.

- `backend/cmd/**` (main, rutas, seed), `backend/internal/auth/**`,
  `backend/internal/platform/**`, `backend/internal/tenant/tenant.go`,
  `backend/internal/demo/**`
- `db/migrations/**`, `sqlc.yaml`, `Makefile`, `compose.yaml`, `.env.example`,
  `backend/go.mod`, `frontend/package.json`, `.github/**`
- Integración final: `make test`, `make lint`, prueba del flujo completo.

Lo que ya deja listo para los agentes (hecho, en verde):
- `auth.Panel`, `auth.FromContext`, `auth.WithIdentity` (para pruebas de
  handlers: `req.WithContext(auth.WithIdentity(ctx, auth.Identity{StoreID: id, Role: auth.RoleOwner}))`).
- `tenant.ResolveTracking(ctx, db, token) (TrackingTarget{StoreID, OrderID}, error)`
  y `tenant.ResolveSlug`. Ambos devuelven `tenant.ErrNotFound`.
- Migración `00002` (`order_items.is_age_restricted`), aplicada en `pedidos_test`.
- `sqlc.yaml`: `tenantdb` (`db/queries/tenant`), `catalogdb` (`db/queries/catalog`),
  `orderdb` (`db/queries/order`, con una consulta de arranque en `order.sql`
  que `orders-backend` puede reemplazar).
- Config: `PANEL_DEV_MODE`, `MEDIA_DIR`, `PUBLIC_BASE_URL` (la calcula `make dev`).
- `cmd/api/routes.go` monta, con estas firmas exactas (stubs ya creados):
  - en `/api/public`: `order.PublicRoutes(r, pool, log)`,
    `realtime.PublicRoutes(r, hub, pool, log)`, `media.PublicRoutes(r, store, log)`
  - en `/api/panel` sin `auth.Panel` (solo modo dev): `tenant.StoreRoutes(r, pool, log)`
  - en `/api/panel` con `auth.Panel`: `tenant.PanelRoutes(r, pool, log, publicBaseURL)`,
    `catalog.PanelRoutes(r, pool, log)` (en `catalog/admin_routes.go`),
    `media.PanelRoutes(r, store, log)`, `order.PanelRoutes(r, pool, log)`,
    `realtime.PanelRoutes(r, hub, log)`
  - `realtime.NewHub(cfg.DatabaseURL, log)` + `go hub.Run(ctx)`;
    `order.StartExpiryWorker(ctx, pool, log)` (debe volver de inmediato).
  - `media.NewStore(dir) (*media.Store, error)` ya existe.
- **Reglas de rutas** (chi entra en pánico si no): registra rutas relativas
  directamente en el `r` que recibes (`r.Get("/orders", …)`), nunca
  `r.Route`/`r.Mount` con prefijos compartidos. Nombres de parámetros fijos:
  `{trackingToken}` en `/orders/{trackingToken}…` público, `{id}` en todo el panel.
- La petición se cancela al apagar la API (`BaseContext`): un SSE termina
  cuando `r.Context()` termina.
- Dependencia `golang.org/x/image` (ya importado `golang.org/x/image/webp` en `media.go`).

## `orders-backend`

- `backend/internal/order/**`
- `db/queries/order/**`
- Entrega: crear pedido, totales, máquina de estados, seguimiento, tablero,
  confirmar pago en caja, transiciones, tarea de vencimiento. Pruebas
  obligatorias: totales con opciones y varias tarifas, local sin preparación,
  doble envío con la misma llave (en serie y en paralelo), producto agotado,
  transiciones inválidas, vencimiento y pago tardío, aislamiento entre locales.

## `owner-backend`

- `backend/internal/catalog/admin*.go` y sus pruebas (no toques `public.go`)
- `backend/internal/tenant/admin*.go`, `backend/internal/tenant/routes.go` y pruebas
- `backend/internal/media/**`
- `db/queries/catalog/admin.sql`, `db/queries/tenant/admin.sql`
- Entrega: locales, tema, catálogo, imágenes y puntos QR según `contracts.md`.
  Pruebas: el panel de A no puede leer ni cambiar nada de B; validaciones;
  imágenes con tipo falso o demasiado grandes; regenerar QR invalida el viejo.

## `realtime`

- `backend/internal/realtime/**`
- `frontend/lib/realtime/**` (hook de EventSource y estado de conexión, con pruebas)
- Entrega: hub `LISTEN/NOTIFY` con reconexión, SSE del panel y del
  seguimiento. Prueba obligatoria de reconexión: terminar el backend del
  `LISTEN` con `pg_terminate_backend` (rol migrator) y comprobar que el hub
  se reconecta, emite `resync` y sigue entregando eventos.

## `customer-web`

- `frontend/app/(cliente)/**`, `frontend/components/catalog/**`,
  `frontend/components/tracking/**`, `frontend/lib/cart/**`,
  `frontend/lib/catalog/**`, `frontend/lib/orders/**`
- Usa el hook de `frontend/lib/realtime/` (de `realtime`); si aún no existe,
  escribe contra la firma de `contracts.md` y deja una nota.

## `panel-web`

- `frontend/app/(panel)/**`, `frontend/components/panel/**`, `frontend/lib/panel/**`
- `frontend/lib/images.ts` (base según el prefijo de la llave)
- Mismo criterio con el hook de tiempo real.

## `design` (se une después; trabaja en paralelo sin tocar pantallas)

- `frontend/components/ui/**` (piezas base: botón, campo, interruptor, tarjeta,
  aviso, hoja, encabezado del panel), `frontend/styles/**`,
  `docs/SISTEMA-VISUAL.md`.
- `frontend/app/globals.css`: **solo agregar** (tokens, clases). No cambiar ni
  borrar lo que ya existe: las pantallas en construcción dependen de ello.
- Entrega: sistema visual simple, sencillo, bonito y elegante, para el panel
  (`--p-*`) y piezas neutras que respeten el tema del local en el cliente
  (`--t-*`). Las pantallas se adoptan en una segunda pasada, cuando el flujo
  ya funcione.

## `qa` (se une después)

- `backend/cmd/smoke/**`: programa que recorre el flujo completo contra la
  API en marcha usando solo HTTP (crear local, tema, categoría, producto con
  foto, puntos QR, abrir, pedir, SSE de caja y de seguimiento, confirmar
  pago, preparar, listo, entregar, idempotencia, errores principales) e
  imprime un resumen claro de qué pasó y qué falló.
- Reporta cada diferencia con `contracts.md`, indicando a qué agente le toca.

## Compartidos de solo lectura para todos

`frontend/lib/money.ts`, `frontend/lib/copy.ts`, `frontend/lib/theme/**`,
`frontend/lib/fonts.ts`, `frontend/styles/**`, `frontend/app/globals.css`,
`backend/internal/tenant/theme/**`, `backend/internal/platform/**`.
Si necesitas cambiarlos, pídeselo al coordinador en tu informe.

## Fase de pagos por transferencia (contracts.md §6)

El coordinador ya dejó: migración `00004` aplicada (desarrollo y pruebas),
`tenant.PublicStore` con `AcceptsTransfer`/`PrepareBeforePayment`, firmas de
`order.PublicRoutes/PanelRoutes/StartExpiryWorker` con `proofs *media.Store`,
stubs en `internal/media/proof.go`, regla 3 de CLAUDE.md actualizada.

### `pay-owner-backend`
- `backend/internal/media/**` (implementa `proof.go`, exporta `ErrBusy`)
- `backend/internal/tenant/admin*.go`, `backend/internal/tenant/routes.go` y sus pruebas
- `db/queries/tenant/admin.sql`, `db/queries/tenant/payment_methods.sql` (nuevo)
- Pruebas: validaciones por banco y tipo, reemplazo completo, máx. 5,
  aislamiento (A no lee ni cambia los medios de B), `NO_PAYMENT_METHODS`,
  `NO_PAYMENT_OPTION`, apagado automático de `accepts_transfer`, `SaveProof`
  con tipo falso y gigante, `DHash` igual para la misma imagen recodificada,
  el GET público nunca sirve `private/…`.

### `pay-orders-backend`
- `backend/internal/order/**`, `db/queries/order/**`
- Pruebas: crear con `transfer` (y rechazo si el local no acepta), "Ya pagué"
  con y sin captura, máx. 3, captura duplicada (`duplicateOfNumber`), no vence
  con "Ya pagué", rechazar y volver a reclamar, confirmar desde cada estado,
  `accept-unpaid` con y sin la opción, cancelar entregado sin pagar, tablero
  con entregados sin pagar, retención a los 30 días, aislamiento (B no ve ni
  confirma ni descarga comprobantes de A), `order_events` con cada `reason`.

### `pay-panel-web`
- `frontend/app/(panel)/**`, `frontend/components/panel/**`, `frontend/lib/panel/**`

### `pay-customer-web`
- `frontend/app/(cliente)/**`, `frontend/components/catalog/**`,
  `frontend/components/tracking/**`, `frontend/lib/cart/**`,
  `frontend/lib/catalog/**`, `frontend/lib/orders/**`

Compartidos de solo lectura como siempre (`components/ui/**` incluido: si hace
falta una pieza nueva, créala dentro de tu carpeta y anótalo en el informe).

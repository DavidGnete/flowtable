# Contratos de la fase 2

Todas las rutas bajo `/api`. JSON en camelCase. Dinero en centavos (`...Cents`,
entero). IDs como UUID en texto. Fechas en RFC 3339.
Errores: `{"error": {"code": "...", "message": "...", "details": {}}}`.

## 1. Panel del dueño (agente `owner-backend`)

Todas requieren `X-Store-Slug` (salvo las de `/panel/stores`) y pasan por
`auth.Panel`. Sin el encabezado o con un local inexistente: 401 `NO_STORE`.

### Locales

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `GET /panel/stores` | | `{"stores": [{"slug", "name", "businessType"}]}` (solo en modo desarrollo) |
| `POST /panel/stores` | `{"name", "businessType"}` | 201 `{"slug"}` |
| `GET /panel/store` | | `Store` |
| `PATCH /panel/store` | campos de `Store` editables, todos opcionales | `Store` |

`businessType`: `restaurant`, `bar`, `cafe`, `bakery`, `store`, `other`.
Al crear, el tipo **solo** fija valores iniciales (regla 10):

| Tipo | preset | layout | tarifa | propina | preparación |
|---|---|---|---|---|---|
| restaurant | horno | fotos | 800 | sí | sí |
| bar | barra | carta | 800 | sí | sí |
| cafe | grano | lista | 800 | sí | sí |
| bakery | miga | lista | 800 | no | sí |
| store | vitrina | fotos | 1900 | no | no |
| other | vitrina | lista | 0 | no | no |

El slug se genera del nombre (minúsculas, sin tildes, guiones) y se le añade
un sufijo si ya existe. El local nuevo arranca **cerrado**, con un punto QR
"Local" (`storefront`, `pickup`).

```ts
type Store = {
  slug: string; name: string; businessType: string;
  isOpen: boolean; acceptsTips: boolean; hasPreparation: boolean;
  acceptsCounter: boolean; defaultTaxBps: number; // 0..10000
}
```

### Tema

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `GET /panel/theme` | | `Theme` resuelto (mismo tipo que el catálogo público) |
| `PUT /panel/theme` | `{"preset", "brand"?, "layout"?, "font"?, "radius"?}` | `Theme` |

Valida con `internal/tenant/theme`. Si un par de colores no llega a 4,5:1,
responde 422 `THEME_CONTRAST` con `details.pairs` (lista de pares que fallan).

### Catálogo

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `GET /panel/catalog` | | `{"categories": [AdminCategory]}` con productos, grupos y opciones, **incluidas** categorías inactivas y productos agotados; sin archivados |
| `POST /panel/categories` | `{"name"}` | 201 `AdminCategory` (al final) |
| `PATCH /panel/categories/{id}` | `{"name"?, "isActive"?}` | `AdminCategory` |
| `DELETE /panel/categories/{id}` | | 204; 409 `CATEGORY_NOT_EMPTY` si tiene productos sin archivar |
| `POST /panel/categories/reorder` | `{"ids": [...]}` | 204 |
| `POST /panel/products` | `ProductInput` | 201 `AdminProduct` |
| `PATCH /panel/products/{id}` | `ProductInput` parcial | `AdminProduct` |
| `DELETE /panel/products/{id}` | | 204 (archiva; nunca borra: los pedidos lo referencian) |
| `PATCH /panel/products/{id}/availability` | `{"isAvailable"}` | `AdminProduct` |
| `PUT /panel/products/{id}/modifier-groups` | `{"groups": [GroupInput]}` | `AdminProduct` (reemplaza todos los grupos y opciones del producto) |
| `POST /panel/products/reorder` | `{"categoryId", "ids": [...]}` | 204 |

```ts
type ProductInput = {
  categoryId: string; name: string; description?: string;
  priceCents: number;            // >= 0
  imageKey?: string | null;      // de POST /panel/images
  sku?: string | null; taxRateBps?: number | null; // null = la del local
  isAgeRestricted?: boolean; isAvailable?: boolean;
}
type GroupInput = {
  name: string; minSelect: number; maxSelect: number; // 0 <= min <= max, max >= 1
  modifiers: { name: string; priceCents: number; isAvailable?: boolean }[];
}
type AdminProduct = ProductInput & { id: string; position: number;
  imageKey: string | null; isAvailable: boolean; isAgeRestricted: boolean;
  modifierGroups: { id: string; name: string; minSelect: number; maxSelect: number;
    modifiers: { id: string; name: string; priceCents: number; isAvailable: boolean }[] }[] }
type AdminCategory = { id: string; name: string; isActive: boolean; position: number;
  products: AdminProduct[] }
```

### Imágenes

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `POST /panel/images` | multipart, campo `file` | 201 `{"imageKey"}` |
| `GET /public/images/{key...}` | | la imagen, `Cache-Control: public, max-age=31536000, immutable` |

- Máximo 5 MB. Se valida el **tipo real** (bytes, no la extensión): JPEG, PNG o WebP.
- Se **recodifica** a JPEG de máximo 1200 px de lado (quita metadatos y
  cualquier contenido escondido). Si no se puede decodificar: 422 `INVALID_IMAGE`.
- `imageKey`: `stores/<storeID>/<uuid>.jpg`. Se guarda en `MEDIA_DIR`
  (volumen de Docker). El GET valida la llave con la misma regla que
  `frontend/lib/images.ts` y nunca sale de `MEDIA_DIR`.
- Frontend: `NEXT_PUBLIC_IMAGE_BASE_URL` sigue en `/images` para `demo/...`;
  las llaves `stores/...` se sirven desde `/api/public/images/`.
  `lib/images.ts` decide la base según el prefijo.

### Puntos QR

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `GET /panel/service-points` | | `{"points": [Point]}` (activos e inactivos) |
| `POST /panel/service-points` | `{"label", "kind", "fulfillment"}` o `{"prefix": "Mesa", "from": 1, "to": 10, "kind", "fulfillment"}` | 201 `{"points": [Point]}` |
| `PATCH /panel/service-points/{id}` | `{"label"?, "isActive"?}` | `Point` |
| `POST /panel/service-points/{id}/regenerate` | | `Point` con token nuevo (el QR viejo deja de servir) |
| `GET /panel/service-points/{id}/qr.png` | | PNG del QR (512 px) con la URL pública |

```ts
type Point = { id: string; label: string; kind: "table"|"bar"|"counter"|"storefront";
  fulfillment: "serve"|"pickup"; isActive: boolean; qrToken: string; url: string }
```
`url` = `PUBLIC_BASE_URL` + `/m/` + token (si no está configurada,
`http://localhost:3000`). Etiquetas únicas por local: 409 `LABEL_TAKEN`.

## 2. Pedidos (agente `orders-backend`)

### `POST /public/orders`

Encabezado obligatorio `Idempotency-Key: <uuid>` (si falta o no es UUID: 400
`IDEMPOTENCY_KEY_REQUIRED`). El cuerpo rechaza campos desconocidos.

```json
{
  "qrToken": "…22 chars…",
  "customerName": "Ana",
  "paymentMethod": "counter",
  "tip": { "kind": "none" | "percent" | "amount", "percent": 10, "amountCents": 300000 },
  "notes": "",
  "items": [{ "productId": "…", "modifierIds": ["…"], "quantity": 2, "notes": "" }]
}
```

- 201 la primera vez, 200 si la llave ya existía (mismo cuerpo de respuesta):
  `{"trackingToken", "number", "status", "totalCents"}`.
- `customerName`: 1 a 40 caracteres, obligatorio. Notas: hasta 140.
- 1 a 50 ítems; cantidad 1 a 50.
- `tip.percent`: 5, 10 o 15. `tip.amountCents`: múltiplo de 100, entre 0 y el subtotal.
- Errores:

| Código | HTTP | Cuándo |
|---|---|---|
| `QR_NOT_FOUND` | 404 | token inválido |
| `STORE_CLOSED` | 409 | local cerrado |
| `PAYMENT_METHOD_UNAVAILABLE` | 422 | `online` (llega en la fase 3) o el local no acepta caja |
| `PRODUCT_UNAVAILABLE` | 409 | `details.productIds`: los agotados, archivados o inexistentes |
| `INVALID_ITEMS` | 422 | opciones que no son del producto, agotadas, o fuera de mínimo/máximo |
| `TIPS_DISABLED` | 422 | propina en un local sin propina |
| `INVALID_REQUEST` | 400 | JSON mal formado o campos desconocidos |
| `RATE_LIMITED` | 429 | más de 10 pedidos por minuto por IP o por punto QR |

### Totales (una sola implementación, `internal/order/pricing.go`)

```
unitario  = precio + suma(opciones)
línea     = unitario × cantidad                    (impuesto incluido)
tarifa    = la del producto, o la del local
base      = redondeoPeso(línea × 10000 / (10000 + tarifa))
imp_línea = línea − base
subtotal  = Σ línea      impuesto = Σ imp_línea
propina   = redondeoPeso(subtotal × % / 100) o el valor fijo
total     = subtotal + propina
redondeoPeso(n/d) = el múltiplo de 100 centavos más cercano, mitades hacia arriba
```
Ejemplo obligatorio en pruebas: línea de 5.400.000 al 8 % → impuesto 400.000.

### Seguimiento del cliente

`GET /public/orders/{trackingToken}` (resuelve con `tenant.ResolveTracking`):

```ts
type Tracking = {
  store: { name: string; hasPreparation: boolean };
  theme: Theme;                    // el mismo del catálogo
  qrToken: string | null;          // para volver al catálogo; null si el punto ya no existe
  number: number;
  status: "awaiting_payment"|"received"|"preparing"|"ready"|"delivered"|"cancelled"|"expired";
  paymentMethod: "counter"|"online";
  latePayment: boolean;
  point: { label: string; kind: string; fulfillment: "serve"|"pickup"; showLabel: boolean };
  customerName: string;
  items: { name: string; quantity: number; unitPriceCents: number; totalCents: number;
           modifiers: string[]; notes: string }[];
  subtotalCents: number; taxCents: number; tipCents: number; totalCents: number;
  createdAt: string; expiresAt: string;
}
```
404 `ORDER_NOT_FOUND` si el token no existe.

### Tablero de caja

`GET /panel/orders` → `{"orders": [BoardOrder], "hasPreparation": bool, "serverTime": string}`.
Incluye: `awaiting_payment` de pago en caja sin vencer, `received`, `preparing`,
`ready`, y los `delivered` de las últimas 3 horas. Los pedidos en línea sin
pagar **no** se muestran (regla de PRODUCTO.md). Orden: más antiguo primero.

```ts
type BoardOrder = {
  id: string; number: number; status: Tracking["status"];
  pointLabel: string; pointKind: string; fulfillment: "serve"|"pickup";
  customerName: string; paymentMethod: "counter"|"online";
  paid: boolean; latePayment: boolean; verifyAge: boolean;
  items: Tracking["items"]; notes: string; totalCents: number;
  createdAt: string; expiresAt: string;
}
```

### Acciones de caja

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `POST /panel/orders/{id}/confirm-cash` | | `BoardOrder` |
| `POST /panel/orders/{id}/transition` | `{"to", "reason"?}` | `BoardOrder` |

- `confirm-cash`: solo pedidos `counter` en `awaiting_payment` o `expired`.
  Crea un pago `approved` (referencia `counter-<orderId>`, `account_id NULL`,
  `confirmed_by NULL` mientras no hay login) y aplica el evento de pago
  aprobado. Desde `expired` marca `latePayment`. Repetirlo: 409 `ALREADY_PAID`.
- Transiciones inválidas: 409 `INVALID_TRANSITION` con `details.from` y `details.to`.
- Cancelar `received`, `preparing` o `ready` exige `reason` (422 `REASON_REQUIRED`).

### Máquina de estados

| Desde | Evento o destino | Hacia | Condición |
|---|---|---|---|
| awaiting_payment | pago aprobado | received | |
| awaiting_payment | vencer (sistema) | expired | `expires_at < now()` |
| awaiting_payment | cancelled | cancelled | |
| expired | pago aprobado | received | marca `late_payment` |
| received | preparing | preparing | `has_preparation` |
| received | delivered | delivered | **sin** `has_preparation` |
| preparing | ready | ready | |
| ready | delivered | delivered | |
| received, preparing, ready | cancelled | cancelled | con motivo |
| cancelled | pago aprobado | cancelled | registra el pago, no cambia estado (fase 3 alerta) |

Cada transición, en **una** transacción: `SELECT … FOR UPDATE`, `UPDATE`,
`INSERT order_events`, y
`SELECT pg_notify('orders', json_build_object('store_id', …, 'order_id', …)::text)`.

Vencimiento: tarea cada 30 s con `stores_with_expired_orders()` y, por local,
`FOR UPDATE SKIP LOCKED`. `order.StartExpiryWorker(ctx, pool, log)`.

## 3. Tiempo real (agente `realtime`)

Canal de PostgreSQL: `orders`. Carga útil: `{"store_id": "<uuid>", "order_id": "<uuid>"}`.

```go
// internal/realtime
type Event struct { Kind string; OrderID uuid.UUID } // Kind: "order" | "resync"
func NewHub(databaseURL string, log *slog.Logger) *Hub
func (h *Hub) Run(ctx context.Context)          // LISTEN con reconexión y backoff
func (h *Hub) Subscribe(storeID uuid.UUID, orderID *uuid.UUID) (<-chan Event, func())
```

Formato SSE (`Content-Type: text/event-stream`, `Cache-Control: no-cache`,
`X-Accel-Buffering: no`):

```
event: resync          ← siempre al conectar, y a todos tras reconectar el LISTEN
data: {}

event: order
data: {"orderId":"…"}

: ping                  ← cada 20 s
```

| Ruta | Filtra |
|---|---|
| `GET /panel/orders/stream` | todos los pedidos del local (`auth.FromContext`) |
| `GET /public/orders/{trackingToken}/stream` | solo ese pedido |

El cliente **no confía** en el contenido del evento: al recibir `order` o
`resync`, y al reconectar, vuelve a pedir `GET /panel/orders` o el seguimiento.

## 4. Pantallas

### Cliente (agente `customer-web`)

- `/m/[token]`: la hoja "Tu pedido" se vuelve checkout: nombre (obligatorio),
  propina si `acceptsTips` ("Sin propina" elegido al inicio, 5 %, 10 %, otro
  valor), botón **"Pedir y pagar en caja · $X"**. Genera la `Idempotency-Key`
  al abrir el checkout y la reutiliza en reintentos. Si responde
  `PRODUCT_UNAVAILABLE`, marca esos productos y no vacía el carrito.
  Al crear el pedido: vacía el carrito y va al seguimiento.
- `/m/[token]/pedido/[tracking]`: con el tema del local. Número grande, estado
  y qué sigue:
  - `awaiting_payment`: "Paga en la caja. Muestra este número: 12" + total y minutos para vencer.
  - `received`: "Recibimos tu pedido".
  - `preparing`: "Estamos preparando tu pedido".
  - `ready` + `serve`: "Tu pedido está listo. Te lo llevamos a {label}".
  - `ready` + `pickup`: "Tu pedido está listo. Pasa a recogerlo en {label}".
  - `delivered`: "Pedido entregado. ¡Gracias!".
  - `expired`: "Tu pedido venció porque no se pagó a tiempo".
  - `cancelled`: "El local canceló tu pedido".
  - Sin conexión: aviso fijo. Se actualiza por SSE.
- El catálogo muestra "Tus pedidos" (los `trackingToken` de ese QR guardados en
  `localStorage`, clave `pqr:orders:v1:<qrToken>`), con enlace al seguimiento.

### Panel (agente `panel-web`)

Ruta base `/panel`. Sin login: `/panel` lista los locales y deja crear uno;
`/panel/[slug]/…` es el panel de ese local. El cliente HTTP del panel manda
`X-Store-Slug` en cada petición. Tokens `--p-*`, letra Archivo, números tabulares.

1. **Inicio** `/panel/[slug]`: estado abierto/cerrado con un interruptor
   grande, accesos a Caja, Catálogo, Puntos QR, Diseño y Ajustes, y un
   recordatorio de qué falta ("Aún no tienes productos", "Aún no tienes QR").
2. **Caja** `/panel/[slug]/caja`: botón "Activar sonido y empezar turno";
   columnas Por cobrar, Nuevos, Preparando, Listos (sin preparación: Por
   cobrar, Por entregar, Entregados). Tarjeta: punto como dato más grande
   ("Mesa 7"; si es el local completo, el número), número, productos con
   opciones y notas, minutos, total, "Verificar edad", "Pago tardío". Un botón
   grande avanza ("Confirmar pago · $X", "Empezar a preparar", "Marcar listo",
   "Entregar"). Cancelar en un menú secundario, pidiendo motivo cuando aplique.
   Sonido y resalte al entrar un pedido hasta que lo toquen. Aviso fijo "Sin
   conexión. Los pedidos pueden no estar al día" si el SSE se cae.
3. **Catálogo** `/panel/[slug]/catalogo`: categorías y productos en una sola
   pantalla; formulario de producto con foto (subir y ver), precio en pesos
   (se envía en centavos), opciones, +18; interruptor "Disponible" en la
   lista; subir y bajar para ordenar.
4. **Puntos QR** `/panel/[slug]/qr`: crear "Mesa 1 a Mesa N" de una vez o uno
   suelto; ver, descargar e **imprimir** los QR (página de impresión con un QR
   por tarjeta y su etiqueta; el navegador guarda como PDF); regenerar uno.
5. **Diseño** `/panel/[slug]/diseno`: preset, color de marca, layout; vista
   previa del catálogo a un lado; muestra el error de contraste en palabras.
6. **Ajustes** `/panel/[slug]/ajustes`: nombre, propina, preparación, tarifa
   de impuesto en % (se envía en bps).

Precios en pantalla con `formatCOP`. El dueño escribe pesos ("28000"); el panel
convierte a centavos.

## 5. Cambios posteriores (integración, endurecimiento)

Códigos de error agregados (el frontend debe traducirlos):

| Código | HTTP | Dónde | Mensaje sugerido |
|---|---|---|---|
| `TOO_MANY_PENDING` | 429 | `POST /public/orders` | "Hay demasiados pedidos sin pagar en esta mesa. Pide ayuda en la caja." |
| `IMAGE_TOO_MANY_PIXELS` | 422 | `POST /panel/images` | "Esa foto es demasiado grande. Usa una de menos de 24 megapíxeles." |
| `BUSY` | 503 | `POST /panel/images` | "Estamos procesando otras fotos. Intenta de nuevo en unos segundos." |
| `RATE_LIMITED` | 429 | `POST /panel/images` | "Subiste muchas fotos seguidas. Espera un minuto." |
| `FORBIDDEN_ORIGIN` | 403 | panel, métodos que cambian datos | "Esta acción solo se puede hacer desde el panel." |
| `UNSUPPORTED_MEDIA_TYPE` | 415 | panel, cuerpo que no es JSON ni multipart | — |
| `INVALID_IMAGE_KEY` | 422 | `PUT /panel/theme` (logo, portada), productos | — |
| `VALIDATION_ERROR`, `INVALID_CATEGORY`, `INVALID_IDS`, `SKU_TAKEN`, `CATEGORY_HAS_ORDERS`, `*_NOT_FOUND`, `IMAGE_TOO_LARGE` | | panel (owner-backend) | ver `frontend/lib/panel/errors.ts` |

Seguimiento y SSE público:
- `GET /public/orders/{trackingToken}` responde 404 `ORDER_NOT_FOUND` si el pedido tiene más de 7 días.
- El stream público responde 404 si el pedido está `delivered`, `cancelled`, `expired` hace más de 2 h, o tiene más de 7 días. Si el pedido termina con el stream abierto, el servidor manda `order` y cierra. Cada conexión dura como máximo 2 h.
- **Frontend:** con el pedido en un estado final, pasa `url = null` a `useEventStream` (si no, reintenta ante el 404 y muestra "Sin conexión").

Tema: `logoKey` y `coverKey` (opcionales; `null` para quitar) en `PUT /panel/theme` y en el `Theme` del catálogo y del seguimiento (agente `branding`).

Caja (agente `polish`):
- `BoardOrder` tiene además `servicePointId: string`.
- `POST /panel/orders/discard-pending` con `{"servicePointId"}` → 200 `{"cancelled": n}`. Cancela, por la máquina de estados y con motivo "Descartado desde la caja", los pedidos de ese punto en `awaiting_payment`, pago en caja y sin pagar. Errores: 404 `POINT_NOT_FOUND` (otro local o inexistente), 400 `INVALID_REQUEST`, 401 `NO_STORE`.

## 6. Pago por transferencia con comprobante (fase "pagos")

Decisión del dueño del producto: en vez de una pasarela, el cliente transfiere
**directo al local** (Bancolombia, Nequi o Nu) y, si quiere, sube la captura.
La plataforma nunca recibe el dinero (regla 5). **El comprobante no confirma
nada: confirma una persona del local** después de ver el dinero en su app del
banco (regla 3, ver CLAUDE.md). Todo es opcional por local: el pago en caja
sigue igual.

Migración `00004_transfer_payments.sql` (ya aplicada en desarrollo y pruebas):
`payment_method` tiene `transfer`; `stores.accepts_transfer`,
`stores.prepare_before_payment`; `orders.payment_claimed_at`,
`orders.payment_rejected_at`, `orders.payment_rejected_reason`; tablas
`store_payment_methods` y `payment_proofs` (con RLS); enum `proof_status`;
`stores_with_expired_orders()` ya ignora pedidos con `payment_claimed_at`;
`stores_with_old_proofs()` para la retención; índice `order_events_order_idx`.

### 6.1 Local (agente `pay-owner-backend`)

`Store` agrega (y `PATCH /panel/store` acepta):
```ts
acceptsTransfer: boolean;      // por defecto false
prepareBeforePayment: boolean; // por defecto false: la cocina espera el pago
```
- `acceptsTransfer: true` sin ningún medio activo: 422 `NO_PAYMENT_METHODS`.
- `acceptsCounter` y `acceptsTransfer` los dos en false: 422 `NO_PAYMENT_OPTION`.
- `tenant.PublicStore` (catálogo y pedidos) ya trae `acceptsTransfer` y
  `prepareBeforePayment` (lo hizo el coordinador). El catálogo **no** trae los
  datos de las cuentas: llegan en el seguimiento.

Medios de pago del local:

| Método y ruta | Cuerpo | Respuesta |
|---|---|---|
| `GET /panel/payment-methods` | | `{"methods": [PaymentMethod], "updatedAt": string \| null}` |
| `PUT /panel/payment-methods` | `{"methods": [PaymentMethodInput]}` | lo mismo que el GET |

```ts
type PaymentMethod = {
  id: string;
  provider: "bancolombia" | "nequi" | "nu";
  accountType: "savings" | "checking" | "phone" | "key"; // ahorros, corriente, celular, llave Bre-B
  accountNumber: string;   // normalizado (sin espacios ni guiones salvo en llaves)
  holderName: string;      // 1..80, "A nombre de …"
  qrImageKey: string | null; // de POST /panel/images (público a propósito)
  note: string;            // 0..140, p. ej. "Escribe tu número de pedido"
  isActive: boolean;
}
type PaymentMethodInput = Omit<PaymentMethod, "id"> & { id?: string }; // id: actualizar; sin id: nuevo
```
- `PUT` **reemplaza** la lista completa, en el orden recibido (posición), en
  una transacción. Máximo 5. Los que no vienen se borran.
- Tipos permitidos: `bancolombia`: savings, checking, key; `nequi`: phone, key;
  `nu`: savings, key.
- Validación: `savings`/`checking`: solo dígitos, 6 a 20 (se quitan espacios y
  guiones); `phone`: 10 dígitos que empiezan por 3 (se quitan espacios, guiones
  y un `+57` inicial); `key` (llave Bre-B): 3 a 60 caracteres de
  `[A-Za-z0-9@._+-]`, sin espacios. Errores: 422 `VALIDATION_ERROR` con
  `details: {"index": n, "field": "accountNumber"|"holderName"|"accountType"|"note"}`.
- `qrImageKey` de otro local o inválida: 422 `INVALID_IMAGE_KEY` (usa `media.KeyAllowedFor`).
- Si después del PUT no queda ningún medio activo, `accepts_transfer` pasa a
  false en la misma transacción.
- `updated_at` de una fila solo cambia si cambió algún valor. `updatedAt` de la
  respuesta = el más reciente (o el de un borrado). El panel avisa si es de las
  últimas 24 h (protección contra cambio de cuenta; el login llega después).

Comprobantes en `internal/media/proof.go` (firmas fijadas, hoy stubs):
`SaveProof(storeID, data) (ProofImage{Key, SHA256, DHash}, error)`,
`OpenProof(storeID, key) (io.ReadCloser, error)`, `DeleteProof(key) error`,
`HammingDistance(a, b) int`, `ErrProofNotFound`. Exporta `ErrBusy` (hoy
`errBusy`) para que `order` responda 503. Llaves
`private/proofs/<storeID>/<uuid>.jpg`; el GET público de imágenes **nunca**
las sirve (agrega una prueba). Recodifica a JPEG, lado máximo 1600 px, sin
metadatos. `DHash`: difference hash 8×8 en escala de grises.

### 6.2 Pedidos (agente `pay-orders-backend`)

Firmas ya cambiadas por el coordinador: `order.PublicRoutes(r, pool, log, proofs *media.Store)`,
`order.PanelRoutes(r, pool, log, proofs)`, `order.StartExpiryWorker(ctx, pool, log, proofs)`.

**Crear pedido:** `paymentMethod: "transfer"` se acepta si el local tiene
`acceptsTransfer`; si no, 422 `PAYMENT_METHOD_UNAVAILABLE`. Mismo vencimiento
(20 min) y mismos topes que en caja.

**Seguimiento** (`Tracking`) agrega:
```ts
paymentMethod: "counter" | "transfer" | "online";
paid: boolean;
paymentClaimed: boolean;           // dijo "Ya pagué" y nadie lo ha revisado
paymentRejection: { reason: string; at: string } | null; // último "No llegó"; se limpia al volver a reclamar
proofsLeft: number;                // 3 − comprobantes subidos
transfer: {                         // solo transfer y sin pagar; si no, null
  reference: string;               // "Pedido 23"
  methods: { provider; accountType; accountNumber; holderName; qrImageKey; note }[]; // activos, en orden
} | null;
```

**"Ya pagué":** `POST /public/orders/{trackingToken}/payment-claim`,
`multipart/form-data` con el campo `file` **opcional** (la captura). Responde
200 `Tracking`.
- Solo `transfer` (si no, 409 `NOT_TRANSFER`), sin pagar (409 `ALREADY_PAID`),
  y no `cancelled` (409 `ORDER_CLOSED`). En `expired` sí se acepta (la caja
  puede confirmarlo como pago tardío).
- Con `file`: máximo 3 por pedido (409 `PROOF_LIMIT`); `media.SaveProof`;
  fila `payment_proofs` `pending`. Errores de imagen como en el panel:
  422 `INVALID_IMAGE`, 413 `IMAGE_TOO_LARGE`, 422 `IMAGE_TOO_MANY_PIXELS`, 503 `BUSY`.
- Marca `payment_claimed_at = now()` y limpia `payment_rejected_*`.
- Límite: 10 por minuto por IP y 5 por minuto por pedido: 429 `RATE_LIMITED`.
- `pg_notify` como cualquier cambio (la caja y el seguimiento se actualizan).
  Registra en `order_events` con `from_status = to_status = estado actual` y
  `reason` = `payment_claimed`. Lo mismo, con su `reason`, para
  `payment_rejected` y `payment_recorded` (pago registrado sin cambio de estado).

**Tablero** (`BoardOrder`) agrega:
```ts
paymentMethod: "counter" | "transfer" | "online";
paymentClaimed: boolean;
proofs: { id: string; status: "pending"|"accepted"|"rejected"; createdAt: string;
          duplicateOfNumber: number | null }[]; // más nuevo primero, máx. 3
```
y la respuesta agrega `prepareBeforePayment: boolean`. El tablero además
incluye: pedidos **entregados sin pagar** (sin límite de tiempo, hasta que se
paguen o se cierren) y **vencidos con "Ya pagué"** sin revisar (últimas 24 h).
`duplicateOfNumber`: el número de otro pedido del mismo local, de los últimos
30 días, con un comprobante de igual `sha256` o `HammingDistance(dhash) <= 6`.

Ver la captura: `GET /panel/orders/{id}/proofs/{proofId}` → `image/jpeg`,
`Cache-Control: private, no-store`; de otro pedido o local: 404 `PROOF_NOT_FOUND`.

**Acciones de caja nuevas:**

| Método y ruta | Cuerpo | Qué hace |
|---|---|---|
| `POST /panel/orders/{id}/confirm-payment` | | Generaliza `confirm-cash` (que queda como alias). `counter` o `transfer`, sin pagar. Desde `awaiting_payment`/`expired`: evento pago aprobado (→ `received`; desde `expired` marca `latePayment`). Desde `received`/`preparing`/`ready`/`delivered` sin pagar: registra el pago sin cambiar el estado. Comprobantes `pending` → `accepted`. Pago con referencia `counter-<id>` o `transfer-<id>`. 409 `ALREADY_PAID`. |
| `POST /panel/orders/{id}/reject-payment` | `{"reason"}` (1..200, obligatorio: 422 `REASON_REQUIRED`) | Solo `transfer` sin pagar con `paymentClaimed` (si no, 409 `NOTHING_TO_REJECT`). Comprobantes `pending` → `rejected` con el motivo; `payment_claimed_at = NULL`; guarda `payment_rejected_*`. Si está en `awaiting_payment`: `expires_at = greatest(expires_at, now() + 10 min)`. |
| `POST /panel/orders/{id}/accept-unpaid` | | Solo si el local tiene `prepareBeforePayment` (si no, 409 `PREPAY_REQUIRED`). `awaiting_payment` → `received` **sin pagar**. |

Las tres responden `BoardOrder`. `discard-pending` también descarta pedidos
`transfer` sin "Ya pagué".

**Máquina de estados**, filas nuevas:

| Desde | Evento o destino | Hacia | Condición |
|---|---|---|---|
| awaiting_payment | aceptar sin pago | received | `prepare_before_payment`; `paid_at` sigue NULL |
| received, preparing, ready, delivered | pago aprobado | (el mismo) | sin pagar; registra `paid_at` |
| delivered | cancelled | cancelled | sin pagar y con motivo ("No pagó") |

Vencimiento: no vence un pedido con `payment_claimed_at`. Topes de pendientes:
cuentan todos los `awaiting_payment` (con o sin "Ya pagué").

Seguimiento en vivo (`order.PublicStreamAllowed`): también se puede seguir un
pedido `delivered` **sin pagar** y un `expired` con "Ya pagué".

**Retención:** en la tarea horaria, por cada local de
`stores_with_old_proofs()`: borra el archivo (`DeleteProof`) y luego la fila
de los comprobantes de más de 30 días. Si borrar el archivo falla, deja la
fila para reintentar.

### 6.3 Pantallas

**Panel (agente `pay-panel-web`):**
- **Ajustes → "Cómo te pagan"**: interruptores "Pago en caja" (`acceptsCounter`)
  y "Transferencia" (`acceptsTransfer`; si no hay medios, abre el formulario);
  lista de medios (tarjeta por medio: banco, tipo, número, titular, QR
  opcional subido con `POST /panel/images`, nota; agregar hasta 5, editar,
  quitar, activar); vista previa "Así lo verá tu cliente"; aviso si
  `updatedAt` es de las últimas 24 h ("Cambiaste tus datos de pago hace 5 min");
  interruptor "Preparar antes de confirmar el pago" (`prepareBeforePayment`),
  con ayuda: "Útil si tus clientes pagan al final".
- **Guía `empezar`**: en el paso de abrir, un bloque corto "¿Cómo te pagan?"
  (en caja ya viene activo; enlace para agregar transferencia en Ajustes).
- **Caja**: insignias "Efectivo"/"Transferencia", "Ya pagó · por verificar"
  (`paymentClaimed`), "Sin pagar" (después de recibido). Comprobante: miniatura
  (se pide con `fetch` y `X-Store-Slug`, se muestra como blob URL: `<img src>`
  no puede mandar el encabezado); al tocarla, vista grande con "Busca $45.000 ·
  Pedido 23" y el aviso "Este comprobante ya se usó en el pedido #12".
  Botones: "Pago recibido · $X" (`confirm-payment`), "No llegó" (pide motivo;
  solo con `paymentClaimed`), "Preparar sin pago" (`accept-unpaid`, solo con
  `prepareBeforePayment`). Entregados sin pagar se ven aparte ("Por cobrar")
  con "Pago recibido" y, en el menú, "No pagó" (cancela con motivo). Sonido y
  resalte cuando llega un "Ya pagué", igual que un pedido nuevo.

**Cliente (agente `pay-customer-web`):**
- **Checkout**: si el local acepta las dos, elegir "Pagar en caja" o
  "Transferencia (Bancolombia, Nequi, Nu)"; si solo una, ya viene elegida.
  Botón "Pedir y pagar en caja · $X" o "Pedir y pagar por transferencia · $X".
- **Seguimiento con `transfer` sin pagar**: "Transfiere $45.000" con botón
  Copiar; una tarjeta por medio (banco, tipo, número con Copiar, "A nombre de
  …", nota, QR con "Descargar"); "En la descripción escribe: Pedido 23" con
  Copiar; "Abre tu app, paga y vuelve aquí". Botón **"Ya pagué"** → hoja
  "Sube la captura (opcional)" con "Enviar" y "Enviar sin captura".
  Recordatorio: el cliente **no puede escanear un QR en su propia pantalla**;
  lo principal es copiar el número.
- Con `paymentClaimed`: "Estamos verificando tu pago" (sin cuenta regresiva) y
  "Subir otra captura" si `proofsLeft > 0`. Con `paymentRejection`: "El local
  no encontró tu pago: {motivo}. Revisa y vuelve a intentarlo, o paga en la
  caja", y otra vez "Ya pagué".
- Pedido en preparación **sin pagar** (local con `prepareBeforePayment`):
  avance normal y un bloque "Pendiente de pago" (los datos de transferencia,
  o "Paga en la caja al final" si es en caja).
- `useEventStream`: `url = null` solo con `cancelled`, `delivered` **pagado**,
  o `expired` sin "Ya pagué".
- Traduce los códigos nuevos: `NOT_TRANSFER`, `ALREADY_PAID`, `ORDER_CLOSED`,
  `PROOF_LIMIT`, `INVALID_IMAGE`, `IMAGE_TOO_LARGE`, `IMAGE_TOO_MANY_PIXELS`,
  `BUSY`, `RATE_LIMITED`.

### 6.4 Endurecimiento (revisión de seguridad; migración `00005_payment_hardening.sql` ya aplicada)

Agentes: `pay-harden-backend` (backend/internal/order/**, backend/internal/media/**,
db/queries/order/**) y `pay-harden-web` (frontend: panel y seguimiento del cliente).

1. **Plazo de revisión de "Ya pagué": 2 horas** (`order.ClaimReviewWindow = 2 * time.Hour`,
   igual a la función SQL `stores_with_expired_orders()` de la 00005). Un pedido
   `awaiting_payment` con `expires_at` pasado vence si **no** tiene "Ya pagué" **o**
   si `payment_claimed_at < now() - 2 h`. Aplica a `LockExpiredOrderIDs` y a
   `CountPendingOrders` (un "Ya pagué" de más de 2 h con plazo vencido ya no cuenta).
2. **Máximo 3 "Ya pagué" por pedido** (contando `order_events` con
   `reason = 'payment_claimed'`). El 4.º → 409 `CLAIM_LIMIT` "Ya avisaste tu pago
   varias veces. Acércate a la caja." `Tracking` agrega `claimsLeft` (int, 0..3).
   El cliente oculta "Ya pagué" / "Subir otra captura" con `claimsLeft = 0` y
   muestra "Acércate a la caja para resolver tu pago".
3. **`discard-pending`** también descarta pedidos `transfer` con "Ya pagué" cuyo
   `payment_claimed_at` tenga más de 30 minutos. El panel ajusta el texto de
   confirmación: "Se cancelan los pedidos sin pagar de este punto, incluidos los
   que dijeron 'Ya pagué' hace más de 30 minutos."
4. **"No llegó" sin capturas sin ver:** `reject-payment` acepta
   `{"reason", "latestProofId"}`. `latestProofId` (string o `null`) es la captura
   más nueva que la caja tenía en pantalla. Si existe una captura `pending` más nueva
   que esa (o cualquier `pending` cuando llega `null`) → 409 `NEW_PROOF`
   "Llegó una captura nueva. Revísala antes de responder." Si el campo no viene,
   se comporta como antes (compatibilidad). El panel siempre lo envía y, ante
   `NEW_PROOF`, recarga el tablero y lo dice.
5. **Duplicados guardados al subir**, en `payment_proofs.duplicate_of_number` y
   `duplicate_kind`: `exact` si otra captura del local (30 días, otro pedido) tiene
   el mismo `sha256`; si no, `similar` si dHash a distancia ≤ 6. `BoardProof` agrega
   `duplicateKind: "exact" | "similar" | null` junto a `duplicateOfNumber`.
   Panel: `exact` → aviso fuerte "Esta captura es igual a la del Pedido N";
   `similar` → aviso suave "Se parece a la del Pedido N. Revisa el monto y la hora."
   Se quita el cálculo `LATERAL` de `ListBoardProofs`.
6. **Capturas por el límite de subidas del local**: `SaveProof` pasa por el
   limitador por local de `media` (el mismo de `Save` o uno propio). Si se excede → 429
   `RATE_LIMITED`.
7. **Limitador por pedido con la llave real**: el límite de 5/min por pedido usa
   `order:<orderID>` **después** de `tenant.ResolveTracking`; un token inexistente
   no crea llaves. El de 10/min por IP se queda antes.
8. **Barrido de archivos huérfanos**: la tarea horaria también recorre
   `private/proofs/<store>/` y borra los archivos con fecha de modificación de más
   de 30 días, tengan o no fila (cubre caídas a mitad de subida y cascadas al borrar
   locales o pedidos). Función en `media` (p. ej. `SweepOldProofs(olderThan)`),
   llamada desde `order.StartExpiryWorker`.

# Wompi: documentación verificada y propuesta para la fase 3

Autor: agente `wompi-docs` (ola 1). Fecha de consulta: **2026-12-24**.
Este documento no contiene llaves reales. Todo valor con forma de llave es un
prefijo o un ejemplo ficticio.

Las propuestas de la sección 3 son **borradores**: el coordinador fija los
contratos de la ola 2 y escribe la migración.

---

## 1. Qué se verificó

Páginas consultadas (todas cargaron):

| Abreviatura | URL |
|---|---|
| [CHK] | https://docs.wompi.co/docs/colombia/widget-checkout-web/ |
| [ENV] | https://docs.wompi.co/docs/colombia/ambientes-y-llaves/ |
| [EVT] | https://docs.wompi.co/docs/colombia/eventos/ |
| [TXN] | https://docs.wompi.co/docs/colombia/transacciones/ (y su versión en inglés `https://docs.wompi.co/en/docs/colombia/transacciones/`) |
| [SBX] | https://docs.wompi.co/docs/colombia/datos-de-prueba-en-sandbox/ |
| [MET] | https://docs.wompi.co/docs/colombia/metodos-de-pago/ |
| [ACC] | https://docs.wompi.co/docs/colombia/tokens-de-aceptacion/ |

No se consultó la referencia del API (`docs.wompi.co/reference`). Lo que solo
estaría allí se marca como **no verificado**.

### 1.1 Ambientes y llaves [ENV]
- URL base del API. Sandbox: `https://sandbox.wompi.co/v1`. Producción:
  `https://production.wompi.co/v1`. Son dos API separadas y los datos de una
  no existen en la otra. Lo único que cambia es la URL base.
- Cuatro llaves por ambiente:

| Llave | Prefijo sandbox | Prefijo producción | ¿Secreta? |
|---|---|---|---|
| Pública | `pub_test_` | `pub_prod_` | No |
| Privada | `prv_test_` | `prv_prod_` | Sí |
| Eventos | `test_events_` | `prod_events_` | Sí |
| Integridad | `test_integrity_` | `prod_integrity_` | Sí |

- Las llaves se obtienen en `comercios.wompi.co`. El secreto de eventos está
  en "Mi cuenta" → "Secretos para integración técnica" [EVT]. [ENV] no dice
  dónde están las demás dentro del dashboard.

### 1.2 Checkout web (redirección) y widget [CHK]
- **Redirección (Web Checkout):** `GET https://checkout.wompi.co/p/` con
  parámetros en la URL. Es la misma URL en sandbox y en producción; el
  ambiente lo define la llave pública (`pub_test_` o `pub_prod_`).
- Parámetros obligatorios: `public-key`, `currency`, `amount-in-cents`,
  `reference`, `signature:integrity`.
- Parámetros opcionales: `redirect-url`, `expiration-time`,
  `tax-in-cents:vat`, `tax-in-cents:consumption`, `customer-data:email`,
  `customer-data:full-name`, `customer-data:phone-number`,
  `customer-data:legal-id`, `customer-data:legal-id-type` y
  `shipping-address:*`. Si se usa una dirección de envío, son obligatorios
  `address-line-1`, `country`, `phone-number`, `city` y `region`.
- **Widget:** usa el script `https://checkout.wompi.co/widget.js` con
  `data-render="button"`. Recibe los mismos parámetros con prefijo `data-`
  (por ejemplo `data-public-key` y `data-signature:integrity`).
- **Retorno:** Wompi redirige a `redirect-url` y agrega `?id=<transaction_id>`.
  La documentación dice que el retorno es **solo informativo** y que
  "la consulta de transacciones desde el frontend ya no está soportada".
  El pago se valida en el servidor.
- **Moneda:** solo `COP`. **Monto:** en centavos (COP $95.000 = `9500000`).
  `tax-in-cents` es informativo y no se suma al total.
- **Firma de integridad:** SHA-256 en hexadecimal, calculada en el servidor:
  - sin vencimiento: `<reference><amountInCents><currency><integritySecret>`
  - con vencimiento: `<reference><amountInCents><currency><expirationTime><integritySecret>`
  - El secreto de integridad no es la llave privada ni la pública. Nunca va
    al navegador.
- **`expiration-time`:** fecha ISO 8601 en UTC. Muestra una cuenta regresiva
  hasta que vence el inicio del pago. Si se envía, **entra en la firma**.

### 1.3 Eventos (webhook) [EVT]
- Tipos: `transaction.updated`, `nequi_token.updated` y
  `bancolombia_transfer_token.updated`. La lista puede crecer.
- Estructura de `transaction.updated` (ejemplo oficial resumido):
  ```json
  {
    "event": "transaction.updated",
    "data": { "transaction": {
      "id": "1234-1610641025-49201", "amount_in_cents": 4490000,
      "reference": "MZQ3X2DE2SMX", "customer_email": "…", "currency": "COP",
      "payment_method_type": "NEQUI", "redirect_url": "…", "status": "APPROVED",
      "shipping_address": null, "payment_link_id": null, "payment_source_id": null } },
    "environment": "prod",
    "signature": {
      "properties": ["transaction.id", "transaction.status", "transaction.amount_in_cents"],
      "checksum": "3476DDA5…8BD0" },
    "timestamp": 1530291411,
    "sent_at": "2018-07-20T16:45:05.000Z"
  }
  ```
- `environment` es `"test"` (sandbox) o `"prod"`.
- **Firma:**
  1. Por cada ruta de `signature.properties`, en el orden en que llega, se
     toma el valor dentro de `data` (por ejemplo `transaction.id` →
     `data.transaction.id`) y se concatena.
  2. Se agrega `timestamp`, que es un entero UNIX.
  3. Se agrega el secreto de eventos.
  4. Se aplica SHA-256 y se compara con `signature.checksum`.

  Con el ejemplo de la documentación, la cadena antes del secreto es
  `1234-1610641025-49201APPROVED44900001530291411`. El monto va como entero,
  sin decimales. La lista de `properties` **puede cambiar** con el tiempo y
  entre eventos, así que no se fija en el código.
- Encabezado `X-Event-Checksum`: trae el mismo valor que `signature.checksum`.
- El checksum de ejemplo viene en **mayúsculas** y SHA-256 en Go devuelve
  minúsculas. Hay que comparar los bytes decodificados (o pasar ambos a
  minúsculas) en tiempo constante.
- **Respuesta esperada:** HTTP `200`; el cuerpo no importa.
- **Reintentos:** si la respuesta no es `200`, Wompi reintenta hasta 3 veces
  en 24 horas: a los 30 minutos, a las 3 horas y a las 24 horas.
- Sandbox y producción usan **URLs de eventos distintas**, que se configuran
  en el dashboard. Se recomienda HTTPS.
- **No documentado:** el tiempo máximo de respuesta y una lista de IP de
  origen.

### 1.4 Consulta de transacciones [TXN]
- `GET /v1/transactions/{transaction_id}` con
  `Authorization: Bearer <llave privada>`. Cita de la documentación: *"only
  available via Private Key (`prv_*`) from your server/backend. Requests
  without authentication or using a Public Key (`pub_*`) are no longer
  supported and will return `404 Not Found`."*
  - Ojo: el ejemplo en JavaScript de esa misma página usa la llave pública.
    El texto normativo dice privada; seguimos el texto.
- Campos de la respuesta (`data.*`): `id`, `reference`, `status`,
  `amount_in_cents`, `currency`, `payment_method_type` y `status_message`.
  El ejemplo completo no se copió aquí. `finalized_at` no aparece.
- **No hay búsqueda por referencia documentada en [TXN].** Solo se puede
  consultar por ID de transacción.
- La referencia **debe ser única por transacción**. Una referencia repetida
  da `422` "Duplicate reference".
- Estados: `PENDING` (creada y en proceso; toda transacción nace así),
  `APPROVED`, `DECLINED`, `VOIDED` (anulada, solo tarjetas) y `ERROR`.
- **Ningún método de pago es síncrono** [MET]. La documentación recomienda
  consultar `GET /v1/transactions/<ID>` hasta tener un estado final.

### 1.5 Tiempos de una transacción PENDING [MET][TXN]
**No documentados.** Nequi resuelve "en cuestión de segundos" después de que
el cliente acepta. Daviplata pasa a `DECLINED` "por timeout" sin decir en
cuánto tiempo. Ojo con `BANCOLOMBIA_COLLECT` (pago en efectivo en
corresponsal): por su naturaleza puede quedar pendiente mucho más que los
20 minutos que dura nuestro pedido.

### 1.6 Datos de prueba en sandbox [SBX]
- **Tarjetas:** `4242 4242 4242 4242` → APPROVED; `4111 1111 1111 1111` →
  DECLINED; cualquier otro número → ERROR. Fecha de expiración futura y CVC
  de 3 dígitos.
- **Nequi:** `3991111111` → APPROVED; `3992222222` → DECLINED; cualquier
  otro número → ERROR.
- **PSE en el widget o checkout:** aparece un banco que aprueba y otro que
  rechaza. Por API, `financial_institution_code` `"1"` aprueba y `"2"`
  rechaza.
- **Transferencia Bancolombia, Bancolombia QR, BNPL, Daviplata y Su+:** en
  sandbox se elige el resultado en pantalla.

### 1.7 Información del comercio [ACC]
`GET /merchants/info` con el encabezado `x-merchant-public-key`. La ruta
anterior, `GET /merchants/{llave_publica}`, "dejará de estar disponible el 31
de octubre de 2026" (ya pasó). Sirve para probar la llave pública. Los
tokens de aceptación solo hacen falta para `POST /transactions` por API, que
no usamos. La página no dice si el checkout los gestiona solo, aunque eso se
espera porque es el checkout alojado.

---

## 2. Contradicciones y dudas frente a `ARQUITECTURA.md`

| # | `ARQUITECTURA.md` dice | La documentación dice | Propuesta |
|---|---|---|---|
| C1 | "La llave privada no se pide: el checkout web y la consulta de una transacción no deberían necesitarla." | **Falso para la consulta.** `GET /v1/transactions/{id}` exige la llave privada como Bearer; con la pública responde 404 [TXN]. El checkout sí funciona sin ella [CHK]. | **Decisión del usuario.** (a) **Recomendado:** pedir también la llave privada, cifrarla igual y usarla solo en el servidor para `Fetch`. Sin ella no hay conciliación al volver del pago y el cliente depende de que llegue el webhook. (b) No pedirla y confiar solo en el webhook: si el primer envío falla, el siguiente llega a los 30 minutos y el pedido ya habrá vencido. La llave privada da más poder sobre la cuenta del local, así que hay que tratarla como el secreto más sensible. |
| C2 | "Una tarea repite la consulta cada minuto para pagos pendientes cuyo ID ya se conoce." | Correcto, pero el ID solo se conoce si el cliente volvió con `?id=` o si llegó un webhook. No hay búsqueda por referencia documentada [TXN]. | Si el cliente cierra el navegador antes de volver, solo queda el webhook. Se acepta y se documenta. |
| C3 | Firma del webhook: "concatenar los valores de `signature.properties` en el orden recibido, luego `timestamp` y el secreto de eventos… No fijar… la lista de campos." | **Coincide** [EVT]. | Detalles nuevos: las rutas se resuelven dentro de `data`; los números van como enteros; se compara sin importar mayúsculas (el ejemplo viene en mayúsculas). |
| C4 | Reintentos "aproximadamente a los 30 minutos, 3 horas y 24 horas". | **Coincide** [EVT]: son 3 reintentos y solo cuando la respuesta no es 200. | Responder 200 a todo evento válido aunque no nos interese (otro tipo de evento o referencia desconocida), para que no reintente. Un error interno responde 5xx. |
| C5 | Paso 2 del webhook: "Resolver la cuenta por `accountId`". | (Interno.) Con RLS no se puede leer `payment_accounts` sin `app.store_id`. | Hace falta una función `SECURITY DEFINER` `resolve_payment_account(account_id) → store_id`, al estilo de `tenant.ResolveTracking`. Lo mismo para la tarea de conciliación, que recorre todos los locales (`stores_with_pending_payments()`). |
| C6 | No menciona `environment`. | El evento trae `environment` `"test"` o `"prod"` [EVT]. | Rechazar (con 200 y alerta en el log) un evento cuyo `environment` no coincida con `payment_accounts.environment`. |
| C7 | El pedido vence a los 20 minutos y el pago tardío se recupera. | Ningún método es síncrono, los tiempos de PENDING no están documentados [MET] y hay métodos lentos como el efectivo en corresponsal. | Enviar `expiration-time` = `orders.expires_at` (UTC) **dentro de la firma**, para que Wompi corte el inicio del pago cuando vence el pedido. Lo que se apruebe después entra como pago tardío, que ya existe. **No verificado:** si el checkout permite limitar los métodos de pago; [CHK] no muestra un parámetro para hacerlo. |
| C8 | (No dice nada.) | La referencia es única por transacción [TXN]. **No verificado:** si el checkout deja reintentar dentro de la misma sesión con la misma referencia. | Una referencia nueva por cada intento (una fila de `payments`). Si el cliente toca "Pagar" otra vez, se crea un intento nuevo. |
| C9 | (No dice nada.) | Solo COP [CHK]. | Para activar el pago en línea, el local debe tener `currency = 'COP'`. |
| C10 | (No dice nada.) | `tax-in-cents:vat` y `tax-in-cents:consumption` son informativos [CHK]. | No enviarlos en el MVP. El núcleo no distingue IVA de impuesto al consumo (regla 10) y el comprobante dice "No es factura". |
| C11 | (No dice nada.) | El ejemplo del evento trae `customer_email` [EVT]. | Guardar en `payment_events.payload` solo `event`, `environment`, `timestamp`, `transaction.{id,reference,status,amount_in_cents,currency,payment_method_type}` y `signature.properties`, sin el correo. |
| C12 | (No dice nada.) | `GET /merchants/{llave}` quedó obsoleta [ACC]. | Usar `GET /merchants/info` con `x-merchant-public-key` en la prueba de conexión. **No verificado:** la URL base exacta de `/merchants/info` (se supone `{base}/v1/merchants/info`). |

**Dudas que quedan abiertas** (verificarlas en sandbox durante la ola 2, no
inventarlas):
- D1. Qué responde `GET /v1/transactions/{id}` con una llave privada válida y
  un ID que no existe. Sirve para que la prueba de conexión valide la llave
  privada (¿404 `NOT_FOUND` o 401?).
- D2. El largo máximo y los caracteres permitidos de `reference`. Mientras
  tanto: 26 caracteres o menos, `[a-z0-9-]`.
- D3. Si un mismo pago puede producir varios `transaction.updated` (por
  ejemplo APPROVED y luego VOIDED). El diseño lo soporta de todos modos.
- D4. El monto mínimo de una transacción. No figura en las páginas leídas.

---

## 3. Propuesta de contratos para la ola 2

### 3.1 Flujo del cliente
1. En el checkout (`/m/[token]`), el cliente elige "Pagar en línea". La
   opción solo aparece si el local tiene `accepts_online` y una cuenta activa.
2. `POST /public/orders` con `paymentMethod: "online"` crea el pedido en
   `awaiting_payment` (la caja todavía no lo ve).
3. El navegador llama `POST /public/orders/{trackingToken}/payments`. El
   servidor crea un intento (`payments`, `pending`, referencia nueva, monto =
   `orders.total_cents`), arma la URL del checkout con su firma y la
   devuelve.
4. El navegador hace `window.location = checkoutUrl` (redirección; no se usa
   el widget, ver 3.10).
5. Wompi devuelve al cliente a
   `{PUBLIC_BASE_URL}/m/{qrToken}/pedido/{trackingToken}?id=<txnId>`.
6. La pantalla de seguimiento ve `id` y llama
   `POST /public/orders/{trackingToken}/payments/reconcile {transactionId}`.
   El servidor consulta Wompi con la llave privada (C1) y aplica el mismo
   procesamiento que el webhook. **La URL de retorno no confirma nada:** solo
   dispara la consulta en el servidor.
7. Mientras el pago esté pendiente, la pantalla dice "Estamos confirmando tu
   pago" y escucha el SSE de seguimiento, que ya existe. Al aprobarse, el
   pedido pasa a `received` y aparece en la caja como "Pagado".
8. Si el pago es rechazado o da error, se muestra "Tu pago no se aprobó" con
   el botón "Intentar de nuevo" (vuelve al paso 3) mientras el pedido no
   haya vencido.

### 3.2 Rutas nuevas

**Públicas** (`/api/public`, parámetro `{trackingToken}`, con límites por IP):

| Ruta | Cuerpo y respuesta | Errores |
|---|---|---|
| `POST /orders` (cambia) | `paymentMethod: "online"` ahora se acepta | `PAYMENT_METHOD_UNAVAILABLE` 422 si el local no acepta pago en línea, no tiene cuenta activa o no usa COP |
| `POST /orders/{trackingToken}/payments` | sin cuerpo → `201 {"checkoutUrl", "reference", "expiresAt"}` | `ORDER_NOT_PAYABLE` 409 (no es `online`, no está en `awaiting_payment` o ya venció); `ALREADY_PAID` 409; `PAYMENT_METHOD_UNAVAILABLE` 422; `RATE_LIMITED` 429 (p. ej. 5 por minuto por pedido) |
| `POST /orders/{trackingToken}/payments/reconcile` | `{"transactionId": "…"}` (1 a 64 caracteres, `[A-Za-z0-9-]`) → `200 {"paymentStatus"}` | `PAYMENT_NOT_FOUND` 404 si la transacción no tiene una referencia de **este** pedido; `RATE_LIMITED` 429; `GATEWAY_UNAVAILABLE` 502 |
| `GET /orders/{trackingToken}` (cambia) | se agrega `payment: {"status": "none"\|"pending"\|"approved"\|"declined"\|"error"\|"voided"}` del último intento | — |

**Webhook** (fuera de `/api/public` y de `/api/panel`; sin CORS ni cookies):
- `POST /api/webhooks/wompi/{accountId}`. Cuerpo crudo de 64 KiB como
  máximo. Respuestas:
  - `200`: evento procesado, repetido o ignorado.
  - `401`: firma inválida. No se escribe nada en la base y el log no lleva
    ni el cuerpo ni la firma.
  - `404`: cuenta inexistente o inactiva.
  - `5xx`: error interno; la transacción se revierte y Wompi reintenta.

**Panel** (`/api/panel`, rol dueño cuando exista el login; parámetro `{id}`):

| Ruta | Qué hace |
|---|---|
| `GET /payment-account` | `{"provider": "wompi", "environment", "publicKey", "secretsLast4": {"privateKey", "integritySecret", "eventsSecret"}, "isActive", "webhookUrl"}` o `null`. **Nunca** devuelve secretos. |
| `PUT /payment-account` | `{"environment": "sandbox"\|"production", "publicKey", "privateKey", "integritySecret", "eventsSecret"}`. Un secreto vacío conserva el anterior. Valida que cada prefijo corresponda al ambiente (`pub_test_`, `prv_test_`, `test_integrity_`, `test_events_` o sus versiones `prod`); si no: 422 `INVALID_KEYS` con `details.fields`. Cifra con AES-256-GCM y guarda la cuenta inactiva. |
| `POST /payment-account/test` | Prueba la conexión. Responde `{"checks": [{"name": "publicKey"\|"privateKey"\|"webhook", "ok", "message"}]}`. La llave pública se valida con `GET /merchants/info`, la privada según D1, y el webhook con "último evento recibido hace X" (no se puede forzar un envío). |
| `POST /payment-account/activate` y `/deactivate` | Activar exige que la prueba de las llaves haya pasado. |
| `GET /payments?date=YYYY-MM-DD` | Pagos del día en la zona horaria del local: número de pedido, monto, estado, método (`payment_method_type`), hora y alerta. |
| `POST /payments/{id}/resolve-alert` | `{"note"}`. El dueño registra que hizo la devolución en el panel de Wompi (PRODUCTO.md: devoluciones). |

`webhookUrl` = `PUBLIC_BASE_URL + "/api/webhooks/wompi/" + accountId`, con
botón de copiar en el panel.

### 3.3 Cambios de esquema (los escribe el coordinador)
- `payment_accounts`:
  - `secrets_last4 jsonb NOT NULL DEFAULT '{}'`: los últimos 4 caracteres de
    cada secreto, para no descifrar al listar.
  - `key_version smallint NOT NULL DEFAULT 1`: para rotar la llave maestra.
  - `updated_at timestamptz`.
  - `last_event_at timestamptz`.
  - `secrets_cipher` = nonce de 12 bytes ‖ texto cifrado del JSON
    `{"privateKey", "integritySecret", "eventsSecret"}`. AAD =
    `store_id ‖ account_id`, para que no se pueda copiar el cifrado a otro
    local.
- `payments`:
  - `provider_status text`: el estado crudo de Wompi.
  - `payment_method_type text`.
  - `checkout_expires_at timestamptz`.
  - `last_checked_at timestamptz` y `check_attempts int NOT NULL DEFAULT 0`,
    para la conciliación.
  - `alert text NULL CHECK (alert IN ('amount_mismatch', 'duplicate_approved', 'order_cancelled', 'voided_after_approved', 'environment_mismatch'))`,
    `alert_note text` y `alert_resolved_at timestamptz`.
  - Índice `(status) WHERE status = 'pending' AND provider_txn_id IS NOT NULL`.
  - Índice `(store_id) WHERE alert IS NOT NULL AND alert_resolved_at IS NULL`.
- `payment_events`: se agregan `event_type text` y `provider_txn_id text`.
  `dedupe_key` = checksum en minúsculas para el webhook. La conciliación
  **no** escribe aquí; su idempotencia viene del bloqueo y del estado del
  pago (3.4).
- Funciones `SECURITY DEFINER`, que solo puede ejecutar `app_api`:
  - `resolve_payment_account(uuid) → (store_id, environment, is_active)`.
  - `stores_with_pending_payments() → setof uuid`.
- Generación de `reference`: `wo-` + 20 caracteres aleatorios en base32
  minúscula, sin datos del local ni del pedido (D2). La columna ya es
  `UNIQUE`.

### 3.4 Procesamiento único (webhook y conciliación comparten el código)
Entrada normalizada:
`{txnId, reference, status, amountCents, currency, methodType, environment}`.
Todo corre dentro de `WithTenant(storeID)`:
1. Solo webhook: `INSERT payment_events … ON CONFLICT DO NOTHING`. Si ya
   existía → 200 y fin.
2. Buscar el pago por `reference` **dentro del local**. Si no existe → 200 y
   advertencia en el log (puede ser una venta del local que no hicimos
   nosotros).
3. **Bloqueos, siempre en este orden:** primero `order.Apply`/`LockOrder`
   sobre el pedido y luego `SELECT … FOR UPDATE` sobre el pago. Así el
   webhook, la conciliación y la tarea de vencimiento no se cruzan.
4. Si `amountCents ≠ payments.amount_cents` o `currency ≠ 'COP'` → no se
   confirma: `alert = 'amount_mismatch'`, log de error, 200.
5. Transición del pago (el estado solo avanza):
   - De `pending` a `approved`, `declined` o `error`. Un `PENDING` que llega
     después no cambia nada.
   - `approved → voided` registra `alert = 'voided_after_approved'` y el
     pedido no cambia (no hay transición para eso).
   - Repetir un estado final igual al guardado no hace nada (idempotente).
6. Si el pago pasó a `approved`:
   - El pedido ya tiene otro pago aprobado (`paid_at IS NOT NULL`): se
     registra el pago, `alert = 'duplicate_approved'`, y **no** se llama a
     la máquina de estados.
   - Si no: `order.Apply(ctx, tx, storeID, orderID, order.PaymentApproved(nil, "Pago en línea"))`.
     - `awaiting_payment → received`.
     - `expired → received` con `late_payment` (ya existe).
     - `cancelled → cancelled`: se registra el pago y además
       `alert = 'order_cancelled'` para que el dueño haga la devolución.
7. `pg_notify` ya lo emite la máquina. Para un pago rechazado, que no cambia
   el pedido, hace falta un aviso al SSE de seguimiento: **pedirle a
   `orders-backend` o al coordinador** un `order.NotifyPaymentChanged(tx,
   orderID)` que reutilice el canal `orders`.

**Tarea de conciliación**
`payment.StartReconcileWorker(ctx, pool, log)` corre cada 60 s y vuelve de
inmediato. Por cada local de `stores_with_pending_payments()`:
- Toma los pagos `pending` con `provider_txn_id` conocido, con
  `FOR UPDATE SKIP LOCKED` y un límite de 20 por local.
- Por cada uno llama a `Fetch` y al procesamiento único.
- Reintentos con espera creciente según `check_attempts`: cada minuto
  durante 30 minutos y luego cada 15 minutos hasta 24 horas.
- Si Wompi responde 429 o 5xx, no se cuenta el intento.

**Vencimiento.** Sin cambios: un pedido en línea con un pago pendiente
también vence a los 20 minutos y, si se aprueba después, entra como "Pago
tardío". `expiration-time` (C7) reduce ese caso.

### 3.5 Pantallas
**Cliente** (`design-cliente` y `payments-web`):
- Checkout: `ChoiceGroup` con "Pagar en línea" y "Pagar en la caja"; solo
  aparecen los métodos que acepta el local.
- Antes de redirigir: "Te llevamos a Wompi para pagar $X de forma segura".
- Seguimiento (`/m/[token]/pedido/[tracking]`), según el estado del pago:
  - `pending`: "Estamos confirmando tu pago…" con un indicador.
  - `approved`: el estado normal del pedido.
  - `declined` o `error`: "Tu pago no se aprobó. No se te cobró." y el botón
    "Intentar de nuevo".
  - `expired` con un pago pendiente: "Tu pedido venció. Si tu pago se
    aprueba, el local lo recibirá igual."

**Panel**:
- "Pagos → Conexión", un asistente de 4 pasos:
  1. Elegir ambiente.
  2. Pegar las llaves. Los campos son de tipo contraseña y después solo se
     ven los últimos 4 caracteres.
  3. Copiar la URL de eventos y pegarla en Wompi.
  4. Probar la conexión y activar.
- "Pagos → Movimientos": la lista del día con insignias de alerta y la
  acción "Marcar devuelto".
- Caja: los pedidos en línea llegan como "Pagado"; ya existen las marcas
  "Pago tardío" y "Verificar edad".

### 3.6 Interfaz `Provider` (ajuste a ARQUITECTURA.md)
- `CheckoutURL` recibe además `ExpiresAt` y `RedirectURL`.
- `Account` lleva el ambiente, la llave pública y los secretos ya
  descifrados (solo en memoria; no se registran en el log).
- `Fetch` usa la llave privada (C1).
- `ParseWebhook` devuelve `ErrInvalidSignature`, `ErrUnsupportedEvent` (se
  responde 200 sin hacer nada) y el evento normalizado más `dedupeKey`.

### 3.7 Pruebas obligatorias (FASES.md, fase 3, más las del diseño)
1. **Firma inválida:** checksum alterado, secreto equivocado y `properties`
   reordenadas → 401, sin filas nuevas.
2. **Firma válida con otra lista de `properties`** (agregando
   `transaction.reference`) → se acepta. Demuestra que la lista no está fija.
3. **Checksum en mayúsculas y en minúsculas** → ambos válidos.
4. **Evento repetido:** el mismo cuerpo dos veces deja un `payment_events`,
   un pago `approved` y un solo cambio del pedido (un `order_events`).
5. **Evento simultáneo con conciliación:** webhook y `reconcile` en
   paralelo (goroutines y `-race`) dejan un pago aprobado y una sola
   transición.
6. **Monto distinto:** no confirma y registra `alert = amount_mismatch`.
   Lo mismo con una moneda distinta.
7. **Pago tardío:** pedido `expired` + aprobado → `received` con
   `late_payment`.
8. **Dos pagos aprobados:** dos intentos del mismo pedido aprobados dejan
   uno que mueve el pedido y otro con `duplicate_approved`.
9. **Pedido cancelado:** aprobado sobre `cancelled` → sigue `cancelled`, el
   pago queda registrado y lleva `alert = order_cancelled`.
10. **Aislamiento:** un evento firmado para la cuenta del local A con una
    referencia del local B no toca nada de B. El panel de A no ve la cuenta
    ni los pagos de B.
11. **Ambiente distinto:** `environment: "prod"` en una cuenta sandbox → se
    ignora con 200.
12. **Firma de integridad:** vector calculado a mano con un secreto
    ficticio, con y sin `expiration-time`.
13. **Cifrado:** ida y vuelta; un texto cifrado alterado o con otro AAD
    falla; la respuesta del panel y los logs nunca contienen secretos
    (buscar los valores ficticios en la salida capturada).
14. **Validación de prefijos** al guardar las llaves.
15. **Retorno sin webhook:** `reconcile` con un `Fetch` simulado aprobado
    mueve el pedido. Un `transactionId` de otra referencia da 404.
16. **Estado que solo avanza:** PENDING después de APPROVED no cambia
    nada; VOIDED después de APPROVED genera alerta.

Las pruebas usan un `Provider` falso o un servidor `httptest` con respuestas
del formato documentado. Ninguna llama a Wompi.

### 3.8 Seguridad
- Logs: nunca el cuerpo del webhook, ni la firma, ni las llaves, ni
  `customer_email`.
- Límites: cuerpo de 64 KiB; `reconcile` 10 por minuto por IP y por pedido;
  creación de intentos 5 por minuto por pedido.
- `Fetch` con tiempo máximo de 5 s y sin seguir redirecciones a otro host.
  La URL base sale del ambiente de la cuenta, nunca de la petición.

### 3.9 Dependencias
Ninguna nueva: SHA-256, AES-GCM y HTTP vienen en la biblioteca estándar de
Go.

### 3.10 Widget o redirección
Recomendado: **redirección (Web Checkout)**.
- No carga un script de terceros en nuestra página, así que la
  Content-Security-Policy queda simple.
- Funciona igual en celulares.
- El servidor arma la URL firmada y el navegador no ve el secreto.

---

## 4. Qué tiene que hacer el usuario

1. **Crear una cuenta en `comercios.wompi.co`** y usar el **modo sandbox**.
   Es su propia cuenta de prueba; en el piloto, cada local usará la suya.
2. **Ubicar las llaves de sandbox** en el dashboard: pública (`pub_test_…`),
   privada (`prv_test_…`), integridad (`test_integrity_…`) y eventos
   (`test_events_…`). El secreto de eventos está en "Mi cuenta" → "Secretos
   para integración técnica" [EVT]. **No pegarlas en el chat.**
3. **Ponerlas en `.env`** (nunca en `.env.example`, que lleva valores
   ficticios como `pub_test_EJEMPLO`). Nombres propuestos, solo para que
   `make seed` cree la cuenta cifrada del local de demostración:
   ```
   PAYMENTS_MASTER_KEY=            # 32 bytes en base64; la genera el usuario (p. ej. openssl rand -base64 32)
   WOMPI_SANDBOX_PUBLIC_KEY=
   WOMPI_SANDBOX_PRIVATE_KEY=      # solo si se aprueba C1 (a)
   WOMPI_SANDBOX_INTEGRITY_SECRET=
   WOMPI_SANDBOX_EVENTS_SECRET=
   ```
   Las URL base de Wompi son constantes del código y no van en `.env`. En
   AWS, `PAYMENTS_MASTER_KEY` vendrá de KMS o Secrets Manager (`infra`).
4. **Túnel HTTPS para los webhooks en local**, por ejemplo Cloudflare Tunnel
   (`cloudflared`) o ngrok. Lo instala y lo corre el usuario. Pasos:
   - Exponer la API en una URL `https://…`.
   - Ponerla como `PUBLIC_BASE_URL` (o la variable que defina el
     coordinador para la URL pública).
   - Pegar `https://<túnel>/api/webhooks/wompi/<accountId>` en la **URL de
     eventos de sandbox** del dashboard de Wompi.

   La URL del túnel cambia en cada sesión si es gratuita, así que hay que
   actualizarla en Wompi cada vez.
5. **Responder las decisiones abiertas:** C1 (pedir la llave privada) y C7
   (`expiration-time` igual al vencimiento del pedido).
6. **En la ola 2, prueba manual:**
   - Pagar con la tarjeta de prueba `4242…` (aprobado) y con `4111…`
     (rechazado).
   - Pagar con Nequi `3991111111` (aprobado).
   - Pagar con PSE eligiendo el banco que aprueba.
   - Reenviar un evento desde el dashboard, si lo permite (no verificado),
     y comprobar que no se duplica nada.

# Arquitectura

> **Nota (27 de diciembre de 2026):** Wompi y el pago en línea quedaron descartados. El menú digital cobra en caja o por transferencia directa al local, y una persona del local confirma el pago. Las secciones de pasarela y webhooks de este documento son históricas: no se construyen.

Un monolito modular en Go y un frontend en Next.js, bajo el mismo dominio. Sin microservicios, Redis ni colas en el MVP: PostgreSQL cubre datos, avisos en tiempo real e idempotencia.

```
Celular ─┐
         ├─► dominio ─► /api/*  Go API ─► PostgreSQL
Caja  ───┘             └► /*    Next.js        ▲
                                               │ NOTIFY → SSE
Pasarela ── webhook ─► /api/webhooks/... ──────┘
```

## Aislamiento entre locales
Una base compartida con `store_id` en cada tabla de negocio y Row Level Security. El local sale siempre de una fuente confiable:

| Origen | Cómo se obtiene |
|---|---|
| Cliente | `resolve_qr(token)` o `resolve_tracking(token)` |
| Panel | Sesión + fila en `memberships` |
| Webhook | `resolve_payment_account(id)` de la URL |

Nunca sale de un `store_id` enviado en el cuerpo de la petición.

`stores`, `users`, `sessions` y `memberships` no tienen RLS, porque se consultan antes de conocer el local. Sus consultas viven solo en `tenant` y `auth`, y filtran siempre por el usuario o el local ya resuelto.

## Estados del pedido
```
awaiting_payment ─► received ─► preparing ─► ready ─► delivered
        │               │            │          │
        ├─► expired     └────────────┴──────────┴─► cancelled (dueño, con motivo)
        │      └─► received (pago tardío)
        └─► cancelled
```
- `awaiting_payment → received`: webhook aprobado, o cajero que confirma dinero recibido.
- `expired → received`: solo por pago aprobado; marca `late_payment = true`.
- Pago aprobado sobre un pedido `cancelled`: se registra el pago, no cambia el estado y se alerta al dueño para que devuelva el dinero.
- Si el local tiene `has_preparation = false`, se permite `received → delivered`.
- Cada transición bloquea la fila (`SELECT ... FOR UPDATE`), escribe en `order_events` y emite `NOTIFY`, en la misma transacción.

## API
| Método y ruta | Acceso | Uso |
|---|---|---|
| `GET /api/public/catalog/{qrToken}` | Público | Local, tema, punto y catálogo |
| `POST /api/public/orders` | Público + `Idempotency-Key` | Crea el pedido; devuelve `trackingToken` y `checkoutUrl` |
| `GET /api/public/orders/{trackingToken}` | Público | Estado del pedido |
| `POST /api/public/orders/{trackingToken}/retry-payment` | Público | Nuevo intento tras un rechazo |
| `GET /api/public/orders/{trackingToken}/stream` | Público | SSE de ese pedido |
| `POST /api/webhooks/wompi/{accountId}` | Firma | Eventos de la pasarela |
| `POST /api/auth/login`, `/logout` | Público / sesión | Panel |
| `GET /api/panel/orders`, `/orders/stream` | Cajero | Tablero |
| `POST /api/panel/orders/{id}/transition` | Cajero | Cambia estado |
| `POST /api/panel/orders/{id}/confirm-cash` | Cajero | Confirma pago en caja |
| `/api/panel/categories`, `/products`, `/modifier-groups` | Dueño | Catálogo |
| `PATCH /api/panel/products/{id}/availability` | Cajero | Marcar agotado |
| `/api/panel/service-points`, `/qr.pdf` | Dueño | Puntos y QR |
| `/api/panel/theme`, `/payment-account`, `/members` | Dueño | Configuración |

Errores: `{"error": {"code": "PRODUCT_UNAVAILABLE", "message": "...", "details": {}}}`.

## Cálculo de totales
```
unitario  = precio + suma(opciones)
línea     = unitario × cantidad                impuesto incluido
tarifa    = la del producto, o la del local si no tiene
imp_línea = línea − línea × 10000 / (10000 + tarifa)
subtotal  = suma(línea)
impuesto  = suma(imp_línea)
total     = subtotal + propina
```
Aritmética entera; redondeo al peso más cercano (100 centavos) definido en una sola función. Ejemplo con 8 %: línea de $54.000 → impuesto $4.000, base $50.000.

## Pagos
Interfaz única para poder cambiar o sumar pasarelas:

```go
type Provider interface {
    // CheckoutURL arma la página de pago alojada por la pasarela.
    CheckoutURL(ctx context.Context, acc Account, p PaymentIntent) (string, error)
    // ParseWebhook verifica la firma y normaliza el evento.
    ParseWebhook(ctx context.Context, acc Account, h http.Header, body []byte) (Event, error)
    // Fetch consulta el estado directamente en la pasarela.
    Fetch(ctx context.Context, acc Account, txnID string) (Transaction, error)
}
```

### Por qué empezar con Wompi
Cada local abre su propia cuenta y el dinero le llega directo. Como la plataforma cobra mensualidad, no hace falta dividir pagos.

Mercado Pago es la segunda pasarela. Permite conectar la cuenta del local con OAuth, sin copiar llaves, y ofrece Split de Pagos 1:1 si algún día se cobra comisión (`marketplace_fee` en Checkout Pro, `application_fee` en Checkout API). Su guía del Split advierte que no admite transferencias de entidades externas: confirma con soporte si PSE funciona en ese modo antes de elegirlo.

### Datos por local (Wompi)
Llave pública, secreto de integridad y secreto de eventos. La llave privada no se pide: el checkout web y la consulta de una transacción no deberían necesitarla. Confírmalo en la documentación al implementar.

El dueño registra en el panel de Wompi su URL de eventos: `https://{dominio}/api/webhooks/wompi/{accountId}`. El panel de la app muestra la URL con botón de copiar y una prueba de conexión.

### Webhook, paso a paso
1. Leer el cuerpo crudo con límite de tamaño.
2. Resolver la cuenta por `accountId` y descifrar sus secretos.
3. Verificar la firma en tiempo constante. En Wompi: concatenar los valores de `signature.properties` en el orden recibido, luego `timestamp` y el secreto de eventos; aplicar SHA-256 y comparar con `signature.checksum`. No fijar en el código la lista de campos: puede cambiar.
4. En una transacción: insertar en `payment_events` con `ON CONFLICT DO NOTHING`. Si ya existía, responder 200 y terminar.
5. Buscar el pago por `reference` dentro del local. Comparar monto y moneda; si no coinciden, no confirmar y alertar.
6. Actualizar el pago y mover el pedido.
7. Responder 200. Si algo falla, la transacción se revierte y se responde 5xx para que la pasarela reintente.

Wompi reintenta aproximadamente a los 30 minutos, 3 horas y 24 horas. Es demasiado tarde para alguien que espera en el local, así que hace falta **conciliación**: cuando el cliente vuelve del pago con el ID de transacción, la API consulta la pasarela con `Fetch` y aplica el mismo procesamiento. Una tarea repite la consulta cada minuto para pagos pendientes cuyo ID ya se conoce.

El pedido puede tener varios intentos de pago. Si dos quedan aprobados, el segundo se registra y se alerta al dueño para devolverlo.

## Tiempo real
- La transición ejecuta `pg_notify('orders', '{"store_id": ..., "order_id": ...}')`.
- Cada instancia mantiene una conexión con `LISTEN` y reparte a sus clientes SSE del local correcto.
- Señal de vida cada 20 segundos.
- El evento solo avisa. Al recibirlo, y siempre al reconectar, el tablero vuelve a pedir los pedidos activos. Así un corte de internet no esconde pedidos.

## Seguridad
- Contraseñas con argon2id. Cookie de sesión `HttpOnly`, `Secure`, `SameSite=Lax`; en la base solo se guarda su hash.
- Validar `Origin` en peticiones del panel que modifican datos.
- Límites de peticiones por IP y por punto QR en `POST /orders`, y por IP y correo en login.
- Secretos de pasarela cifrados con AES-256-GCM. La llave maestra viene de una variable en local y de KMS en AWS. La interfaz nunca los devuelve, solo muestra los últimos 4 caracteres.
- La propina se rechaza en el servidor si el local no la tiene activa.
- El QR es una URL fija que se puede fotografiar. El riesgo es bajo porque el pedido en línea se paga antes y el de caja lo confirma una persona. El dueño puede regenerar el QR de un punto.
- Imágenes: validar tipo real y tamaño, recodificar y servir desde CloudFront.
- Datos del cliente: solo un nombre para llamarlo. Sin correo ni teléfono. Publicar política de tratamiento de datos.
- Logs sin secretos, tokens ni cuerpos de webhook.

## Crecer a otros comercios
Lo que ya queda listo: opciones (tallas, sabores), impuesto por producto, código SKU, punto QR único por local, flujo sin preparación. Lo que se agrega cuando haya clientes de ese tipo, sin tocar el núcleo: inventario por cantidad y por variante, con reserva al crear el pedido y liberación al vencer; código de barras; servicios con cita.

## AWS
**Piloto (1 a 5 locales):** una instancia EC2 con Docker Compose (proxy con TLS, API y Next.js), RDS PostgreSQL con copias automáticas, S3 + CloudFront para imágenes, Secrets Manager, CloudWatch.

**Crecimiento:** los mismos contenedores en ECS Fargate detrás de un Application Load Balancer, RDS Multi-AZ, WAF. `LISTEN/NOTIFY` ya funciona con varias instancias. Ajusta el tiempo de inactividad del balanceador por encima de la señal de vida del SSE.

Todo con Terraform en `infra/`. GitHub Actions despliega usando OIDC, sin llaves de AWS guardadas. Alertas mínimas: API caída, errores 5xx en webhooks, pagos aprobados sin pedido en caja, presupuesto mensual superado.

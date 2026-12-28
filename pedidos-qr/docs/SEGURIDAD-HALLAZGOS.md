# Hallazgos de seguridad: revisión base (ola 1)

Revisor: agente `security-baseline`. Fecha: 2026-12-24. Alcance: todo el código de
`pedidos-qr/` (backend, migraciones, consultas, frontend, compose, Makefile, CI) en el
estado de la fase 2 (flujo completo sin login, solo pago en caja).

Marcas en cada hallazgo:
- **[Verificado]**: lo comprobé ejecutando contra la app local (`make dev`, API :8080, web :3000).
- **[Inferencia]**: sale de leer el código; no lo ejecuté (por ejemplo, para no tumbar el entorno de desarrollo).

No se copió ningún secreto. Los números de línea son del estado actual de cada archivo.

## Resumen

| Gravedad | Cantidad |
|---|---|
| Crítica | 0 |
| Alta | 2 |
| Media | 6 |
| Baja | 5 |
| Informativa | 6 |
| Antes de producción (login / Wompi / AWS) | 12 puntos |

Lo que está bien (verificado o revisado a fondo, sin hallazgos):
- **Aislamiento entre locales.** Todas las consultas a tablas con RLS corren dentro de `db.WithTenant`; el local sale de `auth.FromContext`, `tenant.ResolveQR` o `tenant.ResolveTracking`. Las consultas a `stores` filtran por un id ya resuelto. Las llaves foráneas compuestas `(store_id, id)` impiden referencias cruzadas. `db.CheckAppRole` (`backend/internal/platform/db/db.go:75`) impide arrancar con superusuario, BYPASSRLS o dueño de tablas, y `db/init/00-roles.sh:20` crea `app_api` con NOSUPERUSER, NOBYPASSRLS y NOINHERIT. Las funciones SECURITY DEFINER (`db/migrations/00001_init.sql:263-294`) fijan `search_path`, solo devuelven IDs y su EXECUTE está revocado de PUBLIC. **[Verificado]** Con el slug del local A: `PATCH /api/panel/products/{id de B}/availability`, `GET …/service-points/{id de B}/qr.png` y `POST …/regenerate` responden 404.
- **Precios.** El navegador manda solo IDs y cantidades. `order.Compute` (`backend/internal/order/pricing.go:80`) usa enteros con topes contra desbordes; la propina tiene lista cerrada o tope igual al subtotal y se rechaza si el local no la acepta (`create.go:204`).
- **Máquina de estados.** Solo `order.Apply` y `applyLocked` cambian `orders.status`, con `SELECT … FOR UPDATE`, evento y `pg_notify` en la misma transacción. La creación es idempotente (`ON CONFLICT … DO NOTHING`). El vencimiento usa `SKIP LOCKED`. `transition` no permite pasar a `received` (eso solo lo hace el pago).
- **Imágenes.** Se reconoce el tipo real por los bytes, se recodifica a JPEG y la llave del GET se valida con una regex estricta más `filepath.Rel`. **[Verificado]** `GET /api/public/images/stores/..%2f..%2fetc/passwd` responde 404. `KeyAllowedFor` impide usar fotos de otro local.
- **Tokens.** 128 bits de `crypto/rand`, con formato validado antes de tocar la base, también en el servidor de Next (`frontend/lib/catalog/api.server.ts:7`).
- **XSS.** No hay `dangerouslySetInnerHTML` ni `eval`. El tema solo admite `#rrggbb` y valores de listas cerradas (`backend/internal/tenant/theme/theme.go:528`).
- **Logs.** `requestLogger` registra el patrón de la ruta y no la ruta real (los tokens no quedan en el log). `Config.LogValue` omite `DATABASE_URL`. Los errores 500 son genéricos.
- **CORS.** No hay CORS. **[Verificado]** Un preflight desde `https://evil.example` recibe 405 sin cabeceras `Access-Control-*`.

---

## Alta

### A1. El límite de pedidos por IP se salta con `X-Forwarded-For`, y sin esa cabecera todos los clientes comparten el mismo cupo [Verificado]
- **Dónde:** `compose.yaml:55` (`TRUSTED_PROXIES: 172.16.0.0/12`), `backend/internal/platform/httpx/realip.go:35-54`, `backend/internal/order/ratelimit.go:58-65`, `backend/internal/order/create.go:82`.
- **Descripción:** la red de confianza 172.16.0.0/12 incluye tanto el contenedor de Next como la puerta de enlace de Docker por la que entran tu equipo y los celulares de la red local. Next reenvía la cabecera `X-Forwarded-For` que manda el cliente. `RealIP` recorre la lista de derecha a izquierda y descarta las IP "de confianza", así que termina usando la IP que escribió el atacante. Si el cliente no manda la cabecera, todas las entradas son "de confianza", `RealIP` no cambia nada y la IP que se usa es la del contenedor de Next. Resultado: todos los clientes comparten un solo cupo de 10 pedidos por minuto.
- **Cómo se explota:**
  1. `POST http://<host>:3000/api/public/orders` 12 veces seguidas, sin `X-Forwarded-For`: las peticiones 11 y 12 reciben **429**.
  2. Lo mismo con `X-Forwarded-For: 203.0.113.<n>`, cambiando `n` en cada petición: **nunca** llega el 429 (verificado: 12 de 12 respuestas 400 por cuerpo inválido; el limitador corre antes de validar el pedido).
  3. Un usuario malicioso agota el cupo compartido con 10 pedidos por minuto y bloquea a todos los clientes reales de todos los locales.
- **Impacto:** no queda límite por IP. Es posible inundar de pedidos falsos (ver M4) y negar el servicio a todos los clientes. En producción pasará lo mismo si `TRUSTED_PROXIES` incluye las redes por donde entran los clientes, o si el proxy de borde no **reemplaza** `X-Forwarded-For`.
- **Arreglo propuesto:**
  - Que `TRUSTED_PROXIES` sea la IP exacta del contenedor de Next (red fija de compose con `ipv4_address`) y no un /12.
  - En producción, que el proxy TLS del borde **sobrescriba** `X-Forwarded-For` con la IP real (Caddy y nginx lo permiten) y que Next la reenvíe; o que el borde ponga `X-Real-IP` y la API confíe solo en esa cabecera, solo si viene del proxy.
  - Agregar una prueba de `RealIP` que cubra "cliente que entra por la puerta de enlace de Docker".
- **Le toca a:** `infra` (compose y proxy) y al coordinador o dueño de `platform/httpx`.

### A2. El seguro de `PANEL_DEV_MODE` falla hacia abierto: `APP_ENV` vale `development` por defecto y compose activa el modo sin login [Inferencia]
- **Dónde:** `backend/internal/platform/config/config.go:41` (`getenv("APP_ENV", "development")`) y `:71`; `compose.yaml:47` (`APP_ENV: development` fijo) y `:51` (`PANEL_DEV_MODE: ${PANEL_DEV_MODE:-true}`); `backend/cmd/api/routes.go:146`.
- **Descripción:** la API solo se niega a arrancar si alguien escribe `APP_ENV=production`. Si en el servidor falta la variable, o se reutiliza `compose.yaml` (el piloto de `ARQUITECTURA.md` es EC2 con Docker Compose), el panel queda abierto en Internet: `GET /api/panel/stores` lista todos los locales y `X-Store-Slug` da acceso de dueño a cualquiera de ellos.
- **Cómo se explota:** en un despliegue con `APP_ENV` sin definir o con el compose de desarrollo: `curl https://<dominio>/api/panel/stores`, se elige un slug y luego `PATCH /api/panel/store` con `X-Store-Slug: <slug>` y `{"isOpen":false}`. También se puede cancelar pedidos, regenerar todos los QR, cambiar precios o subir fotos.
- **Impacto:** toma total de todos los locales (catálogo, precios, QR, caja). Combinado con el pago en línea, un atacante podría poner precios en $0 o cancelar pedidos pagados.
- **Arreglo propuesto:**
  1. Que `APP_ENV` sea **obligatoria**, sin valor por defecto, o que valga `production` por defecto (cerrado por defecto).
  2. Que `PANEL_DEV_MODE` en compose valga `false` por defecto y se active solo desde `.env`.
  3. Una segunda barrera: con `PANEL_DEV_MODE`, que la API se niegue a arrancar si `PUBLIC_BASE_URL` es `https` con un host público.
  4. Que el compose de producción (agente `infra`) sea un archivo aparte, sin `PANEL_DEV_MODE`, con una prueba de CI que lo verifique (`grep`).
  5. Quitar `auth.Panel` en modo dev y `tenant.StoreRoutes` cuando llegue el login.
- **Le toca a:** el coordinador (`config`, `compose.yaml`) y a `infra`.

---

## Media

### M1. Se pueden agotar los cupos de conexiones SSE: la caja de un local o de toda la plataforma deja de recibir pedidos en tiempo real [Verificado en parte]
- **Dónde:** `backend/internal/realtime/routes.go:24-29` (límites), `:55-57` (panel), `:80-84` (público). `resolve_tracking` resuelve pedidos de cualquier estado y antigüedad (`db/migrations/00001_init.sql:271-275`).
- **Descripción:** no hay límite por IP (se descartó a propósito) y los tokens de seguimiento nunca vencen. El tope global (`maxStreamsTotal = 5000`) cuenta también las pantallas de caja.
- **Cómo se explota:**
  1. **[Verificado]** En modo dev: se abren 20 conexiones a `/api/panel/orders/stream` con el slug de un local y la conexión 21 (la caja real) recibe **429 RATE_LIMITED**.
  2. **[Inferencia]** En producción: con el QR de una mesa, el atacante crea 50 pedidos en 5 minutos (10 por minuto por QR) y guarda sus tokens, que nunca vencen. Con 10 conexiones por pedido llena las 500 del local: ningún cliente de ese local recibe su seguimiento en vivo. Repetido en 10 locales (5000 conexiones, fácil desde una sola máquina) agota el tope global y **ninguna caja de ningún local** puede abrir su stream.
- **Impacto:** se rompe el criterio "el pedido aparece en la caja en menos de 2 s". La caja vuelve a pedir el tablero cada 60 s (`CashierScreen.tsx:97`), así que el impacto es de disponibilidad, no de pérdida de datos.
- **Arreglo propuesto:**
  - Un cupo de conexiones del panel separado del de los clientes. El total no debe poder impedir que entre una caja.
  - Aceptar streams públicos solo de pedidos no terminados (`delivered`, `cancelled` y `expired` cierran el stream y se rechazan), o de pedidos de las últimas N horas.
  - Límite por IP una vez corregido A1, y tiempo máximo de vida por conexión (por ejemplo 2 h, con reconexión).
- **Le toca a:** agente `realtime`.

### M2. Bomba de descompresión: una foto pequeña puede ocupar cientos de MB al decodificarla, sin límite de subidas simultáneas [Inferencia]
- **Dónde:** `backend/internal/media/media.go:38` (`maxPixels = 50_000_000`), `:124-136` (`Reencode`) y `:179` (`upload`).
- **Descripción:** el tope de 50 megapíxeles deja pasar, por ejemplo, un PNG de 7000×7000 de 16 bits por canal. Comprimido pesa pocos KB, pero al decodificarse ocupa unos 400 MB (`image.RGBA64`, 8 bytes por píxel). Además `orient` crea otra imagen. No hay semáforo de subidas concurrentes ni límite de subidas por minuto.
- **Cómo se explota:** se genera un PNG de 16 bits, 7000×7000, de un solo color (pocos KB), y se envían 5 a 10 `POST /api/panel/images` en paralelo. Hoy basta con estar en la misma red (modo dev); con login, basta con la cuenta de cualquier local. La API se queda sin memoria y se cae para **todos** los locales. No lo ejecuté para no tumbar tu entorno.
- **Impacto:** caída de la API compartida.
- **Arreglo propuesto:**
  - Bajar `maxPixels` a unos 24 MP, que alcanza para fotos de celular.
  - Rechazar PNG de 16 bits o calcular la memoria según el modelo de color de `DecodeConfig`.
  - Semáforo global de decodificaciones (por ejemplo 2 a la vez) y límite de subidas por local y por minuto.
  - En AWS, procesar las fotos en un worker con memoria acotada.
- **Le toca a:** owner-backend (`internal/media`).

### M3. Faltan cabeceras de seguridad HTTP: el panel se puede enmarcar en otra página (clickjacking) y no hay CSP [Verificado]
- **Dónde:** `frontend/next.config.ts` (no tiene `headers()`), `backend/internal/platform/httpx/httpx.go:23-39` (ningún middleware de cabeceras).
- **Descripción:** `curl -D -` sobre `/` y `/panel` (Next) y `/api/health` (API) no devuelve `Content-Security-Policy`, `X-Frame-Options` / `frame-ancestors`, `X-Content-Type-Options` (solo lo tienen las imágenes), `Referrer-Policy`, `Permissions-Policy` ni `Strict-Transport-Security`.
- **Cómo se explota:** una página externa carga `/panel/<slug>/caja` en un iframe invisible y engaña al cajero para que haga clic en "Cancelar pedido" o "Regenerar QR". Con login el ataque sigue funcionando, porque la cookie viaja dentro del iframe si es del mismo sitio.
- **Impacto:** acciones no deseadas en el panel. Sin CSP, cualquier XSS futuro tendría todo el impacto posible.
- **Arreglo propuesto:**
  - En `next.config.ts`, `headers()` para todas las rutas: `Content-Security-Policy` con `default-src 'self'`, `img-src 'self' data: blob: <CloudFront>`, `frame-ancestors 'none'`, `base-uri 'self'`, `form-action 'self'` y `object-src 'none'`; scripts con nonce o `'self'` según lo que pida Next 16.
  - Además: `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin` (o `no-referrer` en `/m/*/pedido/*`, que lleva el token en la ruta) y `Permissions-Policy` mínima.
  - En la API, un middleware con `nosniff`, `Cache-Control: no-store` por defecto en `/api/panel/*` y `frame-ancestors 'none'`.
  - HSTS en el proxy TLS.
- **Le toca a:** el coordinador o `design-panel` (`next.config.ts`), el dueño de `platform/httpx` e `infra` (HSTS).

### M4. Cualquiera con la foto de un QR puede llenar la caja de pedidos falsos, sin tope por local [Inferencia, agravado por A1]
- **Dónde:** `backend/internal/order/create.go:82` (límite de 10 por minuto por IP y por QR), `db/queries/order/order.sql:138-154` (el tablero muestra todos los `awaiting_payment` en caja sin vencer).
- **Descripción:** el riesgo del QR fotografiable está aceptado en `ARQUITECTURA.md`, pero no hay tope de pedidos pendientes por QR o por local. Con A1 el límite por IP no sirve, y cada QR admite 10 pedidos por minuto: con 10 mesas son hasta 2000 pedidos falsos visibles en los 20 minutos antes de que venzan.
- **Cómo se explota:** el atacante fotografía los QR de las mesas (o el QR "Local", que es público) y lanza en bucle `POST /api/public/orders` con un `Idempotency-Key` nuevo y una IP falsa en cada petición.
- **Impacto:** la caja no puede trabajar, la cocina se confunde y los consecutivos del día se inflan. El dueño puede regenerar los QR, pero el QR "Local" se reimprime con más dificultad.
- **Arreglo propuesto:**
  - Tope de pedidos `awaiting_payment` por punto (por ejemplo 5) y por local (por ejemplo 50). Si se supera, 429 con un mensaje claro.
  - Botón en la caja "Descartar todos los pendientes de este punto".
  - Corregir A1.
- **Le toca a:** orders-backend (lógica), `design-panel` (botón).

### M5. El limitador guarda llaves de tamaño arbitrario sacadas del cuerpo antes de validarlas: se puede agotar la memoria [Inferencia, combinado con A1 verificado]
- **Dónde:** `backend/internal/order/create.go:82` (`"qr:"+req.QRToken`) y `backend/internal/order/ratelimit.go:31-56`. El formato del token se valida después, en `tenant.ResolveQR` (`backend/internal/tenant/tenant.go:46`).
- **Descripción:** `qrToken` puede medir hasta unos 64 KB (`maxBodyBytes`) y cada valor distinto crea una entrada en el mapa durante un minuto. Antes de A1 eso quedaba acotado a 10 entradas por IP por minuto. Con IP falsas no hay cota.
- **Cómo se explota:** se envían muchas peticiones por segundo con un `qrToken` de 60 KB aleatorio y `X-Forwarded-For` aleatorio. Cada una deja unos 120 KB en el mapa (llave de IP más llave de QR). A 1000 peticiones por segundo son unos 7 GB por minuto.
- **Impacto:** la API se queda sin memoria.
- **Arreglo propuesto:** validar `tenant.ValidToken(req.QRToken)` **antes** del limitador (responder `QR_NOT_FOUND` sin registrar nada), poner un tope de llaves en el mapa y corregir A1.
- **Le toca a:** orders-backend.

### M6. No se valida `Origin` ni `Content-Type` en las rutas del panel que modifican datos; `POST /api/panel/stores` acepta CSRF [Verificado]
- **Dónde:** `backend/internal/tenant/admin_http.go:43-54` (`decodeJSON` no mira `Content-Type`), `backend/internal/catalog/admin_routes.go:106-116`, `backend/internal/tenant/admin_stores.go:79` (`createStore`, sin `auth.Panel`). `ARQUITECTURA.md` (Seguridad) exige "Validar `Origin` en peticiones del panel que modifican datos".
- **Descripción:** hoy el resto del panel se salva de rebote, porque `X-Store-Slug` obliga a un preflight CORS que falla. `POST /stores` no lleva cabecera propia.
- **Cómo se explota:** **[Verificado]** `curl -X POST :3000/api/panel/stores -H "Content-Type: text/plain" -H "Origin: https://evil.example" --data '{"name":"csrf","businessType":"NOPE","x":"="}'` responde 422 de validación, o sea que el cuerpo se leyó. Una página web con un `<form enctype="text/plain">` que la persona visite mientras corre `make dev` crea locales en su base. Con login y cookies, todas las rutas del panel quedarán expuestas igual si no se corrige.
- **Impacto:** hoy, bajo (solo crea locales en desarrollo). Cuando llegue el login, alto.
- **Arreglo propuesto:** un middleware en `/api/panel` que, para POST, PUT, PATCH y DELETE, exija que `Origin` (o `Sec-Fetch-Site: same-origin`) coincida con `PUBLIC_BASE_URL`, y que el cuerpo JSON venga con `Content-Type: application/json` (salvo `multipart/form-data` en `/images`).
- **Le toca a:** `auth-backend` (ola 2) o el coordinador (`cmd/api/routes.go`).

---

## Baja

### B1. El rol `app_api` tiene más permisos de los necesarios [Inferencia]
- **Dónde:** `db/migrations/00001_init.sql:237-239`.
- **Descripción:** `GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES` incluye `order_events` y `payment_events` (registros de auditoría que solo deberían crecer) y `UPDATE`/`DELETE` sobre `stores`, `users` y `sessions`.
- **Cómo se explota:** cualquier inyección SQL futura, o un error de código, podría borrar o editar la auditoría.
- **Arreglo propuesto:** en una migración nueva (la escribe el coordinador), `REVOKE UPDATE, DELETE ON order_events, payment_events FROM app_api` y revisar `DELETE` sobre `stores`.
- **Le toca a:** el coordinador.

### B2. No hay cuotas por local: puntos QR, fotos huérfanas y disco [Inferencia]
- **Dónde:** `backend/internal/tenant/admin_points.go:90` (100 puntos por lote, sin tope total), `backend/internal/media/media.go:87` (las fotos nunca se borran, aunque nadie las use).
- **Impacto:** con un local malicioso (o el modo dev abierto en la red) se puede llenar el disco o el volumen. En S3 se traduce en costo.
- **Arreglo propuesto:** tope de puntos por local (por ejemplo 500), tope de fotos por local, limpieza periódica de las fotos que ningún producto referencia y, en S3, una regla de ciclo de vida.
- **Le toca a:** owner-backend e `infra`.

### B3. Los tokens de seguimiento no vencen y el nombre del cliente se guarda para siempre [Inferencia]
- **Dónde:** `db/migrations/00001_init.sql:141-143` y `:271-275`; `backend/internal/order/read.go:264`.
- **Descripción:** quien tenga el enlace de seguimiento (capturas de pantalla, historial del navegador o un teléfono compartido) ve para siempre el nombre, los ítems y el total. No hay política de retención (Ley 1581 de 2012 en Colombia; `ARQUITECTURA.md` pide publicar una política de tratamiento de datos).
- **Arreglo propuesto:** que el seguimiento responda 404 después de N días (por ejemplo 7); una tarea que borre `customer_name` después de un plazo (por ejemplo 90 días); publicar la política de datos.
- **Le toca a:** orders-backend y producto.

### B4. `PUBLIC_BASE_URL` acepta `http` en producción [Inferencia]
- **Dónde:** `backend/internal/platform/config/config.go:75`.
- **Impacto:** se podrían imprimir QR con `http://`, expuestos a interceptación en redes Wi-Fi públicas, y la cookie `Secure` del login no funcionaría.
- **Arreglo propuesto:** con `APP_ENV=production`, exigir `https`.
- **Le toca a:** el coordinador.

### B5. El panel en modo dev es alcanzable por DNS rebinding y `allowedDevOrigins` es más amplio de lo que parece [Inferencia]
- **Dónde:** `frontend/next.config.ts:22` (`"172.*.*.*"` cubre IP públicas, no solo 172.16.0.0/12). Ni la API ni Next revisan la cabecera `Host`.
- **Impacto:** una página maliciosa que la persona abra mientras corre `make dev` podría leer y modificar los locales de desarrollo. Solo afecta al entorno de desarrollo.
- **Arreglo propuesto:** restringir a `172.16.*` a `172.31.*` (o a la IP exacta) y, en modo dev, rechazar en la API cualquier `Host` que no sea `localhost`, la IP local o el host de `PUBLIC_BASE_URL`.
- **Le toca a:** el coordinador.

---

## Informativa

- **I1.** `backend/internal/catalog/admin_routes.go:107` usa `io.LimitReader` en lugar de `http.MaxBytesReader`: el cuerpo se corta sin avisar (termina en 400, que es correcto) y la conexión puede quedarse leyendo. Conviene unificar con `MaxBytesReader`.
- **I2.** `Makefile:10-11` (`-include .env` + `export`) pasa **todas** las variables de `.env`, incluidas las contraseñas del superusuario y de las semillas, a cada comando: `pnpm test`, `go test` y cualquier script de dependencias. Mejor pasar solo las que cada regla necesita.
- **I3.** `.github/workflows/ci.yml` fija las acciones por etiqueta (`@v7`, `@v10`), no por SHA, y no corre `govulncheck`, `pnpm audit` ni un escaneo de secretos (gitleaks). Agregarlos es barato. Los permisos (`contents: read`) están bien.
- **I4.** `confirmed_by` (`backend/internal/order/panel.go:99`) y `order_events.actor_user_id` quedan en NULL mientras no haya login. No se sabe qué cajero confirmó un pago: con el login, que sea obligatorio.
- **I5.** `auth.Panel` (`backend/internal/auth/auth.go:86`) siempre pone `Role = owner`, y ninguna ruta revisa el rol. Ver P2.
- **I6.** Las URLs de las bases en `.env.example` y en `compose.yaml:5-6` usan `sslmode=disable`. Está bien en local, pero no debe pasar a RDS (ver P9).

---

## Antes de producción (depende del login, de Wompi o de AWS)

Hoy esto es aceptable porque el modo de desarrollo es solo local. Debe quedar resuelto antes de salir a Internet.

**Login y roles (auth-backend, auth-web)**
- **P1.** Quitar por completo `PANEL_DEV_MODE`, `X-Store-Slug` y `tenant.StoreRoutes` (`GET/POST /panel/stores` sin autenticación) de la compilación de producción, o al menos dejarlos tras A2. Hoy `GET /api/panel/stores` lista **todos** los locales.
- **P2.** Autorización por rol: hoy cualquiera entra como dueño. Con `cashier`, permitir solo `GET /orders`, el stream, `confirm-cash` y `transition`. Catálogo, tema, puntos, tienda y fotos solo para `owner`. Hace falta una prueba por ruta.
- **P3.** Sesión: cookie `HttpOnly; Secure; SameSite=Lax`, con prefijo `__Host-`, token de 256 bits guardado como sha256 (el esquema ya lo prevé), rotación al iniciar sesión, vencimiento y cierre de sesión que borre la fila. Middleware de `Origin` (M6). Límite por IP **y** por correo en el login, con mensajes que no revelen si el correo existe. argon2id con parámetros de OWASP (m=19 MiB o más, t=2, p=1).
- **P4.** El slug del panel en la URL (`/panel/[slug]`) debe validarse contra las memberships de la sesión; el local nunca debe salir de la URL.

**Wompi (payments-backend, payments-web)**
- **P5.** Verificar la firma del webhook (checksum de los campos que indique la documentación vigente, comparado con `hmac.Equal` / `subtle.ConstantTimeCompare`) **antes** de cualquier escritura. Resolver el local solo con `resolve_payment_account(id de la URL)`. Idempotencia con `payment_events (account_id, dedupe_key)`.
- **P6.** Al aprobar, comprobar que el monto y la moneda de la transacción **coinciden** con `orders.total_cents`, y que la `reference` corresponde a un pedido del mismo local. La `reference` no debe ser predecible. La URL de retorno no confirma nada (regla 3).
- **P7.** Los secretos de la pasarela van cifrados con AES-256-GCM (nonce aleatorio por registro y el `store_id` como datos asociados para que no se puedan intercambiar entre locales), con la llave maestra en KMS. Nunca deben salir en respuestas ni en logs, y `payment_events.payload` no debe guardar datos personales.

**AWS (infra)**
- **P8.** TLS en el borde con HSTS. `TRUSTED_PROXIES` con la red exacta del proxy o del ALB, y el proxy debe sobrescribir `X-Forwarded-For` (A1). El tiempo de inactividad del ALB debe ser mayor que la señal de vida del SSE (20 s).
- **P9.** RDS no público, con `sslmode=verify-full`. Contraseñas en Secrets Manager. La API usa `app_api`; las migraciones corren aparte con `migrator`; el superusuario nunca va en la aplicación.
- **P10.** S3 privado con CloudFront (OAC) para las fotos, con `Content-Type: image/jpeg` y `nosniff`. Las subidas deben seguir pasando por `Reencode` (no usar URL prefirmadas directas sin validar).
- **P11.** Limitadores distribuidos: el de `ratelimit.go` y los cupos SSE viven en memoria de cada instancia. Con ECS y varias instancias hacen falta límites en el WAF o en el ALB, o un almacén compartido.
- **P12.** CloudWatch sin tokens: confirmar que el proxy TLS no registra la ruta completa (`/m/<token>`, `/pedido/<tracking>`) o que la enmascara. Los logs de acceso de Next también llevan la ruta.

---

## Pruebas realizadas (resumen)

| Prueba | Resultado |
|---|---|
| 12 × `POST /api/public/orders` sin XFF vía :3000 | 10 × 400, luego 429 |
| 12 × lo mismo con XFF distinto | 12 × 400, **nunca 429** (A1) |
| Cabeceras de `/`, `/panel`, `/api/health` | sin CSP, XFO, nosniff ni Referrer-Policy (M3) |
| Preflight CORS desde un origen ajeno | 405, sin `Access-Control-*` (bien) |
| `POST /api/panel/stores` con `text/plain` y `Origin` ajeno | se procesa (422 de validación) (M6) |
| `PATCH /api/panel/store` sin `X-Store-Slug` | 401 (bien) |
| IDOR: producto, QR y regenerar de B con el slug de A | 404 (bien) |
| Path traversal en `/api/public/images/` | 404 (bien) |
| 20 streams de caja en un local de prueba más uno | el 21 recibe 429 (M1) |

No se creó ningún dato: las pruebas de pedidos usaron tokens de QR inválidos y la de `POST /stores`, un tipo de negocio inválido. Los streams se abrieron sobre un local `smoke-*` durante unos segundos.

## Ola 2: plataforma N2 (28 de diciembre de 2026)

Revisión de código (`n2-security`), ataque autorizado contra la app local (`qa-ataque`) y
fuzzing nativo de Go (`qa-fuzz`, 18 objetivos, más de 11 millones de entradas). Todo
**[Verificado]** y **corregido**.

| Gravedad | Hallazgo | Corrección |
|---|---|---|
| Alta | El límite por IP se saltaba cambiando `X-Forwarded-For` a través del rewrite de Next (170 peticiones, 0 frenadas) | `frontend/proxy.ts` borra los encabezados de IP del cliente cuando Next es la entrada (fuera de producción; allí Caddy los reemplaza). Ahora: 120 pasan y 50 dan 429 |
| Media | Crear eventos sin límite y sin tope total por persona (ocupar rutas de negocios reales) | 10 creaciones por minuto y 20 lugares / 50 eventos por persona (`internal/platform/limits`) |
| Media | Fotos de lo eliminado se seguían sirviendo con caché de un año | Se borran al eliminar; caché de 1 hora para `stores/` y `events/` |
| Baja | Textos de eventos sin limpiar de control y bidi; luego U+061C en todos los textos | `internal/platform/text` rechaza control y todo `Bidi_Control` |
| Baja | Un dueño podía, en la base, quitarse la suspensión de un evento | Trigger `events_protect_moderation` (migración 00008) |
| Baja | NUL en slugs y en `q` de admin daba 500 | `httpx.ValidSlug` / `ValidText`: 404 o 400 |
| Baja | `SameOrigin` confiaba en `X-Forwarded-Host` de cualquiera | Solo si viene de un proxy de confianza |
| Baja | `joinUrl` aceptaba caracteres invisibles (`…/\u202Egpj.exe`) | Rechaza `unicode.Cf` |
| Baja | `parseTime` aceptaba `+24:60` y horas de un dígito; zonas no canónicas (`America/./Bogota`) | RFC 3339 estricto, desfase ≤ ±14 h y forma canónica de zona |
| Baja (menú) | Impuesto negativo con centavos sueltos; desborde de `int64` con un precio enorme | `Compute` acota la base a la línea y revisa el tope antes de sumar |

Resistió: edición cruzada, escalada a admin, asignación masiva de campos, CSRF desde el
navegador, SQL, XSS almacenado (HTML, `<title>`, meta y JSON-LD), archivos maliciosos y bombas
de descompresión, salir de la carpeta de imágenes, carreras sobre los topes y las rutas, y
fugas en las APIs públicas.

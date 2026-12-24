---
name: flujo-completo
description: Plan, reglas y contratos de la nueva fase 2 de pedidos-qr (flujo completo sin login - plataforma del dueño, pedidos, caja en tiempo real y seguimiento). Úsala siempre que trabajes en cualquier parte de esa fase, como coordinador o como agente de una tarea.
---

# Fase 2: flujo completo, sin login

Proyecto: plataforma SaaS de pedidos y pago por QR. Código en `pedidos-qr/`
(la raíz git es `pedidos-qr-kit/`). Antes de escribir código lee, en este orden:

1. `pedidos-qr/CLAUDE.md`: las 11 reglas que no se rompen. Siguen vigentes todas.
2. `pedidos-qr/docs/ARQUITECTURA.md`: secciones Estados, API, Cálculo de totales, Tiempo real y Seguridad.
3. `pedidos-qr/docs/PRODUCTO.md`: reglas de negocio.
4. `pedidos-qr/docs/DISENO.md`: pantallas.
5. `contracts.md` (en esta carpeta): rutas, formas JSON y eventos. **Es la fuente de verdad entre agentes.**
6. `agents.md` (en esta carpeta): quién es dueño de qué archivos.

## Objetivo

Que cualquier negocio pueda, sin ayuda técnica:

1. crear su local y elegir tipo de negocio;
2. subir categorías, productos con fotos, opciones y precios;
3. crear sus puntos QR (mesas, barra, mostrador o uno solo) y imprimirlos;
4. ajustar su diseño (preset, color, layout) y abrir o cerrar el local;

y que su cliente, al escanear, pida y pague en caja, el pedido llegue al
tablero de caja en tiempo real y el cliente siga su estado en el celular.

**Prioridad: el flujo completo funcionando. No importa que sea bonito.**
Sí importa que sea simple: pocas pantallas, textos claros, en español de
Colombia, tratando de "tú". Nada de jerga técnica para el dueño.

## Lo que cambia respecto a docs/FASES.md

- El **login, los roles y el equipo pasan a la última fase de producto**.
  Mientras tanto el panel usa el **modo de desarrollo sin login** (abajo).
- El **autoservicio del dueño** (antes fase 4) entra en esta fase.
- El **pago en línea con Wompi** sigue siendo la fase siguiente. Aquí solo
  hay pago en caja (`payment_method = counter`).

## Modo de desarrollo sin login (temporal)

- Variable `PANEL_DEV_MODE=true`. Solo funciona con `APP_ENV=development`:
  la API **se niega a arrancar** si `APP_ENV=production` y está activa.
- El panel identifica el local con el encabezado `X-Store-Slug`. El middleware
  `auth.Panel` (en `internal/auth`) lo resuelve en `stores`, verifica que
  esté activo y pone en el contexto: `StoreID`, `Role = owner`, `UserID = nil`.
  Los handlers **solo** leen el local con `auth.FromContext(ctx)`; nunca de un
  `store_id` del cuerpo ni de la ruta.
- Cuando llegue el login, solo se reemplaza la forma de resolver el local
  (sesión + `memberships`). Los handlers no cambian. Por eso **todo** acceso
  del panel pasa por `auth.FromContext`.
- Riesgo conocido y aceptado: con `WEB_BIND=0.0.0.0`, cualquiera en la misma
  red puede abrir el panel. Es solo para desarrollo local.

## Reglas para todos los agentes

1. **Respeta la propiedad de archivos** de `agents.md`. Si necesitas cambiar
   un archivo que no es tuyo, no lo toques: anótalo en tu informe final.
2. **No crees migraciones** ni agregues dependencias (`go get`, `pnpm add`).
   Ya están las que se necesitan; si falta algo, repórtalo.
3. **No hagas git** (ni commit, ni push, ni checkout). El usuario hace los commits.
4. Toda consulta a tablas con RLS va dentro de `db.WithTenant`. El local sale
   de `auth.FromContext` (panel), `tenant.ResolveQR` o `tenant.ResolveTracking`
   (cliente). Nunca del cuerpo de la petición.
5. Dinero en centavos `int64`. El servidor calcula todos los totales.
6. Los cambios de estado del pedido pasan **solo** por la máquina de estados de
   `internal/order`.
7. Cada cambio de lógica trae su prueba. Pruebas de integración con
   `dbtest.AppPool(t)` / `dbtest.AdminPool(t)`, cada una con sus propios
   locales (slug `test-<uuid>`) y limpieza en `t.Cleanup`.
8. Usa `sqlc` para las consultas (`make sqlc` desde `pedidos-qr/`). Pon tus
   consultas en archivos nuevos de tu carpeta en `db/queries/`.
9. Errores HTTP con `httpx.WriteError(w, status, CODE, mensaje)`; el mensaje
   en español y útil para quien lo lee.
10. Textos de interfaz en español de Colombia, con "tú". Código en inglés.
11. Nada de secretos en código, logs ni salida de pruebas.

## Comandos (desde `pedidos-qr/`)

En PowerShell, primero recarga el PATH:
`$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`

- `make sqlc`: regenera el código de las consultas (usa Docker).
- `make test-go`: migra `pedidos_test` y corre las pruebas de Go.
- `make test-web`: pruebas del frontend (vitest).
- `make lint`: golangci-lint, sqlc diff, ESLint y tsc.
- Para una sola prueba de Go: carga las variables `TEST_*` de `.env` y corre
  `go test ./internal/<paquete>/ -run <Nombre> -count=1` desde `backend/`.

La base de datos de pruebas es compartida entre agentes: no borres datos que
no creaste.

## Definición de terminado (de cada agente)

- `go vet`, `golangci-lint run` y las pruebas de tu paquete en verde.
- Frontend: `pnpm lint`, `pnpm typecheck` y `pnpm test` sin errores en tus archivos.
- Lo que hiciste cumple `contracts.md` al pie de la letra. Si tuviste que
  desviarte, explícalo en el informe.
- Informe final corto: qué hiciste, qué probaste, qué quedó pendiente y qué
  archivos ajenos necesitan un cambio.

## Criterio de aceptación de la fase

Desde un navegador, sin ayuda técnica:

1. creo un local nuevo, subo 3 productos con foto y opciones, creo 4 mesas e
   imprimo sus QR;
2. escaneo un QR con el celular, pido y elijo "Pagar en caja";
3. el pedido aparece en la caja en menos de 2 segundos con su mesa;
4. confirmo el pago, lo marco en preparación, listo y entregado, y el celular
   se actualiza en cada paso;
5. si nadie paga en 20 minutos, el pedido vence.

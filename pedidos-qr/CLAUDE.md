# Plataforma de compra y pago por QR para locales físicos (SaaS)

El cliente escanea un QR en el local, ve el catálogo, pide y paga desde el celular. El pedido pagado aparece en la caja con su punto de origen (mesa, barra, mostrador). Sirve a cualquier comercio físico. **La demo se enfoca en restaurantes y locales pequeños**, pero el núcleo no asume comida.

Lee antes de trabajar:
- `docs/PRODUCTO.md`: alcance del MVP y reglas de negocio
- `docs/ARQUITECTURA.md`: módulos, API, pagos, seguridad, AWS
- `docs/DISENO.md`: pantallas, tokens y temas por local
- `docs/FASES.md`: orden de construcción
- `db/migrations/00001_init.sql`: esquema inicial

## Stack
- Backend: Go (última estable), `chi`, `pgx/v5`, `sqlc`, `goose`, `slog`
- Frontend: Next.js (App Router), TypeScript estricto, Tailwind CSS
- Base de datos: PostgreSQL con Row Level Security
- Tiempo real: Server-Sent Events + `LISTEN/NOTIFY`
- Local: Docker Compose. Producción: AWS con Terraform

## Estructura
```
backend/
  cmd/api/              main
  internal/
    tenant/  auth/  catalog/  order/  payment/  realtime/
    platform/           db, config, http, crypto
frontend/
  app/(cliente)/m/[token]/     catálogo, carrito, pago, seguimiento
  app/(panel)/panel/           caja, catálogo, puntos QR, diseño, pagos, equipo
  components/  lib/  styles/
db/migrations/  db/queries/
infra/                  Terraform
```

## Reglas que no se rompen
1. **Aislamiento entre locales.** Toda tabla de negocio lleva `store_id` y RLS. Toda consulta corre dentro de `WithTenant(ctx, storeID, fn)`, que abre una transacción y ejecuta `set_config('app.store_id', $1, true)`. La API se conecta con un rol que no es dueño de las tablas ni superusuario.
2. **El servidor calcula los precios.** El navegador envía IDs y cantidades, nunca totales.
3. **Solo el webhook verificado, la consulta directa a la pasarela o una persona del local confirma un pago.** La URL de retorno del navegador no confirma nada. En pago por transferencia, la captura que sube el cliente tampoco: solo ayuda a la caja a buscar el pago en su app del banco.
4. **Los webhooks son idempotentes.** Recibir el mismo evento dos veces deja un solo pago y un solo pedido en caja.
5. **La plataforma nunca recibe el dinero.** Cada local cobra con su propia cuenta de la pasarela.
6. **Dinero en centavos, `int64`/`bigint`.** Nunca `float`.
7. **Los ítems del pedido guardan copia de nombre y precio.** Editar la carta no altera pedidos anteriores.
8. **No tocamos datos de tarjeta.** Siempre checkout alojado por la pasarela.
9. **Secretos fuera del repositorio, de los logs y del chat.** `.env` en `.gitignore`, `.env.example` con valores ficticios.
10. **El núcleo es genérico.** Tablas, módulos y rutas dicen `store`, `product`, `order`, `service_point`; nunca `restaurant`, `dish` ni `table`. Las diferencias entre negocios son configuración del local. Prohibido `if business_type == ...` fuera de los valores iniciales y los textos.
11. **Los estados del pedido cambian solo por la máquina de estados** de `internal/order`.

## Forma de trabajar
- Una fase de `docs/FASES.md` a la vez. Presenta un plan corto antes de escribir código.
- Cada cambio de lógica trae su prueba. Obligatorias: aislamiento entre locales, cálculo de totales, firma y repetición de webhooks, transiciones de estado.
- Antes de integrar una pasarela, consulta su documentación vigente. No inventes campos ni endpoints.
- No agregues dependencias sin explicar por qué.
- Código e identificadores en inglés; textos de interfaz en español de Colombia, tratando de "tú".
- Al cerrar una fase: pruebas en verde, linter limpio y su criterio de aceptación comprobado.

## Comandos (créalos en la fase 0 con un Makefile)
`make dev` · `make test` · `make lint` · `make migrate` · `make sqlc` · `make seed`

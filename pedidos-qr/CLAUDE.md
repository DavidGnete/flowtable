# Plataforma nacional de lugares, con menú digital por QR (SaaS)

Reúne restaurantes, hoteles, sitios turísticos y eventos de cada ciudad y pueblo de Colombia, empezando por Medellín. Conecta a las personas con los lugares por chat privado; no vende reservas ni mueve dinero.

Se construye sobre el sistema de pedidos por QR que ya existe, que pasa a ser el **menú digital**: un módulo para restaurantes que el administrador activa a mano. Con el menú, el cliente escanea un QR en el local, ve el catálogo, pide y paga en caja o por transferencia. El pedido aparece en la caja con su punto de origen (mesa, barra, mostrador). El menú sirve a cualquier comercio físico y su núcleo no asume comida.

Lee antes de trabajar:
- `docs/PLATAFORMA.md`: qué es la plataforma, planes, rutas, datos, chat, visitas y mapa
- `docs/ARQUITECTURA-PLATAFORMA.md`: decisiones cerradas, piezas, carpetas y cuándo entra cada servicio
- `docs/FASES-PLATAFORMA.md`: orden de construcción actual (N1 a N7)
- `docs/diseno/DISENO.md` y sus imágenes: diseño de las pantallas públicas, chat, publicar y panel. Las imágenes mandan sobre cualquier descripción; `docs/diseno/codigo/` es solo referencia de medidas, nunca código de la app
- `docs/PRODUCTO.md`: alcance y reglas de negocio del menú digital
- `docs/ARQUITECTURA.md`: módulos, API, pagos, seguridad y AWS del menú digital
- `docs/DISENO.md`: pantallas del menú digital y la caja (conservan su diseño)
- `docs/FASES.md`: fases originales del menú digital (ya cerradas hasta la 2; el resto lo reemplaza `FASES-PLATAFORMA.md`)
- `db/migrations/`: esquema real. Revísalo antes de agregar tablas y reutiliza lo que exista

## Stack
- Backend: Go (última estable), `chi`, `pgx/v5`, `sqlc`, `goose`, `slog`. Un solo backend dividido en módulos
- Frontend: Next.js (App Router), TypeScript estricto, Tailwind CSS
- Base de datos: PostgreSQL con Row Level Security
- Tiempo real: Server-Sent Events + `LISTEN/NOTIFY` (caja y chat)
- Archivos: almacenamiento local en desarrollo; S3 + CloudFront en producción, con la misma interfaz
- Correo: buzón de prueba en local; SES en producción (desde N5)
- Mapas: proveedor detrás de una interfaz (desde N1)
- Local: Docker Compose. Producción: AWS con Terraform

## Estructura
```
backend/
  cmd/api/              main
  internal/
    tenant/  auth/  catalog/  order/  payment/  realtime/  media/   menú digital (ya existen)
    place/  city/  event/                                           lugares
    chat/  visit/                                                   mensajes y visitas
    admin/                                                          administración
    platform/           db, config, http, crypto
frontend/
  app/(publico)/               inicio, ciudades, páginas de lugares, publicar, mensajes
  app/(cliente)/m/[token]/     catálogo, carrito, pago, seguimiento
  app/(panel)/panel/           caja, catálogo, puntos QR, diseño, pagos, equipo, visitas
  app/(admin)/admin/           aprobar, suspender, activar el menú
  components/  lib/  styles/
db/migrations/  db/queries/
infra/                  Terraform
```
Las carpetas nuevas son una guía; se ajustan al código real en N1.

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
12. **Los límites de cada lugar los aplica el servidor.** Ocultar un botón no basta. Los límites salen de una configuración por lugar, no de constantes repartidas en el código.
13. **Una conversación solo la leen sus participantes; lo garantiza la base de datos.** Con RLS, no solo con filtros en la API. Un administrador solo lee una conversación reportada, y queda registro.
14. **La plataforma no recibe, guarda ni transfiere el dinero de los clientes de un lugar.** No hay reservas ni cobros entre personas y lugares.
15. **Ninguna ciudad tiene código propio.** Una ciudad nueva se publica solo con datos.
16. **El menú digital es un módulo del mismo backend, y sus pruebas siguen en verde.** Cada fase termina con `make test`, `make lint` y `make smoke` completos.
17. **Nada se publica en internet sin login ni con modos de desarrollo activos** (`PANEL_DEV_MODE`, `LOAD_TEST`, personas de prueba). La API se niega a arrancar así en producción.

## Forma de trabajar
- Una fase de `docs/FASES-PLATAFORMA.md` a la vez, en la rama `plataforma`. Presenta un plan corto antes de escribir código.
- En cada fase con pantallas, mira primero su imagen en `docs/diseno/` y al terminar compara el resultado con ella.
- Un módulo usa a otro por sus funciones, no leyendo sus tablas directamente.
- Cada cambio de lógica trae su prueba. Obligatorias: aislamiento entre locales y entre conversaciones, cálculo de totales, firma y repetición de webhooks, transiciones de estado y límites por lugar.
- Datos ficticios en pruebas y ejemplos. Las llaves van solo en `.env`, nunca en el chat.
- Antes de integrar una pasarela o un proveedor (mapas, correo, Google), consulta su documentación vigente. No inventes campos ni endpoints.
- No agregues dependencias sin explicar por qué y esperar aprobación.
- Código e identificadores en inglés; textos de interfaz en español de Colombia, tratando de "tú".
- Al cerrar una fase: pruebas en verde, linter limpio y su criterio de aceptación comprobado.

## Comandos (créalos en la fase 0 con un Makefile)
`make dev` · `make test` · `make lint` · `make migrate` · `make sqlc` · `make seed` · `make smoke`

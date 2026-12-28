# Agentes y dueños de archivos

Rutas relativas a `pedidos-qr/`. Un agente solo edita sus archivos. Si necesita
cambiar uno ajeno, lo anota en su informe y el coordinador decide.

Del **coordinador** (nadie más los toca):
- `CLAUDE.md`;
- `db/migrations/**`;
- `docs/**`, salvo lo que se asigne abajo;
- `compose.yaml`, `Makefile`, `.env.example`;
- `.claude/skills/**`.

## N1. Ciudades y páginas públicas

### `n1-backend` (API pública de lugares, ciudades y eventos)
- **Lee:** contracts.md N1.1, N1.2, N1.3 y N1.7 (backend).
- **Es dueño de:**
  - `backend/internal/city/**`, `backend/internal/place/**` y `backend/internal/event/**`,
    con sus paquetes `citydb`, `placedb` y `eventdb` generados;
  - `db/queries/city/**`, `db/queries/place/**` y `db/queries/event/**`;
  - `sqlc.yaml`: agregar los tres módulos y actualizar el comentario sobre `stores`;
  - `backend/cmd/api/routes.go`: solo montar las rutas nuevas bajo `/public`.
- Puede **leer** `internal/tenant`, `internal/media` y `internal/platform`, pero no
  editarlos.

### `n1-seed` (datos e ilustraciones de ejemplo)
- **Lee:** contracts.md N1.1, N1.2 y N1.6, y `docs/diseno/codigo/*.html` para las
  ilustraciones.
- **Es dueño de:**
  - `backend/cmd/seed/**`. Agrega la parte de la plataforma **sin cambiar** cómo se
    crean hoy los locales del menú digital;
  - `frontend/public/images/demo/pl-*.svg`, solo archivos nuevos con ese prefijo.
- No depende de los módulos Go de `n1-backend`: escribe directo en la base con SQL
  propio dentro de `cmd/seed`.

### `n1-web` (pantallas públicas y SEO)
- **Lee:** contracts.md N1.3, N1.4, N1.5 y N1.7 (frontend), `docs/diseno/DISENO.md`
  y las imágenes 1, 2 y 3 de `docs/diseno/`.
- **Es dueño de:**
  - `frontend/app/(publico)/**`;
  - `frontend/app/page.tsx`: lo **borra** y lo reemplaza por `app/(publico)/page.tsx`;
  - `frontend/app/sitemap.ts` y `frontend/app/robots.ts`;
  - `frontend/components/plataforma/**`;
  - `frontend/lib/plataforma/**`, con sus pruebas.
- **No toca:**
  - `frontend/app/(cliente)/**`, `frontend/app/(panel)/**` ni `components/ui/**`;
  - `lib/images.ts`, aunque sí lo usa.
- Mientras la API real no tenga las rutas, prueba con datos simulados que cumplan el
  contrato. Las ilustraciones `pl-*.svg` las hace `n1-seed`. Si todavía no existen,
  usa un marcador simple y no las crees tú.

## N2. Crear y editar lugares y eventos

Ya hecho por el coordinador, y nadie más lo toca:
- `db/migrations/00007_platform_editing.sql`;
- `internal/auth/person.go`;
- `internal/platform/db/person.go`;
- `internal/tenant/persons.go` y `db/queries/tenant/persons.sql`;
- el montaje de rutas en `cmd/api/routes.go`.

Si un agente necesita un cambio ahí, lo pide en su informe.

### `n2-me-places` (backend, lugares de la persona)
- **Lee:** contracts.md N2.1, N2.2, N2.3 y N2.7.
- **Es dueño de:**
  - `backend/internal/place/**`: implementa `MeRoutes` en `me.go` y los archivos que
    necesite. También actualiza las consultas públicas de N1 para excluir `deleted_at`;
  - `db/queries/place/**`.
- Las pruebas de integración de lugares (nuevas) van en `internal/place/`.

### `n2-me-events` (backend, eventos de la persona y fotos de eventos)
- **Lee:** contracts.md N2.1, N2.2, N2.4 y N2.7.
- **Es dueño de:**
  - `backend/internal/event/**`: implementa `MeRoutes`, actualiza las consultas
    públicas (excluir lo eliminado, `locationKind` y `joinUrl`) y escribe sus pruebas;
  - `db/queries/event/**`;
  - `backend/internal/media/**`, **solo** para agregar las llaves y el guardado de
    `events/...`. No cambia el comportamiento actual de `stores/...`, `demo/...` ni las
    capturas de pago;
  - `backend/internal/city/**`, solo si hace falta ajustar las formas JSON públicas de
    eventos y sus pruebas.

### `n2-admin-api` (backend, administración, limitador compartido y datos de prueba)
- **Lee:** contracts.md N2.1, N2.2, N2.5 y N2.7.
- **Es dueño de:**
  - `backend/internal/admin/**`;
  - `db/queries/admin/**`, con su entrada en `sqlc.yaml`;
  - **el limitador compartido:** lo crea en `backend/internal/platform/httpx/` y
    reemplaza los limitadores propios de `internal/city/ratelimit.go` e
    `internal/order/ratelimit.go` con cambios mínimos. Las pruebas de `order` y `city`
    siguen en verde;
  - `backend/cmd/seed/**`: agrega 3 personas de prueba ("Laura (prueba)", "Andrés
    (prueba)", "Sofía (prueba)") y 1 administradora ("Admin (prueba)"), con
    `is_dev=true`, un correo `@example.invalid` y `password_hash='!dev-no-login'`. Los
    lugares y eventos de ejemplo pasan a ser de Laura (membership `owner` y
    `owner_user_id`).

### `n2-web-editor` (frontend: `/publicar` y el panel del dueño)
- **Lee:** contracts.md N2.3, N2.4 y N2.6, `docs/diseno/5-publicar-lugar.png` y
  `docs/diseno/6-panel-dueno.png`.
- **Es dueño de:**
  - `frontend/app/(publico)/publicar/**`;
  - `frontend/app/(panel)/panel/lugares/**` y `frontend/app/(panel)/panel/eventos/**`;
  - la sección nueva "Tus lugares y eventos" en `frontend/app/(panel)/panel/page.tsx`.
    Solo agrega; "Mis locales" queda igual;
  - `frontend/components/editor/**` y `frontend/lib/editor/**`;
  - `frontend/lib/images.ts`: solo aceptar llaves `events/...`.
- **Usa** el selector de persona de `n2-web-admin` (`components/dev/PersonBar.tsx`).
  Mientras no exista, deja un marcador.

### `n2-web-admin` (frontend: `/admin`, selector de persona y evento virtual público)
- **Lee:** contracts.md N2.2, N2.5 y N2.6.
- **Es dueño de:**
  - `frontend/app/(admin)/**`;
  - `frontend/components/admin/**`;
  - `frontend/components/dev/**` y `frontend/lib/dev/**`: el selector, la cookie y el
    helper `devPersonHeaders()` para los fetch del servidor;
  - de las páginas públicas de N1, **solo** lo necesario para eventos virtuales (página
    del evento y tarjetas): `app/(publico)/[region]/[slug]/event.tsx`,
    `components/plataforma/cards.tsx` y `lib/plataforma/types.ts`.

### Revisiones de N2 (después de los cinco agentes)
- `n2-qa`: dueño de `backend/cmd/smoke/**`. Agregó la sección "Plataforma N2" a `make smoke`.
- `n2-security` y `n2-visual`: solo leen y reportan, sin editar.
- El coordinador creó `internal/platform/limits` y `internal/platform/text`, y la migración
  `00008_platform_fixes.sql`. Los arreglos de N2.8 los hicieron n2-me-events (eventos y
  lugares), n2-admin-api (admin y `Cache-Control` de media), n2-web-editor y n2-web-admin.

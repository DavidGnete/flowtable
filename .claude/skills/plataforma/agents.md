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

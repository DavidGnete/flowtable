# Contratos de la plataforma

Fuente de verdad entre agentes. Si algo no está aquí, pregunta en tu informe; no
lo inventes.

---

## N1. Ciudades y páginas públicas

### N1.1 Base de datos (ya aplicada: `db/migrations/00006_platform_places.sql`)

Léela completa antes de empezar. Resumen:

- `departments` y `cities`: los administra la plataforma. La API (`app_api`) solo
  **lee**. Sin RLS. Una ciudad se ve si `is_published` y su departamento existe.
  Un departamento se ve si `is_published` **y** tiene al menos una ciudad publicada.
- `place_types`: `restaurant`, `hotel` y `tourist-site`, con `name`, `name_plural`,
  `path_segment` (`restaurantes`, `hoteles`, `sitios-turisticos`) y `schema_type`.
  **El código nunca pregunta por un tipo concreto**: usa estos datos.
- `stores` (el lugar) tiene ahora: `city_id`, `place_type`, `description`, `address`,
  `lat`, `lng`, `page_color` (`green|wine|blue|yellow|sky`), `status`
  (`draft|in_review|published|suspended`), `published_at`, `menu_enabled`,
  `is_example`, `limits` (`{"photos": 3}`).
- `place_photos`, `place_hours` (1 = lunes … 7 = domingo; `closes < opens` cruza la
  medianoche) y `place_special_days`: RLS por local más la política
  `public_read_published` (cualquiera **lee** lo de un lugar publicado).
- `events` y `event_photos`: en N1 la API solo lee (`public_read_published`).
  `store_id` es opcional (el evento puede ser en un lugar o no).
- Rutas: un trigger impide que una ciudad y un departamento compartan ruta, que una
  ruta de ciudad o departamento sea una ruta de la app (`is_reserved_root_slug`), y
  que un lugar o evento use una subruta de ciudad (`eventos`, las categorías…) o la
  ruta de otro lugar o evento.
- `stores` no tiene RLS. Para leerlo desde `place` se usan solo las columnas públicas
  y siempre con `status = 'published'`. Actualiza el comentario de `sqlc.yaml`: `stores`
  se consulta desde `tenant`, `auth` y `place`.

### N1.2 Reglas de lo que se ve en público

Un **lugar es visible** solo si cumple las cuatro condiciones:

1. `status = 'published'`;
2. `is_active`;
3. su ciudad está publicada;
4. tiene **al menos 1 foto**.

Las fotos que entrega la API son como máximo `limits->>'photos'`, que vale 3 por
defecto, y **nunca más de 3** en esta versión, aunque haya más guardadas. El orden
es `position`, luego `created_at`.

Un **evento es visible** si cumple las tres condiciones:

1. `status = 'published'`;
2. su ciudad está publicada;
3. tiene al menos 1 foto.

Aplica el mismo tope de fotos. Los **listados** solo muestran eventos con
`ends_at > now()`, ordenados por `starts_at`. La **página** de un evento terminado
sigue abierta, con `ended: true`.

Lo que no es visible responde **404**, sin decir si existe:

- `REGION_NOT_FOUND` para departamentos y ciudades;
- `PAGE_NOT_FOUND` para lugares y eventos.

### N1.3 API pública (módulos Go `city`, `place`, `event`, bajo `/api/public`)

Todas responden JSON y son de solo lectura. Las fechas van en RFC 3339, las horas
en `"HH:MM"` (24 h) y las coordenadas como número o `null`. Las imágenes son llaves
(`stores/…jpg` o `demo/….svg`) que el frontend convierte en URL con
`lib/images.ts`.

**Tipos comunes**
```
PlaceType  = { slug, name, namePlural, pathSegment, schemaType }
Photo      = { key, alt }
CityRef    = { slug, name }
OpenStatus = { state: "open" | "closed" | "unknown",
               closesAt: "HH:MM" | null,          // si está abierto
               opensAt: { weekday: 1..7, time: "HH:MM" } | null }  // próxima apertura
             // Se calcula en el servidor con la hora del local (stores.timezone),
             // contando place_special_days. "unknown" si no tiene horario.
PlaceCard  = { slug, name, type: PlaceType, summary,   // summary: descripción cortada a 160 caracteres sin partir palabras
               color, photo: Photo, address, lat, lng, isExample, openStatus, city: CityRef }
EventCard  = { slug, title, startsAt, endsAt, timezone, venueName, color,
               photo: Photo, isExample, city: CityRef }
CityCard   = { slug, name, summary, coverKey, department: { slug, name } }
```

**Rutas**

| Ruta | Responde |
|---|---|
| `GET /public/regions` | `{ "cities": [CityCard], "departments": [{ slug, name, cityCount }] }`. Solo publicados, ordenados por nombre. Lo usa el buscador del inicio |
| `GET /public/regions/{slug}` | Ciudad: `{ "kind": "city", "city": CityCard & { lat, lng }, "placeTypes": [PlaceType & { count }], "eventCount": n }`. `placeTypes` trae todos los tipos, con `count` 0 si no hay. Departamento: `{ "kind": "department", "department": { slug, name, summary }, "cities": [CityCard] }`. 404 `REGION_NOT_FOUND` |
| `GET /public/cities/{city}/places?type={pathSegment}&limit={1..48, def 24}&offset={n}` | `{ "places": [PlaceCard], "total": n }`. Sin `type` trae todos. Tipo desconocido: 404 `REGION_NOT_FOUND`. Orden: primero los que no son ejemplo, luego `published_at` desc y `name` |
| `GET /public/cities/{city}/events?limit={1..48, def 24}&offset={n}` | `{ "events": [EventCard], "total": n }`. Solo próximos |
| `GET /public/cities/{city}/pages/{slug}` | Lugar: `{ "kind": "place", "place": PlaceDetail }`. Evento: `{ "kind": "event", "event": EventDetail }`. 404 `PAGE_NOT_FOUND` (también si es de otra ciudad) |
| `GET /public/discover?limit={1..24, def 8}` | `{ "cities": [CityCard], "events": [EventCard], "placeGroups": [{ "type": PlaceType, "places": [PlaceCard] }] }`, de todas las ciudades publicadas. Un grupo por tipo, en el orden de `position`, **solo si tiene lugares**. Los eventos van primero en el orden de la página |
| `GET /public/sitemap` | `{ "entries": [{ "path": "/medellin", "updatedAt": "…" }] }`. Departamentos y ciudades visibles, las páginas de categoría (`/medellin/hoteles`) y `/medellin/eventos` **solo si tienen contenido**, los lugares visibles y los eventos visibles no terminados. Máximo 50.000 entradas |

```
PlaceDetail = PlaceCard & {
  description, photos: [Photo],            // 1..3, según N1.2
  hours: [{ weekday: 1..7, ranges: [{ opens, closes }] }],   // los 7 días; ranges vacío = cerrado
  specialDays: [{ day: "YYYY-MM-DD", closed, opens, closes, note }],  // próximos 60 días
  timezone, menuEnabled, updatedAt
}
EventDetail = EventCard & {
  description, hostName, photos: [Photo], address, lat, lng,
  place: { slug, name } | null,            // solo si el lugar es visible
  ended: boolean, updatedAt
}
```

Límites y protección:
- Cada ruta usa el limitador por IP que ya existe, con un tope generoso: 120 por minuto.
- Las respuestas llevan `Cache-Control: public, max-age=60`.
- Cada consulta es de tamaño acotado: no hay listados sin `limit`.

### N1.4 Pantallas (Next.js, carpeta `app/(publico)/`)

Tipografía, colores y medidas: `docs/diseno/DISENO.md`.
- Gabarito para títulos y precios, Atkinson Hyperlegible para textos. Se cargan con
  `next/font/google` **solo en el layout de `(publico)`**: el menú digital y el
  panel no cambian.
- El color del lugar o evento (`color`) cubre toda su página:
  - verde `#0B5D4B`, vino `#7A1F2B` y azul `#1F4FA3`, con texto blanco;
  - amarillo `#F7D560` y cielo `#BFE0EA`, con texto `#17231F`.
- Primero celular, con márgenes de 20 px. En pantallas anchas, foto a la izquierda e
  información a la derecha.

| Ruta | Imagen de referencia | Contenido |
|---|---|---|
| `/` | Página de eventos de Luma (estructura, no su marca) | Título y frase. **Buscador de ciudades y pueblos** con sugerencias de `GET /public/regions`; al elegir, va a `/{slug}`. Botones **"Descubrir eventos"** (`/descubrir#eventos`) y **"Descubrir lugares"** (`/descubrir#lugares`) |
| `/descubrir` | 1-medellin.png (lista) | Las ciudades publicadas, como tarjetas con su ilustración. Debajo, "Próximos eventos" (`id="eventos"`) y los grupos de lugares (`id="lugares"` en el primero), cada uno con "Ver todos" que lleva a `/{ciudad}/{pathSegment}` si hay una sola ciudad |
| `/{region}` (ciudad) | 1-medellin.png | Ilustración de portada, nombre y "Cambiar ciudad" (`/descubrir`), resumen, **filtros como enlaces** (Todo, cada tipo con `count > 0` y Eventos si `eventCount > 0`), lista mezclada (primero hasta 3 eventos próximos, luego lugares) y **mapa ilustrado** con los puntos |
| `/{region}` (departamento) | — | Nombre, resumen y tarjetas de sus ciudades |
| `/{ciudad}/{pathSegment}` | 1-medellin.png | Misma cabecera con el filtro activo, solo lugares de ese tipo, paginados |
| `/{ciudad}/eventos` | 1-medellin.png | Próximos eventos de la ciudad |
| `/{ciudad}/{slug}` (lugar) | 2-perfil-gratis.png y 3-perfil-restaurante.png | "Volver a {Ciudad}", foto cuadrada grande y hasta 2 más, nombre, descripción, estado de apertura ("Abierto hoy hasta las 9 p. m."), horario por día, "Cómo llegar" con el mapa ilustrado y "Abrir en Google Maps", y el botón fijo **"Escribir al lugar"** (el chat llega en N4: abre un aviso "Muy pronto podrás escribirle a este lugar"). Marca **"Ejemplo"** si `isExample`. La carta (`menuEnabled`) **no** se muestra en N1 |
| `/{ciudad}/{slug}` (evento) | Página de evento de Luma (estructura) | Foto cuadrada, título, **fecha y hora bien visibles** (con zona horaria), lugar (enlace al lugar si `place`), organizador (`hostName`), descripción, mapa ilustrado y botón **"Escribir al organizador"** (mismo aviso). Si `ended`: "Este evento ya pasó" |

- **Mapa ilustrado:** componente propio con calles en cuadrícula y un río, al estilo
  de las imágenes. Ubica los puntos proyectando `lat/lng` dentro del recuadro de los
  puntos que muestra. Sin proveedor de mapas ni dependencias.
  - Enlace "Abrir en Google Maps":
    `https://www.google.com/maps/search/?api=1&query={lat},{lng}`.
  - Sin coordenadas, muestra solo la dirección escrita.
- Fechas y horas en español de Colombia: "Sábado 16 de enero, 4 p. m.".
- `notFound()` ante 404 de la API.

### N1.5 Buscadores (SEO)

- Páginas renderizadas en el servidor; nada importante depende de JavaScript del
  cliente.
- **`generateMetadata` en cada página:**
  - títulos como "Restaurantes en Medellín · {Nombre}" o "{Lugar} en {Ciudad} · {Nombre}";
  - descripción de unos 155 caracteres sacada de los datos;
  - URL canónica;
  - Open Graph y Twitter con la primera foto. Si la llave es SVG, no se pone imagen
    para compartir.
- **Datos estructurados JSON-LD** (schema.org):
  - en cada lugar, el tipo de `schemaType`, con `name`, `description`, `image`,
    `address`, `geo` y `openingHoursSpecification`;
  - en cada evento, `Event`, con `startDate`, `endDate`, `location`, `image`,
    `organizer` y `eventStatus`;
  - en las ciudades, `ItemList` de sus lugares;
  - `BreadcrumbList` en lugar, evento y categoría.
  - El JSON se inserta escapando `<` como `\u003c`, para que un texto con
    `</script>` no rompa la página.
- **`app/sitemap.ts`** se arma con `GET /public/sitemap`, más `/` y `/descubrir`.
  **`app/robots.ts`** permite todo **solo** si `APP_ENV=production`; en cualquier otro
  ambiente responde `Disallow: /`, y las páginas llevan `robots: noindex`.
- La URL base sale de `PUBLIC_BASE_URL`, la misma que usa la API.

### N1.6 Datos de ejemplo (dev)

- **Comando:** `make seed` sigue creando los locales del menú y además crea los
  datos de la plataforma, solo si `APP_ENV=development`. Se puede correr varias
  veces sin duplicar nada.
- **Conexión:** `app_api` no puede escribir ciudades ni eventos, así que la parte de
  la plataforma se conecta con `MIGRATIONS_DATABASE_URL`, que es el dueño de las
  tablas. Por eso se niega a correr si `APP_ENV` no es `development`.
- **Ubicación:** Antioquia (DANE `05`) y Medellín (`05001`), las dos publicadas, con
  un resumen escrito de Medellín de 2 o 3 frases. Además, un pueblo **sin publicar**
  (por ejemplo Guatapé, `05321`), para probar que da 404.
- **Lugares**, todos con `is_example = true` y nombres y textos ficticios:
  - **4 restaurantes:** Fonda La Palma, Café El Beneficio y dos más;
  - **3 hoteles:** Hotel Los Balcones y dos más;
  - **3 sitios:** Mirador Las Cometas y dos más.
  - Cada lugar lleva 1 a 3 fotos, horario, dirección ficticia plausible con
    coordenadas dentro de Medellín y un color de la lista.
  - Uno de cada tipo tiene 3 fotos.
- **3 eventos próximos**, por ejemplo "Festival de cometas", con fechas **relativas
  a hoy** (en 5, 12 y 20 días) para que nunca se venzan, y 1 evento terminado.
- **Ilustraciones:** SVG planos al estilo de `docs/diseno/` en
  `frontend/public/images/demo/`. Sin subcarpetas, porque la llave debe cumplir
  `^demo/[a-z0-9][a-z0-9_-]*\.svg$`. Prefijo `pl-`: `pl-medellin.svg`,
  `pl-fonda-la-palma-1.svg`…
  - Se pueden adaptar las ilustraciones de `docs/diseno/codigo/*.html` y crear otras
    nuevas con la misma paleta.
  - Nada de imágenes de terceros.

### N1.7 Pruebas obligatorias

**Backend**
- Ciudad sin publicar → 404.
- Departamento sin ciudades publicadas → 404.
- No aparece en listados ni en su página (404):
  - un lugar en `draft`, `in_review` o `suspended`;
  - un lugar sin fotos;
  - un lugar de una ciudad sin publicar;
  - un lugar de otra ciudad pedido con la ruta equivocada.
- La API nunca entrega más de 3 fotos, aunque haya 5 guardadas o `limits.photos` diga 10.
- Respeta `limits.photos = 1`.
- **Un pueblo nuevo se publica solo con datos:** se insertan la ciudad y un lugar en
  la prueba, sin tocar código, y responde 200.
- Rutas reservadas:
  - una ciudad llamada `panel` o `descubrir` se rechaza;
  - un lugar llamado `eventos` o `hoteles` se rechaza;
  - un evento con la ruta de un lugar se rechaza.
- El evento terminado no se lista, pero su página responde con `ended: true`.
- `openStatus`:
  - abierto, cerrado y cruce de medianoche;
  - día especial cerrado;
  - sin horario → `unknown`.
- El sitemap no incluye nada que no sea visible.

**Frontend**
- Funciones puras con vitest:
  - formato de fechas y horas;
  - texto de apertura;
  - proyección del mapa;
  - construcción del JSON-LD, incluido el escape de `</script>`;
  - títulos y metadatos;
  - `robots` según el ambiente.

**Al cerrar**
- `make test-go`, `make test-web`, `make lint` y `make smoke` completos en verde: el
  menú digital no se rompe.

---

## N2. Crear y editar lugares y eventos

Decisiones del usuario (27-dic-2026):
- `/publicar` tiene cuatro tipos: Restaurante, Hotel, Sitio turístico y **Evento**.
  Cualquier persona puede crear un evento.
- Se publica **sin aprobación**. Un administrador puede ocultar, reactivar o eliminar.
- El panel del dueño se inspira en el de Luma: resumen con la vista previa y un panel
  lateral de edición.
- **Sin proveedor de mapas**: mapa ilustrado y "Abrir en Google Maps" por dirección.
- **Eventos virtuales**: enlace `https://` obligatorio, sin conectarse con ninguna
  plataforma.
- Fotos: **mínimo 1 para publicar, máximo 3**, aplicado en el servidor.

### N2.1 Base de datos (ya aplicada: `db/migrations/00007_platform_editing.sql`)

Léela completa. Resumen:
- `users.is_platform_admin`, `users.is_dev` (personas de prueba).
- `stores.created_by`, `stores.updated_at` (trigger), `stores.deleted_at`,
  `stores.moderation_note`.
- `events.location_kind` (`in_person|virtual`), `events.join_url` (https, obligatorio
  si es virtual y `NULL` si es presencial), `events.deleted_at`,
  `events.moderation_note`, `events.updated_at` (trigger).
- `admin_actions`: registro que solo crece.
- **RLS de eventos:**
  - el dueño (`owner_user_id`) lee y escribe lo suyo con `db.WithPerson`;
  - el administrador, todo, con `db.WithPerson(..., isAdmin=true)`;
  - el público solo lee lo publicado y no eliminado.
- **Lo eliminado (`deleted_at`) nunca es visible en público.** Actualiza las consultas
  públicas de N1 (lugares, eventos, sitemap y discover) para excluirlo.

### N2.2 Identidad (ya hecha por el coordinador)

- **`auth.Person`:** middleware que pone en el contexto `auth.PersonIdentity{UserID,
  Name, IsAdmin}`, sacado de `X-Dev-Person: <uuid>` o de la cookie `dev_person`.
  - Solo acepta personas de prueba (`users.is_dev`) y solo con `PANEL_DEV_MODE`.
  - Si no: 401 `UNAUTHENTICATED` o `NO_PERSON`.
- **`auth.Admin`:** exige `IsAdmin`; si no, 403 `FORBIDDEN`.
- **`auth.PersonFromContext(ctx)`:** la ÚNICA fuente de "quién". Nunca un user_id del
  cuerpo ni de la ruta.
- **`db.WithPerson(ctx, pool, userID, isAdmin, fn)`:** fija `app.user_id` y
  `app.is_admin` para la RLS de eventos.
- **Lugares** (`stores` no tiene RLS): primero comprueba que la persona es miembro con
  rol `owner` en `memberships`. Esa consulta va en `place`. Luego usa `db.WithTenant`
  para fotos, horarios y días especiales.
- **`GET /api/dev/persons`** (solo dev): `{ persons: [{ id, name, isAdmin }] }`.
- **Rutas ya montadas en `cmd/api/routes.go`**, con funciones vacías que cada agente
  implementa:
  - `/api/me/...` → `place.MeRoutes` y `event.MeRoutes`;
  - `/api/admin/...` → `admin.Routes`.
  - Las dos llevan `httpx.SameOrigin`. Las mutaciones solo se aceptan desde el propio
    sitio.

### N2.3 API de lugares de la persona (`/api/me/places`, módulo `place`)

```
PlaceEditable = {
  id, slug, name, type: PlaceType, city: CityRef, color,
  description, address, lat, lng,              // lat/lng: null por ahora (sin mapa)
  status: "draft" | "published" | "suspended",
  moderationNote,                              // motivo si un admin lo ocultó
  photos: [{ id, key, alt, position }],        // ordenadas
  hours: [{ weekday: 1..7, ranges: [{ opens, closes }] }],  // los 7 días
  specialDays: [{ id, day, closed, opens, closes, note }],
  limits: { photos },                          // tope efectivo (≤ 3)
  menuEnabled, publicPath,                     // "/medellin/fonda-la-palma"
  missing: ["photos"],                         // lo que falta para publicar (solo la foto)
  createdAt, updatedAt
}
```

| Ruta | Qué hace |
|---|---|
| `GET /me/places` | `{ places: [{ id, slug, name, type, city, color, status, photo: Photo\|null, publicPath, updatedAt }] }`. Lugares donde la persona es `owner` y que no están eliminados |
| `POST /me/places` `{ name, typeSlug, citySlug, color? }` | Crea un **borrador**: `stores` con `created_by`, `menu_enabled=false` y `is_active=true`, más `memberships(owner)`. El **slug sale del nombre**: minúsculas, sin tildes y con guiones; si choca con otro o con una ruta reservada, se le agrega `-2`, `-3`… **El slug no cambia aunque cambie el nombre**, porque la URL debe ser estable para Google. 201 `PlaceEditable`. Errores 422 `VALIDATION_ERROR` con `details.field`, y ciudad no publicada → 422 `CITY_NOT_AVAILABLE` |
| `GET /me/places/{slug}` | `PlaceEditable`. Si no es suyo o no existe → 404 `PLACE_NOT_FOUND` |
| `PATCH /me/places/{slug}` `{ name?, typeSlug?, color?, description?, address? }` | Valida: nombre 2–80, descripción ≤ 1000, dirección ≤ 200 y color de la lista. Responde `PlaceEditable` |
| `PUT /me/places/{slug}/hours` `{ hours: [...] }` | Reemplaza todo el horario. Máximo 3 franjas por día, sin solapes. "24 horas" = `00:00–23:59` |
| `PUT /me/places/{slug}/special-days` `{ specialDays: [...] }` | Reemplaza todos los días especiales. Máximo 30, solo de hoy en adelante |
| `POST /me/places/{slug}/photos` multipart `file`, `alt?` | Usa la validación de `media.Save` que ya existe (tipo real, tamaño y píxeles). Si ya tiene `limits.photos` fotos → 409 `PHOTO_LIMIT`. Errores de imagen como en el panel: 413 `IMAGE_TOO_LARGE` y 422 `INVALID_IMAGE`. Responde `PlaceEditable` |
| `PATCH /me/places/{slug}/photos/{id}` `{ alt }` | Texto alternativo, ≤ 140 caracteres |
| `PUT /me/places/{slug}/photos/order` `{ ids: [...] }` | Los ids deben ser exactamente las fotos del lugar |
| `DELETE /me/places/{slug}/photos/{id}` | Si está publicado y es la última foto → 409 `LAST_PHOTO` ("Un lugar publicado necesita al menos una foto") |
| `POST /me/places/{slug}/publish` | Exige solo nombre, tipo, ciudad y **al menos 1 foto** (decisión del usuario, 27 dic 2026). Descripción, dirección y horario son **opcionales**: la página pública oculta lo que falte. Más adelante habrá imágenes por defecto, como en Luma. Si falta algo → 422 `NOT_READY` con `details.missing`. Si está suspendido → 409 `SUSPENDED`. Pone `published_at` si es la primera vez |
| `POST /me/places/{slug}/unpublish` | Vuelve a `draft` |

### N2.4 API de eventos de la persona (`/api/me/events`, módulo `event`)

```
EventEditable = {
  id, slug, title, city: CityRef, color, description, hostName,
  startsAt, endsAt, timezone,                  // IANA; por defecto America/Bogota
  locationKind: "in_person" | "virtual",
  venueName, address, joinUrl,                 // joinUrl solo si es virtual
  place: { slug, name } | null,                // lugar opcional, visible y en la misma ciudad
  status, moderationNote, photos: [{ id, key, alt, position }], limits: { photos },
  publicPath, missing: [...], ended, createdAt, updatedAt
}
```

- **Rutas:** las mismas que en lugares, bajo `/me/events`:
  - listar, crear, ver y editar;
  - fotos: subir, texto alternativo, ordenar y borrar;
  - publicar y despublicar.
- **Crear:** `POST /me/events { title, citySlug, startsAt, endsAt, timezone?, locationKind, color? }`
  crea un borrador con `owner_user_id` de la persona. El slug sale del título y es
  estable, con las mismas reglas que en lugares.
- **Editar:** `PATCH` acepta `title`, `color`, `description`, `hostName`, `startsAt`,
  `endsAt`, `timezone`, `locationKind`, `venueName`, `address`, `joinUrl` y `placeSlug`
  (null para quitarlo).
  - `endsAt <= startsAt` → 422 `INVALID_TIME`.
  - Duración máxima: 30 días.
  - Zona horaria inválida → 422 `VALIDATION_ERROR`.
  - Al pasar a `in_person`, el servidor borra `joinUrl`.
  - `joinUrl` debe empezar por `https://`, sin espacios, con 500 caracteres o menos.
    Si no → 422 `INVALID_URL`.
- **Publicar** exige:
  - título;
  - al menos 1 foto;
  - descripción de 20 caracteres o más;
  - que no haya terminado (`ended` → 409 `EVENT_ENDED`);
  - si es presencial, dirección o lugar;
  - si es virtual, `joinUrl`.
- **Fotos de eventos:** llave `events/<eventID>/<uuid>.jpg`.
  - Agrega a `media` una función para guardarlas con la misma validación que `Save`, y
    sirve esas llaves en `GET /api/public/images/...`.
  - Actualiza la regex que acepta llaves, en `media` y en `frontend/lib/images.ts`. Ese
    último lo toca solo `n2-web-editor`.
- **API pública de N1 (cambios):**
  - `EventCard` agrega `locationKind`;
  - `EventDetail` agrega `locationKind` y `joinUrl` (solo si es virtual);
  - un evento virtual tiene `address` vacío y `lat`/`lng` null;
  - la ciudad sigue siendo obligatoria: el evento se lista en esa ciudad.

### N2.5 Administración (`/api/admin`, módulo `admin`)

| Ruta | Qué hace |
|---|---|
| `GET /admin/items?kind=place\|event&status=&q=&deleted=false&limit=&offset=` | Lo más reciente primero, por `updated_at`. Responde `{ items: [{ kind, id, slug, name, city, status, deleted, ownerName, moderationNote, supportsMenu?, menuEnabled?, photo, publicPath, updatedAt, publishedAt }], total }`. `supportsMenu` sale de `place_types.supports_menu` (migración 00008; hoy solo restaurante). `menuEnabled` solo viene si `supportsMenu` es true. Las acciones responden el mismo `Item` |
| `POST /admin/places/{id}/hide` `{ reason }` | Pasa a `suspended` y guarda `moderation_note`. Un motivo vacío da 422 `REASON_REQUIRED` |
| `POST /admin/places/{id}/unhide` | Vuelve a `draft` y borra la nota. El dueño decide cuándo publicar de nuevo |
| `POST /admin/places/{id}/delete` `{ reason }` | Pone `deleted_at` (borrado lógico) y lo saca de todo lo público y de `/me`. **También apaga el menú digital** (`menu_enabled=false`, decisión del usuario): sus QR dejan de atender, porque `resolve_qr` excluye `deleted_at` (migración 00008) |
| `POST /admin/places/{id}/menu` `{ enabled }` | Activa o desactiva el menú digital. Un tipo sin `supports_menu` → 409 `MENU_NOT_SUPPORTED`. Que el QR exija `menu_enabled` llega en N3 |
| `POST /admin/events/{id}/hide`, `/unhide`, `/delete` | Igual que en lugares |
| `GET /admin/actions?limit=` | El registro, lo más nuevo primero |

- Cada acción escribe en `admin_actions`, en la misma transacción.
- Los eventos se tocan con `db.WithPerson(..., isAdmin=true)`.
- Si el objetivo no existe → 404 `NOT_FOUND`.

### N2.6 Pantallas

Tipografía, colores y medidas de `docs/diseno/DISENO.md`. Ningún texto baja de 15 px.

- **Selector de persona de prueba** (solo dev):
  - una barra pequeña arriba en `/publicar`, `/panel/...` y `/admin`, con "Estás como:
    {nombre}" y un menú para cambiar;
  - guarda la cookie `dev_person` (path `/`, `SameSite=Lax`);
  - las llamadas del servidor de Next reenvían `X-Dev-Person` a partir de esa cookie;
  - las del navegador ya la envían solas.
  - Fuera de desarrollo no existe.
- **`/publicar`** (imagen 5):
  - fondo con el color elegido, "Publica tu lugar en {Ciudad}" y el nombre grande
    editable;
  - tipos en botones: Restaurante, Hotel y Sitio turístico, que salen de `placeTypes`, y
    **Evento**;
  - colores, fotos (1 a 3, "Fotos (3 en el plan gratis)") y "Cuéntale a la gente cómo es";
  - **lugar:** horario por día con franjas y la opción "Abierto 24 horas", y dirección
    escrita;
  - **evento:** inicio y fin con fecha, hora y zona horaria, al estilo Luma (Start/End y
    la zona a la derecha); "Presencial" o "Virtual", con dirección o el enlace
    obligatorio; organizador; lugar opcional.
  - Botones "Guardar borrador" y **"Publicar gratis"**.
  - Se crea el borrador en la primera acción que lo necesite (por ejemplo, subir una
    foto), y luego se va guardando.
  - **Vista previa en vivo:** al lado en pantallas anchas; en celular con un botón
    "Vista previa". Usa los componentes públicos de N1.
- **Panel del dueño, estilo Luma** (imagen 6 y la captura de Luma del usuario):
  - `/panel` muestra arriba **"Tus lugares y eventos"** (de `/me`), con tarjetas y su
    estado. Debajo sigue "Mis locales" del menú digital, que **no cambia**;
  - `/panel/lugares/{slug}` y `/panel/eventos/{slug}`: resumen con la tarjeta de vista
    previa a la izquierda, y "Cuándo y dónde" u "Horario y dirección" a la derecha. El
    estado lleva su motivo si fue ocultado;
  - botones "Ver página", "Editar", "Copiar enlace" y "Publicar"/"Despublicar";
  - **"Editar"** abre un **panel lateral** con secciones: Diseño (color), Fotos,
    Descripción, Horario o Fecha, Ubicación y Organizador. Usa los mismos componentes de
    `/publicar`;
  - el bloque de premium de la imagen 6 **no** se construye.
- **`/admin`:**
  - lista con pestañas Lugares y Eventos, filtros de estado y búsqueda, lo más reciente
    primero;
  - cada fila lleva foto, nombre, ciudad, dueño, estado, fecha y "Ver";
  - acciones Ocultar, Reactivar y Eliminar, con un diálogo que pide el motivo. Eliminar
    pide confirmar escribiendo el nombre;
  - interruptor "Menú digital" para restaurantes;
  - pestaña "Registro" con `admin_actions`;
  - si la persona no es admin, muestra "Esta sección es solo para administradores".
- **Página pública del evento (N1) con virtual:**
  - "Evento virtual" en lugar de la dirección y sin mapa;
  - botón "Ir al evento", que abre `joinUrl` con `rel="noopener noreferrer nofollow ugc"`
    y `target="_blank"`, con el dominio visible: "Se abre en meet.google.com";
  - las tarjetas muestran "Virtual".

### N2.7 Pruebas obligatorias

**Backend**
- Fotos:
  - límite en el servidor: publicar con 0 → `NOT_READY`, la cuarta → `PHOTO_LIMIT`;
  - borrar la última de un publicado → `LAST_PHOTO`;
  - archivo que no es imagen → 422.
- Guardar a medias (crear, editar en partes) y volver: los datos siguen ahí.
- Aislamiento entre personas:
  - la persona B no ve ni edita los lugares de A (404);
  - la persona B no ve ni edita los eventos de A (RLS: 404);
  - prueba directa en la base de que `WithPerson` de B no lee ni actualiza el evento de A.
- Slugs:
  - nombres repetidos dan `-2` y `-3`;
  - un nombre reservado ("Eventos") no rompe: recibe sufijo;
  - el slug no cambia al renombrar.
- Eventos:
  - fin antes del inicio → `INVALID_TIME`;
  - virtual sin enlace no se publica; enlace `http://` o `javascript:` → `INVALID_URL`;
  - pasar a presencial borra el enlace.
- Moderación:
  - lo oculto y lo eliminado no aparecen en público ni en el sitemap;
  - un suspendido no se puede volver a publicar;
  - cada acción queda en `admin_actions`.
- Una persona que no es admin → 403 en `/admin`.
- Sin `PANEL_DEV_MODE` → 401 en `/me` y `/admin`.

**Frontend:** vitest para la lógica pura:
- slug de vista previa;
- validación del formulario y `missing`;
- horario y "24 horas";
- fechas con zona;
- dominio del enlace virtual;
- cookie de persona.

**Al cerrar:** `make test-go`, `make test-web`, `make lint` y `make smoke` en verde.

### N2.8 Ajustes tras la revisión de seguridad y la visual

- **Topes por persona** (en `backend/internal/platform/limits`; un solo lugar):
  - 20 lugares y 50 eventos por persona. Cuentan todos los que no fueron eliminados por
    un admin. Al pasarse → 409 `LIMIT_REACHED`, con un mensaje como "Llegaste al máximo
    de 20 lugares. Escríbenos si necesitas más." y `details.limit`;
  - crear: 10 lugares y, aparte, 10 eventos por minuto por persona → 429 `RATE_LIMITED`.
- **Códigos:** crear y subir foto responden 201; los demás cambios, 200.
- **Textos de lugares y eventos** (títulos, nombres, descripción, dirección, sitio,
  organizador, texto alternativo y motivo de admin): se rechazan los caracteres de
  control (excepto el salto de línea en descripciones) y los de formato bidi
  (U+202A–U+202E, U+2066–U+2069, U+200E/U+200F) → 422 `VALIDATION_ERROR` con
  `details.field`. Una sola función compartida en `backend/internal/platform/text`.
- **Moderación en la base:** un trigger (migración 00008) impide que `app_api`, sin
  `app.is_admin`, cambie `deleted_at`, `moderation_note` o entre o salga de `suspended`
  en `events`.
- **Fotos de lo eliminado:** al eliminar un lugar o un evento desde `/admin`, después
  del commit se borran los archivos de sus fotos (`place_photos` / `event_photos`; nunca
  las fotos de productos del menú). Las llaves `stores/…` y `events/…` se sirven con
  `Cache-Control: public, max-age=3600` (ya no `immutable` por un año); `demo/…` sigue
  igual.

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

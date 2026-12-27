// Datos simulados que cumplen contracts.md N1.3, para trabajar las pantallas
// mientras la API pública no existe (PLATFORM_API_MOCK=1, nunca en producción).
// También los usan las pruebas. Todo es ficticio y está marcado como ejemplo.

import { zonedParts } from "./time";
import type {
  ApiResult,
  CityCard,
  DiscoverResponse,
  EventCard,
  EventDetail,
  OpenStatus,
  PageColor,
  PlaceCard,
  PlaceDetail,
  PlaceType,
  RegionResponse,
  RegionsResponse,
  SitemapResponse,
  TimeRange,
  Weekday,
} from "./types";

const TZ = "America/Bogota";
const UPDATED = "2026-12-01T15:00:00Z";

const TYPES: PlaceType[] = [
  { slug: "restaurant", name: "Restaurante", namePlural: "Restaurantes", pathSegment: "restaurantes", schemaType: "Restaurant" },
  { slug: "hotel", name: "Hotel", namePlural: "Hoteles", pathSegment: "hoteles", schemaType: "Hotel" },
  {
    slug: "tourist-site",
    name: "Sitio turístico",
    namePlural: "Sitios turísticos",
    pathSegment: "sitios-turisticos",
    schemaType: "TouristAttraction",
  },
];

const DEPARTMENT = { slug: "antioquia", name: "Antioquia", summary: "Montañas, café y pueblos de colores." };

const MEDELLIN: CityCard & { lat: number; lng: number } = {
  slug: "medellin",
  name: "Medellín",
  summary:
    "La ciudad de la eterna primavera, entre montañas, con metro, cable aéreo y comida típica en cada barrio. " +
    "Aquí encuentras restaurantes, hoteles, sitios para visitar y los eventos de la semana.",
  coverKey: "demo/pl-medellin.svg",
  department: { slug: DEPARTMENT.slug, name: DEPARTMENT.name },
  lat: 6.2442,
  lng: -75.5812,
};

type Seed = {
  slug: string;
  name: string;
  type: string;
  color: PageColor;
  description: string;
  address: string;
  lat: number;
  lng: number;
  photos: string[];
  hours: Partial<Record<Weekday, TimeRange[]>>;
  menuEnabled?: boolean;
};

const every = (ranges: TimeRange[], days: Weekday[] = [1, 2, 3, 4, 5, 6, 7]) =>
  Object.fromEntries(days.map((d) => [d, ranges])) as Partial<Record<Weekday, TimeRange[]>>;

const PLACES: Seed[] = [
  {
    slug: "fonda-la-palma",
    name: "Fonda La Palma",
    type: "restaurant",
    color: "wine",
    description:
      "Comida típica antioqueña en Laureles, hecha en leña y servida hasta que se acabe. Bandeja, sancocho y mazamorra los fines de semana.",
    address: "Calle 39 # 74-20, Laureles",
    lat: 6.2446,
    lng: -75.5903,
    photos: ["Mesa servida con bandeja paisa y jugo de lulo", "Fogón de leña", "Patio con plantas"],
    hours: { ...every([{ opens: "11:30", closes: "21:00" }], [2, 3, 4, 5, 6, 7]) },
    menuEnabled: true,
  },
  {
    slug: "cafe-el-beneficio",
    name: "Café El Beneficio",
    type: "restaurant",
    color: "yellow",
    description: "Café de la región en Manila, tostado en la casa. Pandebono recién salido y mesas en la acera.",
    address: "Carrera 43 # 10-15, Manila",
    lat: 6.2104,
    lng: -75.5714,
    photos: ["Taza de café sobre la barra"],
    hours: { ...every([{ opens: "07:00", closes: "19:00" }], [1, 2, 3, 4, 5, 6]) },
  },
  {
    slug: "areperia-dona-rosa",
    name: "Arepería Doña Rosa",
    type: "restaurant",
    color: "green",
    description: "Arepas de chócolo con quesito y chocolate caliente en Buenos Aires, cerca del tranvía.",
    address: "Calle 49 # 30-12, Buenos Aires",
    lat: 6.239,
    lng: -75.556,
    photos: ["Arepas en la parrilla", "Chocolate caliente"],
    hours: { ...every([{ opens: "06:30", closes: "11:00" }, { opens: "17:00", closes: "22:00" }]) },
  },
  {
    slug: "parrilla-el-fogon",
    name: "Parrilla El Fogón",
    type: "restaurant",
    color: "blue",
    description: "Carnes a la brasa y chorizo santarrosano en Belén. Abre hasta tarde los viernes y sábados.",
    address: "Carrera 76 # 28-40, Belén",
    lat: 6.231,
    lng: -75.602,
    photos: ["Parrilla con carnes"],
    hours: {
      ...every([{ opens: "12:00", closes: "22:00" }], [1, 2, 3, 4, 7]),
      ...every([{ opens: "12:00", closes: "02:00" }], [5, 6]),
    },
  },
  {
    slug: "hotel-los-balcones",
    name: "Hotel Los Balcones",
    type: "hotel",
    color: "sky",
    description: "Casa de dos pisos en El Poblado con balcones llenos de flores, desayuno incluido y terraza.",
    address: "Calle 9 # 37-50, El Poblado",
    lat: 6.2088,
    lng: -75.5675,
    photos: ["Fachada con balcones", "Habitación doble", "Terraza con vista"],
    hours: {},
  },
  {
    slug: "hostal-la-ceiba",
    name: "Hostal La Ceiba",
    type: "hotel",
    color: "green",
    description: "Hostal en una casona de Prado Centro, con patio interior y una ceiba de cien años.",
    address: "Carrera 50A # 59-30, Prado",
    lat: 6.257,
    lng: -75.562,
    photos: ["Patio con la ceiba"],
    hours: {},
  },
  {
    slug: "hotel-jardin-del-rio",
    name: "Hotel Jardín del Río",
    type: "hotel",
    color: "blue",
    description: "Habitaciones tranquilas junto al parque lineal del río, a una cuadra de la ciclorruta.",
    address: "Carrera 48 # 20-10, Ciudad del Río",
    lat: 6.224,
    lng: -75.578,
    photos: ["Habitación con ventana al parque", "Recepción"],
    hours: {},
  },
  {
    slug: "mirador-las-cometas",
    name: "Mirador Las Cometas",
    type: "tourist-site",
    color: "yellow",
    description:
      "Zona verde en la parte alta de la ciudad para elevar cometas, caminar y ver el atardecer. Entrada libre.",
    address: "Vereda El Morro, parte alta",
    lat: 6.28,
    lng: -75.615,
    photos: ["Cometas sobre el mirador", "Vista de la ciudad de noche", "Sendero con árboles"],
    hours: {
      ...every([{ opens: "08:00", closes: "18:00" }], [1, 2, 3, 4, 5]),
      ...every([{ opens: "07:00", closes: "19:00" }], [6, 7]),
    },
  },
  {
    slug: "jardin-de-las-orquideas",
    name: "Jardín de las Orquídeas",
    type: "tourist-site",
    color: "green",
    description: "Jardín con orquídeas, un lago pequeño y caminos de piedra para recorrer en familia.",
    address: "Calle 73 # 51D-14, Sevilla",
    lat: 6.271,
    lng: -75.564,
    photos: ["Orquídeas junto al lago"],
    hours: { ...every([{ opens: "09:00", closes: "17:00" }]) },
  },
  {
    slug: "museo-de-la-montana",
    name: "Museo de la Montaña",
    type: "tourist-site",
    color: "blue",
    description: "Historias de arrieros, trenes y café contadas con objetos, mapas y fotos antiguas.",
    address: "Carrera 52 # 52-43, Centro",
    lat: 6.252,
    lng: -75.568,
    photos: ["Sala con mapas antiguos", "Mula de arriero en madera"],
    hours: { ...every([{ opens: "10:00", closes: "18:00" }], [2, 3, 4, 5, 6, 7]) },
  },
];

type EventSeed = {
  slug: string;
  title: string;
  color: PageColor;
  inDays: number;
  start: string;
  hours: number;
  venueName: string;
  place: string | null;
  hostName: string;
  description: string;
  address: string;
  lat: number | null;
  lng: number | null;
  photos: string[];
};

const EVENTS: EventSeed[] = [
  {
    slug: "festival-de-cometas",
    title: "Festival de cometas",
    color: "blue",
    inDays: 5,
    start: "16:00",
    hours: 3,
    venueName: "Mirador Las Cometas",
    place: "mirador-las-cometas",
    hostName: "Colectivo Vientos del Morro",
    description:
      "Trae tu cometa o arma una en el taller. Habrá concurso de la cometa más grande, música en vivo y puestos de comida.",
    address: "Vereda El Morro, parte alta",
    lat: 6.28,
    lng: -75.615,
    photos: ["Cometas de colores en el cielo", "Taller de cometas"],
  },
  {
    slug: "noche-de-trova",
    title: "Noche de trova",
    color: "wine",
    inDays: 12,
    start: "19:30",
    hours: 3,
    venueName: "Fonda La Palma",
    place: "fonda-la-palma",
    hostName: "Fonda La Palma",
    description: "Duelo de trovadores con los mejores de la región. Entrada libre hasta llenar el patio.",
    address: "Calle 39 # 74-20, Laureles",
    lat: 6.2446,
    lng: -75.5903,
    photos: ["Trovadores con guitarra"],
  },
  {
    slug: "mercado-de-productores",
    title: "Mercado de productores",
    color: "green",
    inDays: 20,
    start: "09:00",
    hours: 5,
    venueName: "Plazoleta del barrio",
    place: null,
    hostName: "Red de huertas urbanas",
    description: "Frutas, verduras, quesos y panes de productores del oriente y de las huertas de la ciudad.",
    address: "Carrera 70 con calle 44",
    lat: 6.2475,
    lng: -75.5895,
    photos: ["Puestos con frutas"],
  },
  {
    slug: "feria-del-libro-barrial",
    title: "Feria del libro barrial",
    color: "sky",
    inDays: -3,
    start: "10:00",
    hours: 8,
    venueName: "Biblioteca del barrio",
    place: null,
    hostName: "Amigos de la biblioteca",
    description: "Intercambio de libros, lecturas en voz alta y talleres para niños.",
    address: "Calle 50 # 40-10",
    lat: null,
    lng: null,
    photos: ["Mesas con libros"],
  },
];

// --- Construcción de las formas del contrato ---

const typeOf = (slug: string) => TYPES.find((t) => t.slug === slug) ?? TYPES[0];
const photosOf = (slug: string, alts: string[]) =>
  alts.slice(0, 3).map((alt, i) => ({ key: `demo/pl-${slug}-${i + 1}.svg`, alt }));
const cityRef = { slug: MEDELLIN.slug, name: MEDELLIN.name };
const cityCard = (): CityCard => ({
  slug: MEDELLIN.slug,
  name: MEDELLIN.name,
  summary: MEDELLIN.summary,
  coverKey: MEDELLIN.coverKey,
  department: MEDELLIN.department,
});

function summaryOf(text: string): string {
  if (text.length <= 160) return text;
  const cut = text.slice(0, 160);
  return cut.slice(0, cut.lastIndexOf(" "));
}

const minutes = (hhmm: string) => Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3, 5));

/** Cálculo sencillo, sin días especiales: solo para la simulación. */
function openStatusOf(seed: Seed, now: Date): OpenStatus {
  const all = Object.values(seed.hours);
  if (all.length === 0) return { state: "unknown", closesAt: null, opensAt: null };
  const p = zonedParts(now, TZ);
  const nowMin = p.hour * 60 + p.minute;
  const yesterday = (((p.weekday + 5) % 7) + 1) as Weekday;
  for (const r of seed.hours[yesterday] ?? []) {
    if (minutes(r.closes) < minutes(r.opens) && nowMin < minutes(r.closes)) {
      return { state: "open", closesAt: r.closes, opensAt: null };
    }
  }
  for (const r of seed.hours[p.weekday] ?? []) {
    const crosses = minutes(r.closes) < minutes(r.opens);
    if (nowMin >= minutes(r.opens) && (crosses || nowMin < minutes(r.closes))) {
      return { state: "open", closesAt: r.closes, opensAt: null };
    }
  }
  for (let i = 0; i < 8; i++) {
    const day = (((p.weekday - 1 + i) % 7) + 1) as Weekday;
    const next = (seed.hours[day] ?? []).find((r) => i > 0 || minutes(r.opens) > nowMin);
    if (next) return { state: "closed", closesAt: null, opensAt: { weekday: day, time: next.opens } };
  }
  return { state: "closed", closesAt: null, opensAt: null };
}

function placeCard(seed: Seed, now: Date): PlaceCard {
  const photos = photosOf(seed.slug, seed.photos);
  return {
    slug: seed.slug,
    name: seed.name,
    type: typeOf(seed.type),
    summary: summaryOf(seed.description),
    color: seed.color,
    photo: photos[0],
    address: seed.address,
    lat: seed.lat,
    lng: seed.lng,
    isExample: true,
    openStatus: openStatusOf(seed, now),
    city: cityRef,
  };
}

function placeDetail(seed: Seed, now: Date): PlaceDetail {
  return {
    ...placeCard(seed, now),
    description: seed.description,
    photos: photosOf(seed.slug, seed.photos),
    hours: ([1, 2, 3, 4, 5, 6, 7] as Weekday[]).map((weekday) => ({ weekday, ranges: seed.hours[weekday] ?? [] })),
    specialDays: [],
    timezone: TZ,
    menuEnabled: seed.menuEnabled ?? false,
    updatedAt: UPDATED,
  };
}

/** Fecha y hora local de Medellín (UTC-5, sin horario de verano) relativa a hoy. */
function relativeDate(now: Date, inDays: number, hhmm: string): Date {
  const p = zonedParts(now, TZ);
  return new Date(Date.UTC(p.year, p.month - 1, p.day + inDays, Number(hhmm.slice(0, 2)) + 5, Number(hhmm.slice(3, 5))));
}

function eventDetail(seed: EventSeed, now: Date): EventDetail {
  const start = relativeDate(now, seed.inDays, seed.start);
  const end = new Date(start.getTime() + seed.hours * 3_600_000);
  const photos = photosOf(seed.slug, seed.photos);
  const place = seed.place ? PLACES.find((p) => p.slug === seed.place) : undefined;
  return {
    slug: seed.slug,
    title: seed.title,
    startsAt: start.toISOString(),
    endsAt: end.toISOString(),
    timezone: TZ,
    venueName: seed.venueName,
    color: seed.color,
    photo: photos[0],
    isExample: true,
    city: cityRef,
    description: seed.description,
    hostName: seed.hostName,
    photos,
    address: seed.address,
    lat: seed.lat,
    lng: seed.lng,
    place: place ? { slug: place.slug, name: place.name } : null,
    ended: end.getTime() <= now.getTime(),
    updatedAt: UPDATED,
  };
}

function eventCard(seed: EventSeed, now: Date): EventCard {
  const d = eventDetail(seed, now);
  return {
    slug: d.slug,
    title: d.title,
    startsAt: d.startsAt,
    endsAt: d.endsAt,
    timezone: d.timezone,
    venueName: d.venueName,
    color: d.color,
    photo: d.photo,
    isExample: d.isExample,
    city: d.city,
  };
}

const upcoming = (now: Date) =>
  EVENTS.map((e) => eventDetail(e, now))
    .filter((e) => !e.ended)
    .sort((a, b) => a.startsAt.localeCompare(b.startsAt))
    .map((e) => eventCard(EVENTS.find((s) => s.slug === e.slug)!, now));

const clampLimit = (v: string | null, def: number, max: number) => {
  const n = Number(v ?? def);
  return Number.isInteger(n) && n >= 1 ? Math.min(n, max) : def;
};

const NOT_FOUND = { kind: "not_found" } as const;
const ok = <T>(data: T): ApiResult<T> => ({ kind: "ok", data });

/** Responde una ruta de la API pública como lo haría el backend. */
export function mockResponse(pathWithQuery: string, now: Date): ApiResult<unknown> {
  const url = new URL(pathWithQuery, "http://mock");
  const parts = url.pathname.split("/").filter(Boolean); // ["public", ...]
  if (parts[0] !== "public") return NOT_FOUND;
  const [, root, a, b, c] = parts;
  const q = url.searchParams;

  if (root === "regions" && !a) {
    const data: RegionsResponse = {
      cities: [cityCard()],
      departments: [{ slug: DEPARTMENT.slug, name: DEPARTMENT.name, cityCount: 1 }],
    };
    return ok(data);
  }

  if (root === "regions" && a) {
    if (a === MEDELLIN.slug) {
      const data: RegionResponse = {
        kind: "city",
        city: MEDELLIN,
        placeTypes: TYPES.map((t) => ({ ...t, count: PLACES.filter((p) => p.type === t.slug).length })),
        eventCount: upcoming(now).length,
      };
      return ok(data);
    }
    if (a === DEPARTMENT.slug) {
      return ok<RegionResponse>({ kind: "department", department: DEPARTMENT, cities: [cityCard()] });
    }
    return NOT_FOUND;
  }

  if (root === "cities") {
    if (a !== MEDELLIN.slug) return NOT_FOUND;
    const limit = clampLimit(q.get("limit"), 24, 48);
    const offset = Math.max(0, Number(q.get("offset") ?? 0) || 0);

    if (b === "places") {
      const segment = q.get("type");
      const type = segment ? TYPES.find((t) => t.pathSegment === segment) : undefined;
      if (segment && !type) return NOT_FOUND;
      const all = PLACES.filter((p) => !type || p.type === type.slug).map((p) => placeCard(p, now));
      return ok({ places: all.slice(offset, offset + limit), total: all.length });
    }
    if (b === "events") {
      const all = upcoming(now);
      return ok({ events: all.slice(offset, offset + limit), total: all.length });
    }
    if (b === "pages" && c) {
      const place = PLACES.find((p) => p.slug === c);
      if (place) return ok({ kind: "place", place: placeDetail(place, now) });
      const event = EVENTS.find((e) => e.slug === c);
      if (event) return ok({ kind: "event", event: eventDetail(event, now) });
    }
    return NOT_FOUND;
  }

  if (root === "discover") {
    const limit = clampLimit(q.get("limit"), 8, 24);
    const data: DiscoverResponse = {
      cities: [cityCard()],
      events: upcoming(now).slice(0, limit),
      placeGroups: TYPES.map((type) => ({
        type,
        places: PLACES.filter((p) => p.type === type.slug)
          .slice(0, limit)
          .map((p) => placeCard(p, now)),
      })).filter((g) => g.places.length > 0),
    };
    return ok(data);
  }

  if (root === "sitemap") {
    const city = `/${MEDELLIN.slug}`;
    const data: SitemapResponse = {
      entries: [
        { path: `/${DEPARTMENT.slug}`, updatedAt: UPDATED },
        { path: city, updatedAt: UPDATED },
        ...TYPES.map((t) => ({ path: `${city}/${t.pathSegment}`, updatedAt: UPDATED })),
        { path: `${city}/eventos`, updatedAt: UPDATED },
        ...PLACES.map((p) => ({ path: `${city}/${p.slug}`, updatedAt: UPDATED })),
        ...upcoming(now).map((e) => ({ path: `${city}/${e.slug}`, updatedAt: UPDATED })),
      ],
    };
    return ok(data);
  }

  return NOT_FOUND;
}

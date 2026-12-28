// Formas JSON de la API pública de la plataforma (contracts.md, N1.3).
// Las imágenes son llaves (`stores/…jpg`, `demo/….svg`): la URL sale de lib/images.ts.

export type PageColor = "green" | "wine" | "blue" | "yellow" | "sky";

export type PlaceType = {
  slug: string;
  name: string;
  namePlural: string;
  pathSegment: string;
  schemaType: string;
};

export type Photo = { key: string; alt: string };

export type CityRef = { slug: string; name: string };

export type Weekday = 1 | 2 | 3 | 4 | 5 | 6 | 7;

export type OpenStatus = {
  state: "open" | "closed" | "unknown";
  /** "HH:MM", si está abierto. */
  closesAt: string | null;
  /** Próxima apertura, si está cerrado. */
  opensAt: { weekday: Weekday; time: string } | null;
};

export type PlaceCard = {
  slug: string;
  name: string;
  type: PlaceType;
  summary: string;
  color: PageColor;
  photo: Photo;
  address: string;
  lat: number | null;
  lng: number | null;
  isExample: boolean;
  openStatus: OpenStatus;
  city: CityRef;
};

/** Presencial o virtual (N2.4). */
export type LocationKind = "in_person" | "virtual";

export type EventCard = {
  slug: string;
  title: string;
  startsAt: string;
  endsAt: string;
  timezone: string;
  venueName: string;
  color: PageColor;
  photo: Photo;
  isExample: boolean;
  city: CityRef;
  /** N2.4. Si falta (API anterior a N2), es presencial. */
  locationKind?: LocationKind;
};

export type CityCard = {
  slug: string;
  name: string;
  summary: string;
  coverKey: string | null;
  department: { slug: string; name: string };
};

export type TimeRange = { opens: string; closes: string };

export type PlaceDetail = PlaceCard & {
  description: string;
  photos: Photo[];
  hours: { weekday: Weekday; ranges: TimeRange[] }[];
  specialDays: {
    day: string;
    closed: boolean;
    opens: string | null;
    closes: string | null;
    note: string;
  }[];
  timezone: string;
  menuEnabled: boolean;
  updatedAt: string;
};

export type EventDetail = EventCard & {
  description: string;
  hostName: string;
  photos: Photo[];
  address: string;
  lat: number | null;
  lng: number | null;
  place: { slug: string; name: string } | null;
  ended: boolean;
  updatedAt: string;
  /** N2.4: enlace https del evento virtual; ausente o null si es presencial. */
  joinUrl?: string | null;
};

// --- Respuestas por ruta ---

export type RegionsResponse = {
  cities: CityCard[];
  departments: { slug: string; name: string; cityCount: number }[];
};

export type CityRegion = {
  kind: "city";
  city: CityCard & { lat: number | null; lng: number | null };
  placeTypes: (PlaceType & { count: number })[];
  eventCount: number;
};

export type DepartmentRegion = {
  kind: "department";
  department: { slug: string; name: string; summary: string };
  cities: CityCard[];
};

export type RegionResponse = CityRegion | DepartmentRegion;

export type PlacesResponse = { places: PlaceCard[]; total: number };

export type EventsResponse = { events: EventCard[]; total: number };

export type PageResponse = { kind: "place"; place: PlaceDetail } | { kind: "event"; event: EventDetail };

export type DiscoverResponse = {
  cities: CityCard[];
  events: EventCard[];
  placeGroups: { type: PlaceType; places: PlaceCard[] }[];
};

export type SitemapResponse = { entries: { path: string; updatedAt: string }[] };

export type ApiResult<T> = { kind: "ok"; data: T } | { kind: "not_found" };

// --- Eventos virtuales (N2.4 y N2.6) ---

export function isVirtualEvent(event: Pick<EventCard, "locationKind">): boolean {
  return event.locationKind === "virtual";
}

/** El tope de la API para joinUrl (N2.4). */
const MAX_JOIN_URL = 500;

/**
 * Enlace "Ir al evento" de un evento virtual y el dominio que se muestra
 * ("Se abre en meet.google.com"). Solo `https://`, sin espacios, sin usuario
 * ni contraseña y con un dominio de verdad; cualquier otra cosa (http,
 * javascript:, texto suelto) da null y no se pinta el botón. El dominio es el
 * real del enlace (en punycode si trae letras de otros alfabetos), para que
 * nadie disfrace a dónde lleva.
 */
export function virtualJoinLink(raw: string | null | undefined): { href: string; host: string } | null {
  if (typeof raw !== "string") return null;
  const value = raw.trim();
  if (value.length === 0 || value.length > MAX_JOIN_URL || /\s/.test(value)) return null;
  if (!value.toLowerCase().startsWith("https://")) return null;
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return null;
  }
  if (url.protocol !== "https:" || url.username || url.password || !url.hostname) return null;
  const host = url.hostname.replace(/\.$/, "").replace(/^www\./, "");
  if (!host.includes(".")) return null;
  return { href: url.href, host };
}

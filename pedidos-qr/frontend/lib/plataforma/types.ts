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

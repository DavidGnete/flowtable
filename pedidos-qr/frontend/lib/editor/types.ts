// Formas JSON de la API de la persona (contracts.md N2.3 y N2.4): lo que cada
// quien crea y edita en /publicar y en el panel del dueño.

import type { CityRef, PageColor, Photo, PlaceType, TimeRange, Weekday } from "@/lib/plataforma/types";

/** Estados que ve el dueño. `in_review` existe en la base, pero N2 publica sin aprobación. */
export type EditableStatus = "draft" | "in_review" | "published" | "suspended";

export type EditablePhoto = { id: string; key: string; alt: string; position: number };

export type DayHours = { weekday: Weekday; ranges: TimeRange[] };

export type SpecialDay = {
  id: string;
  day: string;
  closed: boolean;
  opens: string | null;
  closes: string | null;
  note: string;
};

export type PlaceMissing = "photos" | "description" | "address" | "hours";

export type PlaceEditable = {
  id: string;
  slug: string;
  name: string;
  type: PlaceType;
  city: CityRef;
  color: PageColor;
  description: string;
  address: string;
  lat: number | null;
  lng: number | null;
  status: EditableStatus;
  moderationNote: string;
  photos: EditablePhoto[];
  hours: DayHours[];
  specialDays: SpecialDay[];
  limits: { photos: number };
  menuEnabled: boolean;
  publicPath: string;
  missing: string[];
  createdAt: string;
  updatedAt: string;
};

export type LocationKind = "in_person" | "virtual";

export type EventEditable = {
  id: string;
  slug: string;
  title: string;
  city: CityRef;
  color: PageColor;
  description: string;
  hostName: string;
  startsAt: string;
  endsAt: string;
  timezone: string;
  locationKind: LocationKind;
  venueName: string;
  address: string;
  joinUrl: string | null;
  place: { slug: string; name: string } | null;
  status: EditableStatus;
  moderationNote: string;
  photos: EditablePhoto[];
  limits: { photos: number };
  publicPath: string;
  missing: string[];
  ended: boolean;
  createdAt: string;
  updatedAt: string;
};

/** Fila de `GET /me/places`. */
export type MyPlace = {
  id: string;
  slug: string;
  name: string;
  type: PlaceType;
  city: CityRef;
  color: PageColor;
  status: EditableStatus;
  photo: Photo | null;
  publicPath: string;
  updatedAt: string;
};

/**
 * Fila de `GET /me/events`. El contrato dice "lo mismo que en lugares": se
 * aceptan además los datos de fecha si la API los manda.
 */
export type MyEvent = {
  id: string;
  slug: string;
  title: string;
  city: CityRef;
  color: PageColor;
  status: EditableStatus;
  photo: Photo | null;
  publicPath: string;
  updatedAt: string;
  startsAt?: string;
  endsAt?: string;
  timezone?: string;
  locationKind?: LocationKind;
  ended?: boolean;
};

export type PlacePatch = Partial<{
  name: string;
  typeSlug: string;
  color: PageColor;
  description: string;
  address: string;
}>;

export type EventPatch = Partial<{
  title: string;
  color: PageColor;
  description: string;
  hostName: string;
  startsAt: string;
  endsAt: string;
  timezone: string;
  locationKind: LocationKind;
  venueName: string;
  address: string;
  joinUrl: string;
  placeSlug: string | null;
}>;

/** Lo que se edita: un lugar o un evento. */
export type EditableKind = "place" | "event";

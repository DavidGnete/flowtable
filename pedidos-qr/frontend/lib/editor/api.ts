// Cliente HTTP de /api/me (contracts.md N2.3 y N2.4). Corre en el navegador:
// Next reenvía /api/* a la API en Go y la cookie `dev_person` (persona de
// prueba) viaja sola. Nunca se manda un user_id: el servidor sabe quién es.

import { ApiError, parseApiError } from "@/lib/panel/errors";
import type { CityRegion, PlacesResponse, RegionsResponse } from "@/lib/plataforma/types";

import type {
  DayHours,
  EditableKind,
  EventEditable,
  EventPatch,
  LocationKind,
  MyEvent,
  MyPlace,
  PlaceEditable,
  PlacePatch,
  SpecialDay,
} from "./types";

type Options = { method?: string; body?: unknown; form?: FormData };

async function request<T>(path: string, opts: Options = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  let body: BodyInit | undefined;
  if (opts.form) body = opts.form;
  else if (opts.body !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(opts.body);
  }
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      method: opts.method ?? "GET",
      headers,
      body,
      cache: "no-store",
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "NETWORK", "No hay conexión con el servidor. Revisa tu internet e intenta de nuevo.");
  }
  if (!res.ok) {
    const data: unknown = await res.json().catch(() => null);
    throw parseApiError(res.status, data);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const enc = encodeURIComponent;
const base = (kind: EditableKind) => (kind === "place" ? "/me/places" : "/me/events");

// --- Listas ---

export const listMyPlaces = () => request<{ places: MyPlace[] }>("/me/places").then((r) => r.places ?? []);
export const listMyEvents = () => request<{ events: MyEvent[] }>("/me/events").then((r) => r.events ?? []);

// --- Lugares ---

export const createPlace = (input: { name: string; typeSlug: string; citySlug: string; color?: string }) =>
  request<PlaceEditable>("/me/places", { method: "POST", body: input });
export const getPlace = (slug: string) => request<PlaceEditable>(`/me/places/${enc(slug)}`);
export const patchPlace = (slug: string, patch: PlacePatch) =>
  request<PlaceEditable>(`/me/places/${enc(slug)}`, { method: "PATCH", body: patch });
export const putHours = (slug: string, hours: DayHours[]) =>
  request<PlaceEditable>(`/me/places/${enc(slug)}/hours`, { method: "PUT", body: { hours } });
export const putSpecialDays = (slug: string, specialDays: Omit<SpecialDay, "id">[]) =>
  request<PlaceEditable>(`/me/places/${enc(slug)}/special-days`, { method: "PUT", body: { specialDays } });

// --- Eventos ---

export const createEvent = (input: {
  title: string;
  citySlug: string;
  startsAt: string;
  endsAt: string;
  timezone?: string;
  locationKind: LocationKind;
  color?: string;
}) => request<EventEditable>("/me/events", { method: "POST", body: input });
export const getEvent = (slug: string) => request<EventEditable>(`/me/events/${enc(slug)}`);
export const patchEvent = (slug: string, patch: EventPatch) =>
  request<EventEditable>(`/me/events/${enc(slug)}`, { method: "PATCH", body: patch });

// --- Fotos, publicar y despublicar (iguales en lugares y eventos) ---

type Editable<K extends EditableKind> = K extends "place" ? PlaceEditable : EventEditable;

export function uploadPhoto<K extends EditableKind>(kind: K, slug: string, file: File, alt = "") {
  const form = new FormData();
  form.append("file", file);
  if (alt) form.append("alt", alt);
  return request<Editable<K>>(`${base(kind)}/${enc(slug)}/photos`, { method: "POST", form });
}

export const setPhotoAlt = <K extends EditableKind>(kind: K, slug: string, id: string, alt: string) =>
  request<Editable<K>>(`${base(kind)}/${enc(slug)}/photos/${enc(id)}`, { method: "PATCH", body: { alt } });

export const orderPhotos = <K extends EditableKind>(kind: K, slug: string, ids: string[]) =>
  request<Editable<K>>(`${base(kind)}/${enc(slug)}/photos/order`, { method: "PUT", body: { ids } });

export const deletePhoto = <K extends EditableKind>(kind: K, slug: string, id: string) =>
  request<Editable<K> | undefined>(`${base(kind)}/${enc(slug)}/photos/${enc(id)}`, { method: "DELETE" });

export const publish = <K extends EditableKind>(kind: K, slug: string) =>
  request<Editable<K>>(`${base(kind)}/${enc(slug)}/publish`, { method: "POST" });

export const unpublish = <K extends EditableKind>(kind: K, slug: string) =>
  request<Editable<K>>(`${base(kind)}/${enc(slug)}/unpublish`, { method: "POST" });

// --- Datos públicos que necesita el editor ---

export const getPublicRegions = () => request<RegionsResponse>("/public/regions");
export const getPublicCity = (slug: string) =>
  request<CityRegion | { kind: "department" }>(`/public/regions/${enc(slug)}`).then((r) =>
    r.kind === "city" ? (r as CityRegion) : null,
  );
/** Lugares visibles de la ciudad, para elegir dónde es el evento. */
export const getCityPlaces = (city: string) =>
  request<PlacesResponse>(`/public/cities/${enc(city)}/places?limit=48`).then((r) => r.places ?? []);

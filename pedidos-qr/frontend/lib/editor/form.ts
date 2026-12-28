// Estado y reglas del formulario de lugares y eventos (contracts.md N2.3 y
// N2.4). Las mismas reglas valen en /publicar y en el panel lateral "Editar".
// El servidor vuelve a validar todo: esto solo avisa antes y arma lo que se envía.

import type { PageColor } from "@/lib/plataforma/types";

import {
  DEFAULT_TIMEZONE,
  defaultEventTimes,
  eventTimeError,
  hasEnded,
  isoToWall,
  wallToISO,
  type WallTime,
} from "./datetime";
import { emptyWeek, fromApiHours, hasAnyHours, hoursErrors, type DayDraft } from "./hours";
import type { EventEditable, EventPatch, LocationKind, PlaceEditable, PlacePatch } from "./types";
import { joinUrlError } from "./virtual";

export const LIMITS = {
  name: { min: 2, max: 80 },
  title: { min: 2, max: 120 },
  placeDescription: 1000,
  eventDescription: 2000,
  address: 200,
  hostName: 80,
  venueName: 120,
  alt: 140,
  /** Descripción mínima para publicar. */
  descriptionToPublish: 20,
} as const;

/** Fotos del plan gratis; el tope real lo manda la API en `limits.photos`. */
export const DEFAULT_PHOTO_LIMIT = 3;

// --- Lugar ---

export type PlaceForm = {
  name: string;
  typeSlug: string;
  color: PageColor;
  description: string;
  address: string;
  hours: DayDraft[];
};

export function newPlaceForm(typeSlug: string, color: PageColor = "green"): PlaceForm {
  return { name: "", typeSlug, color, description: "", address: "", hours: emptyWeek() };
}

export function placeFormFrom(p: PlaceEditable): PlaceForm {
  return {
    name: p.name,
    typeSlug: p.type.slug,
    color: p.color,
    description: p.description,
    address: p.address,
    hours: fromApiHours(p.hours),
  };
}

export type FieldErrors = Partial<Record<string, string>>;

const len = (s: string) => s.trim().length;

export function placeErrors(f: PlaceForm): FieldErrors {
  const e: FieldErrors = {};
  if (len(f.name) < LIMITS.name.min) e.name = "Escribe el nombre (al menos 2 letras).";
  else if (len(f.name) > LIMITS.name.max) e.name = `El nombre puede tener hasta ${LIMITS.name.max} caracteres.`;
  if (!f.typeSlug) e.type = "Elige qué tipo de lugar es.";
  if (f.description.length > LIMITS.placeDescription)
    e.description = `La descripción puede tener hasta ${LIMITS.placeDescription} caracteres.`;
  if (f.address.length > LIMITS.address) e.address = `La dirección puede tener hasta ${LIMITS.address} caracteres.`;
  if (hoursErrors(f.hours).size > 0) e.hours = "Revisa el horario: hay días con horas que no cuadran.";
  return e;
}

/**
 * Lo que falta para publicar un lugar, con las mismas llaves que `missing` de
 * la API. Solo nombre, tipo, ciudad y al menos 1 foto son obligatorios (el
 * nombre y el tipo ya los pide el formulario), así que solo puede faltar "photos".
 */
export function placeMissing(_f: PlaceForm, photoCount: number): string[] {
  return photoCount < 1 ? ["photos"] : [];
}

/** Sugerencias que no bloquean: ayudan a que encuentren el lugar. */
export function placeSuggestions(f: PlaceForm): string[] {
  const out: string[] = [];
  if (len(f.description) < LIMITS.descriptionToPublish) out.push("Una descripción ayuda a que te encuentren.");
  if (!len(f.address)) out.push("Con la dirección, la gente sabe cómo llegar.");
  if (!hasAnyHours(f.hours)) out.push("Con el horario, la gente sabe cuándo ir.");
  return out;
}

/** Solo los campos que cambiaron respecto a lo guardado. */
export function placePatch(saved: PlaceForm, f: PlaceForm): PlacePatch {
  const p: PlacePatch = {};
  if (f.name.trim() !== saved.name.trim()) p.name = f.name.trim();
  if (f.typeSlug !== saved.typeSlug) p.typeSlug = f.typeSlug;
  if (f.color !== saved.color) p.color = f.color;
  if (f.description.trim() !== saved.description.trim()) p.description = f.description.trim();
  if (f.address.trim() !== saved.address.trim()) p.address = f.address.trim();
  return p;
}

// --- Evento ---

export type EventForm = {
  title: string;
  color: PageColor;
  description: string;
  hostName: string;
  start: WallTime;
  end: WallTime;
  timezone: string;
  locationKind: LocationKind;
  venueName: string;
  address: string;
  /** Solo existe para los eventos virtuales; en presencial no se muestra ni se envía. */
  joinUrl: string;
  placeSlug: string | null;
};

export function newEventForm(now: Date, color: PageColor = "green", tz = DEFAULT_TIMEZONE): EventForm {
  const { start, end } = defaultEventTimes(now, tz);
  return {
    title: "",
    color,
    description: "",
    hostName: "",
    start,
    end,
    timezone: tz,
    locationKind: "in_person",
    venueName: "",
    address: "",
    joinUrl: "",
    placeSlug: null,
  };
}

export function eventFormFrom(e: EventEditable): EventForm {
  const tz = e.timezone || DEFAULT_TIMEZONE;
  return {
    title: e.title,
    color: e.color,
    description: e.description,
    hostName: e.hostName,
    start: isoToWall(e.startsAt, tz),
    end: isoToWall(e.endsAt, tz),
    timezone: tz,
    locationKind: e.locationKind,
    venueName: e.venueName,
    address: e.address,
    joinUrl: e.locationKind === "virtual" ? (e.joinUrl ?? "") : "",
    placeSlug: e.place?.slug ?? null,
  };
}

/** Cambia entre presencial y virtual. Al pasar a presencial, el enlace desaparece. */
export function setLocationKind(f: EventForm, kind: LocationKind): EventForm {
  if (kind === "in_person") return { ...f, locationKind: kind, joinUrl: "" };
  return { ...f, locationKind: kind };
}

export function eventErrors(f: EventForm, opts: { requireJoinUrl?: boolean } = {}): FieldErrors {
  const e: FieldErrors = {};
  if (len(f.title) < LIMITS.title.min) e.title = "Escribe el nombre del evento (al menos 2 letras).";
  else if (len(f.title) > LIMITS.title.max) e.title = `El nombre puede tener hasta ${LIMITS.title.max} caracteres.`;
  if (f.description.length > LIMITS.eventDescription)
    e.description = `La descripción puede tener hasta ${LIMITS.eventDescription} caracteres.`;
  if (f.hostName.length > LIMITS.hostName) e.hostName = `Hasta ${LIMITS.hostName} caracteres.`;
  const time = eventTimeError(f.start, f.end, f.timezone);
  if (time) e.time = time;
  if (f.locationKind === "in_person") {
    if (f.address.length > LIMITS.address) e.address = `La dirección puede tener hasta ${LIMITS.address} caracteres.`;
    if (f.venueName.length > LIMITS.venueName) e.venueName = `Hasta ${LIMITS.venueName} caracteres.`;
  } else {
    // Un enlace escrito siempre se valida; vacío solo es error al publicar.
    const err = joinUrlError(f.joinUrl);
    if (err && (opts.requireJoinUrl || f.joinUrl.trim())) e.joinUrl = err;
  }
  return e;
}

/**
 * Lo que falta para publicar un evento: título, foto, descripción, y según
 * dónde es, dirección o lugar (presencial) o el enlace (virtual). "ended" si
 * ya terminó.
 */
export function eventMissing(f: EventForm, photoCount: number, now: Date): string[] {
  const out: string[] = [];
  if (len(f.title) < LIMITS.title.min) out.push("title");
  if (photoCount < 1) out.push("photos");
  if (len(f.description) < LIMITS.descriptionToPublish) out.push("description");
  if (f.locationKind === "in_person") {
    if (!len(f.address) && !f.placeSlug) out.push("address");
  } else if (joinUrlError(f.joinUrl)) {
    out.push("joinUrl");
  }
  if (hasEnded(f.end, f.timezone, now)) out.push("ended");
  return out;
}

/**
 * Lo que se envía en PATCH, solo lo que cambió.
 * - Presencial: nunca lleva `joinUrl` (el servidor lo borra al pasar a presencial).
 * - Virtual: `locationKind` y `joinUrl` viajan juntos y solo con un enlace
 *   válido; mientras tanto el evento sigue guardado como estaba (la base exige
 *   el enlace en todo evento virtual). La dirección y el lugar se vacían.
 */
export function eventPatch(saved: EventForm, f: EventForm): EventPatch {
  const p: EventPatch = {};
  if (f.title.trim() !== saved.title.trim()) p.title = f.title.trim();
  if (f.color !== saved.color) p.color = f.color;
  if (f.description.trim() !== saved.description.trim()) p.description = f.description.trim();
  if (f.hostName.trim() !== saved.hostName.trim()) p.hostName = f.hostName.trim();

  const timeChanged =
    f.timezone !== saved.timezone ||
    f.start.date !== saved.start.date ||
    f.start.time !== saved.start.time ||
    f.end.date !== saved.end.date ||
    f.end.time !== saved.end.time;
  if (timeChanged && !eventTimeError(f.start, f.end, f.timezone)) {
    p.startsAt = wallToISO(f.start, f.timezone)!;
    p.endsAt = wallToISO(f.end, f.timezone)!;
    p.timezone = f.timezone;
  }

  if (f.locationKind === "in_person") {
    if (saved.locationKind !== "in_person") p.locationKind = "in_person";
    if (f.venueName.trim() !== saved.venueName.trim()) p.venueName = f.venueName.trim();
    if (f.address.trim() !== saved.address.trim()) p.address = f.address.trim();
    if (f.placeSlug !== saved.placeSlug) p.placeSlug = f.placeSlug;
  } else if (!joinUrlError(f.joinUrl)) {
    const url = f.joinUrl.trim();
    if (saved.locationKind !== "virtual" || url !== saved.joinUrl.trim()) {
      p.locationKind = "virtual";
      p.joinUrl = url;
    }
    if (saved.address.trim()) p.address = "";
    if (saved.venueName.trim()) p.venueName = "";
    if (saved.placeSlug) p.placeSlug = null;
  }
  return p;
}

/** Instantes ISO de inicio y fin para crear el evento (null si no son válidos). */
export function eventTimesISO(f: EventForm): { startsAt: string; endsAt: string } | null {
  if (eventTimeError(f.start, f.end, f.timezone)) return null;
  return { startsAt: wallToISO(f.start, f.timezone)!, endsAt: wallToISO(f.end, f.timezone)! };
}

export const isEmptyPatch = (p: object) => Object.keys(p).length === 0;

// --- Textos de lo que falta ---

const MISSING_TEXT: Record<string, string> = {
  photos: "Sube al menos una foto",
  description: `Cuéntale a la gente cómo es (${LIMITS.descriptionToPublish} caracteres o más)`,
  address: "Escribe la dirección",
  hours: "Agrega el horario",
  title: "Escribe el nombre del evento",
  name: "Escribe el nombre",
  type: "Elige el tipo",
  joinUrl: "Pega el enlace del evento virtual",
  location: "Escribe la dirección o elige el lugar",
  ended: "Cambia la fecha: el evento ya terminó",
};

/** Texto de lo que falta. La descripción usa la misma frase que su campo, según el tipo. */
export function missingText(key: string, kind: "place" | "event" = "place"): string {
  if (key === "description" && kind === "event") {
    return `Cuéntale a la gente de qué se trata (${LIMITS.descriptionToPublish} caracteres o más)`;
  }
  if (key === "address" && kind === "event") return MISSING_TEXT.location;
  return MISSING_TEXT[key] ?? "Completa los datos que faltan";
}

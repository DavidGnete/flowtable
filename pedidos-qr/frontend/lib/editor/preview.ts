// Del formulario a las formas públicas de N1 (PlaceDetail y EventDetail), para
// que la vista previa use los mismos componentes y textos que la página real.

import type { CityRef, EventDetail, Photo, PlaceDetail, PlaceType } from "@/lib/plataforma/types";

import { DEFAULT_TIMEZONE, wallToISO } from "./datetime";
import { toApiHours } from "./hours";
import type { EventForm, PlaceForm } from "./form";
import { previewSlug } from "./slug";
import type { EditablePhoto, EditableStatus } from "./types";

const toPhotos = (photos: EditablePhoto[]): Photo[] =>
  [...photos].sort((a, b) => a.position - b.position).map((p) => ({ key: p.key, alt: p.alt }));

const SUMMARY_MAX = 160;

function summary(text: string): string {
  const t = text.trim().replace(/\s+/g, " ");
  if (t.length <= SUMMARY_MAX) return t;
  const cut = t.slice(0, SUMMARY_MAX);
  const space = cut.lastIndexOf(" ");
  return `${(space > 80 ? cut.slice(0, space) : cut).trim()}…`;
}

export function placePreview(
  f: PlaceForm,
  ctx: { type: PlaceType; city: CityRef; photos: EditablePhoto[]; slug?: string },
): PlaceDetail {
  const photos = toPhotos(ctx.photos);
  return {
    slug: ctx.slug || previewSlug(f.name) || "nuevo",
    name: f.name.trim() || "Nombre de tu lugar",
    type: ctx.type,
    summary: summary(f.description),
    color: f.color,
    photo: photos[0] ?? { key: "", alt: "" },
    address: f.address.trim(),
    lat: null,
    lng: null,
    isExample: false,
    // Sin la hora del servidor no se sabe si está abierto: la página real sí lo dice.
    openStatus: { state: "unknown", closesAt: null, opensAt: null },
    city: ctx.city,
    description: f.description,
    photos,
    hours: toApiHours(f.hours),
    specialDays: [],
    timezone: DEFAULT_TIMEZONE,
    menuEnabled: false,
    updatedAt: "",
  };
}

export function eventPreview(
  f: EventForm,
  ctx: { city: CityRef; photos: EditablePhoto[]; place: { slug: string; name: string } | null; slug?: string; now: Date },
): EventDetail {
  const photos = toPhotos(ctx.photos);
  const startsAt = wallToISO(f.start, f.timezone) ?? ctx.now.toISOString();
  const endsAt = wallToISO(f.end, f.timezone) ?? startsAt;
  const virtual = f.locationKind === "virtual";
  return {
    slug: ctx.slug || previewSlug(f.title) || "nuevo",
    title: f.title.trim() || "Nombre de tu evento",
    startsAt,
    endsAt,
    timezone: f.timezone,
    venueName: virtual ? "" : f.venueName.trim(),
    color: f.color,
    photo: photos[0] ?? { key: "", alt: "" },
    isExample: false,
    city: ctx.city,
    description: f.description,
    hostName: f.hostName.trim(),
    photos,
    address: virtual ? "" : f.address.trim(),
    lat: null,
    lng: null,
    place: virtual ? null : ctx.place,
    ended: Date.parse(endsAt) <= ctx.now.getTime(),
    updatedAt: "",
  };
}

// --- Estado ---

export function statusLabel(status: EditableStatus): string {
  switch (status) {
    case "published":
      return "Publicado";
    case "suspended":
      return "Oculto por el equipo";
    case "in_review":
      return "En revisión";
    default:
      return "Borrador";
  }
}

/** Colores de la etiqueta de estado (fondo y texto), con contraste AA. */
export function statusColors(status: EditableStatus): { bg: string; text: string } {
  switch (status) {
    case "published":
      return { bg: "#0B5D4B", text: "#FFFFFF" };
    case "suspended":
      return { bg: "#B02C23", text: "#FFFFFF" };
    default:
      return { bg: "#E3EEE8", text: "#17231F" };
  }
}

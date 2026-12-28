// Horario semanal en el editor: cada día está cerrado, abierto con hasta 3
// franjas o abierto las 24 horas (contracts.md N2.3). "24 horas" se guarda
// como la franja 00:00–23:59. Una franja que cierra antes de abrir cruza la
// medianoche (N1.1).

import type { TimeRange, Weekday } from "@/lib/plataforma/types";

import type { DayHours } from "./types";

export const MAX_RANGES = 3;
export const ALL_DAY_RANGE: TimeRange = { opens: "00:00", closes: "23:59" };
export const DEFAULT_RANGE: TimeRange = { opens: "08:00", closes: "18:00" };

export type DayMode = "closed" | "open" | "allDay";
export type DayDraft = { weekday: Weekday; mode: DayMode; ranges: TimeRange[] };

export const WEEKDAYS: Weekday[] = [1, 2, 3, 4, 5, 6, 7];

const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)$/;

const short = (hhmm: string) => hhmm.slice(0, 5);
const isAllDay = (r: TimeRange) => short(r.opens) === "00:00" && short(r.closes) === "23:59";

/** Horario vacío: los 7 días cerrados. */
export function emptyWeek(): DayDraft[] {
  return WEEKDAYS.map((weekday) => ({ weekday, mode: "closed", ranges: [] }));
}

/** Del horario de la API (los 7 días o menos) al del editor. */
export function fromApiHours(hours: DayHours[] | null | undefined): DayDraft[] {
  const byDay = new Map((hours ?? []).map((h) => [h.weekday, h.ranges]));
  return WEEKDAYS.map((weekday) => {
    const ranges = (byDay.get(weekday) ?? []).map((r) => ({ opens: short(r.opens), closes: short(r.closes) }));
    if (ranges.length === 0) return { weekday, mode: "closed", ranges: [] };
    if (ranges.some(isAllDay)) return { weekday, mode: "allDay", ranges: [] };
    return { weekday, mode: "open", ranges };
  });
}

/** Del editor a la API: siempre los 7 días, en orden. */
export function toApiHours(days: DayDraft[]): DayHours[] {
  return WEEKDAYS.map((weekday) => {
    const d = days.find((x) => x.weekday === weekday);
    if (!d || d.mode === "closed") return { weekday, ranges: [] };
    if (d.mode === "allDay") return { weekday, ranges: [{ ...ALL_DAY_RANGE }] };
    return { weekday, ranges: d.ranges.map((r) => ({ opens: r.opens, closes: r.closes })) };
  });
}

/** ¿Hay al menos un día abierto? */
export function hasAnyHours(days: DayDraft[]): boolean {
  return days.some((d) => d.mode === "allDay" || (d.mode === "open" && d.ranges.length > 0));
}

function minutes(hhmm: string): number {
  const [h, m] = hhmm.split(":").map(Number);
  return h * 60 + m;
}

/** Tramo del día que ocupa la franja: si cruza la medianoche, hasta las 24:00. */
function span(r: TimeRange): [number, number] {
  const a = minutes(r.opens);
  const b = minutes(r.closes);
  return [a, b > a ? b : 24 * 60];
}

/** Qué está mal en un día, o null. */
export function dayError(day: DayDraft): string | null {
  if (day.mode !== "open") return null;
  if (day.ranges.length === 0) return "Agrega una franja o marca el día como cerrado.";
  if (day.ranges.length > MAX_RANGES) return `Máximo ${MAX_RANGES} franjas por día.`;
  for (const r of day.ranges) {
    if (!CLOCK.test(r.opens) || !CLOCK.test(r.closes)) return "Escribe las horas completas.";
    if (r.opens === r.closes) return "La hora de abrir y la de cerrar no pueden ser iguales.";
  }
  const spans = day.ranges.map(span).sort((x, y) => x[0] - y[0]);
  for (let i = 1; i < spans.length; i++) {
    if (spans[i][0] < spans[i - 1][1]) return "Las franjas se cruzan. Ajusta las horas.";
  }
  return null;
}

/** Errores por día (solo los días con problema). */
export function hoursErrors(days: DayDraft[]): Map<Weekday, string> {
  const out = new Map<Weekday, string>();
  for (const d of days) {
    const e = dayError(d);
    if (e) out.set(d.weekday, e);
  }
  return out;
}

/** Cambia el modo de un día. Al abrirlo sin franjas, le pone una por defecto. */
export function setDayMode(days: DayDraft[], weekday: Weekday, mode: DayMode): DayDraft[] {
  return days.map((d) => {
    if (d.weekday !== weekday) return d;
    if (mode === "open") return { ...d, mode, ranges: d.ranges.length > 0 ? d.ranges : [{ ...DEFAULT_RANGE }] };
    return { ...d, mode };
  });
}

export function addRange(days: DayDraft[], weekday: Weekday): DayDraft[] {
  return days.map((d) => {
    if (d.weekday !== weekday || d.ranges.length >= MAX_RANGES) return d;
    const last = d.ranges.at(-1);
    // La nueva franja empieza una hora después de la anterior, si cabe.
    const start = last ? Math.min(minutes(last.closes) + 60, 22 * 60) : 8 * 60;
    const end = Math.min(start + 4 * 60, 23 * 60 + 59);
    const fmt = (m: number) => `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
    return { ...d, mode: "open", ranges: [...d.ranges, { opens: fmt(start), closes: fmt(end) }] };
  });
}

export function removeRange(days: DayDraft[], weekday: Weekday, index: number): DayDraft[] {
  return days.map((d) => {
    if (d.weekday !== weekday) return d;
    const ranges = d.ranges.filter((_, i) => i !== index);
    return { ...d, ranges, mode: ranges.length === 0 ? "closed" : d.mode };
  });
}

export function updateRange(days: DayDraft[], weekday: Weekday, index: number, range: TimeRange): DayDraft[] {
  return days.map((d) =>
    d.weekday === weekday ? { ...d, ranges: d.ranges.map((r, i) => (i === index ? range : r)) } : d,
  );
}

/** Copia el horario de un día a todos los demás. */
export function copyToAll(days: DayDraft[], weekday: Weekday): DayDraft[] {
  const src = days.find((d) => d.weekday === weekday);
  if (!src) return days;
  return days.map((d) => ({ weekday: d.weekday, mode: src.mode, ranges: src.ranges.map((r) => ({ ...r })) }));
}

/** ¿Cambió el horario? (para guardar solo si hace falta). */
export function sameHours(a: DayDraft[], b: DayDraft[]): boolean {
  return JSON.stringify(toApiHours(a)) === JSON.stringify(toApiHours(b));
}

// --- Mismo horario todos los días o por día ---

const dayKey = (d: DayDraft) =>
  d.mode === "open" ? `open:${d.ranges.map((r) => `${r.opens}-${r.closes}`).join(",")}` : d.mode;

/** ¿Los 7 días tienen el mismo horario? */
export function isUniform(days: DayDraft[]): boolean {
  return days.every((d) => dayKey(d) === dayKey(days[0]));
}

/**
 * Cómo se abre el editor: "week" (una sola fila para todos los días) si el
 * horario es igual todos los días, o "days" (las 7 filas) si ya es distinto.
 */
export function initialHoursView(days: DayDraft[]): "week" | "days" {
  return isUniform(days) ? "week" : "days";
}

/** Aplica a toda la semana el cambio hecho sobre el lunes (modo "mismo horario"). */
export function updateWeek(days: DayDraft[], change: (all: DayDraft[]) => DayDraft[]): DayDraft[] {
  return copyToAll(change(days), 1);
}

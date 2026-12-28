// Fecha y hora de un evento con su zona horaria (contracts.md N2.4). El
// formulario muestra la hora "de pared" del evento (fecha + hora + zona) y la
// API recibe instantes RFC 3339 en UTC.

import { zonedParts } from "@/lib/plataforma/time";

export const DEFAULT_TIMEZONE = "America/Bogota";
export const MAX_EVENT_DAYS = 30;

/** Zonas que se ofrecen. La del evento se agrega si no está en la lista. */
export const TIME_ZONES: { id: string; city: string }[] = [
  { id: "America/Bogota", city: "Bogotá" },
  { id: "America/Panama", city: "Ciudad de Panamá" },
  { id: "America/Lima", city: "Lima" },
  { id: "America/Mexico_City", city: "Ciudad de México" },
  { id: "America/Caracas", city: "Caracas" },
  { id: "America/Santiago", city: "Santiago" },
  { id: "America/Argentina/Buenos_Aires", city: "Buenos Aires" },
  { id: "America/New_York", city: "Nueva York" },
  { id: "America/Los_Angeles", city: "Los Ángeles" },
  { id: "Europe/Madrid", city: "Madrid" },
  { id: "UTC", city: "UTC" },
];

export type WallTime = { date: string; time: string }; // "YYYY-MM-DD", "HH:MM"

const DATE = /^(\d{4})-(\d{2})-(\d{2})$/;
const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/;

const pad = (n: number) => String(n).padStart(2, "0");

export function isValidTimeZone(tz: string): boolean {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: tz });
    return true;
  } catch {
    return false;
  }
}

/** Diferencia (ms) entre la hora de pared en `tz` y UTC para ese instante. */
function offsetAt(ms: number, tz: string): number {
  const p = zonedParts(new Date(ms), tz);
  const asUTC = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute);
  return asUTC - Math.floor(ms / 60000) * 60000;
}

/**
 * Fecha y hora de pared en una zona → instante ISO en UTC. Si la hora no
 * existe (cambio de horario), queda la más cercana. null si algo no es válido.
 */
export function wallToISO(wall: WallTime, tz: string): string | null {
  const d = DATE.exec(wall.date);
  const t = TIME.exec(wall.time);
  if (!d || !t || !isValidTimeZone(tz)) return null;
  const guess = Date.UTC(Number(d[1]), Number(d[2]) - 1, Number(d[3]), Number(t[1]), Number(t[2]));
  if (Number.isNaN(guess)) return null;
  let ms = guess - offsetAt(guess, tz);
  // Segunda pasada: el desfase puede cambiar justo en ese instante.
  ms = guess - offsetAt(ms, tz);
  return new Date(ms).toISOString().replace(".000Z", "Z");
}

/** Instante ISO → fecha y hora de pared en la zona. */
export function isoToWall(iso: string, tz: string): WallTime {
  const p = zonedParts(new Date(iso), isValidTimeZone(tz) ? tz : "UTC");
  return { date: `${p.year}-${pad(p.month)}-${pad(p.day)}`, time: `${pad(p.hour)}:${pad(p.minute)}` };
}

/** "GMT-5", "GMT+1", "GMT-3:30". */
export function gmtOffset(tz: string, at: Date = new Date()): string {
  if (!isValidTimeZone(tz)) return "";
  const min = Math.round(offsetAt(at.getTime(), tz) / 60000);
  if (min === 0) return "GMT";
  const sign = min < 0 ? "-" : "+";
  const abs = Math.abs(min);
  const h = Math.floor(abs / 60);
  const m = abs % 60;
  return `GMT${sign}${h}${m ? `:${pad(m)}` : ""}`;
}

/** Opciones del selector de zona, con la del evento si no está en la lista. */
export function timeZoneOptions(current: string, at: Date = new Date()): { id: string; label: string }[] {
  const list = TIME_ZONES.some((z) => z.id === current) || !isValidTimeZone(current)
    ? TIME_ZONES
    : [{ id: current, city: current.split("/").at(-1)?.replaceAll("_", " ") ?? current }, ...TIME_ZONES];
  return list.map((z) => ({ id: z.id, label: `${z.city} (${gmtOffset(z.id, at)})` }));
}

/**
 * Inicio y fin por defecto de un evento nuevo: pasado mañana de 6 a 9 p. m.
 * en la zona dada.
 */
export function defaultEventTimes(now: Date, tz = DEFAULT_TIMEZONE): { start: WallTime; end: WallTime } {
  const p = zonedParts(new Date(now.getTime() + 2 * 86400000), tz);
  const date = `${p.year}-${pad(p.month)}-${pad(p.day)}`;
  return { start: { date, time: "18:00" }, end: { date, time: "21:00" } };
}

/** Si el inicio cambia, el fin se mueve igual para conservar la duración. */
export function shiftEnd(prevStart: WallTime, nextStart: WallTime, end: WallTime, tz: string): WallTime {
  const a = wallToISO(prevStart, tz);
  const b = wallToISO(nextStart, tz);
  const e = wallToISO(end, tz);
  if (!a || !b || !e) return end;
  const moved = new Date(Date.parse(e) + (Date.parse(b) - Date.parse(a)));
  return isoToWall(moved.toISOString(), tz);
}

/** Qué está mal con las fechas, o null. Las mismas reglas que el servidor (INVALID_TIME). */
export function eventTimeError(start: WallTime, end: WallTime, tz: string): string | null {
  if (!isValidTimeZone(tz)) return "Elige una zona horaria de la lista.";
  const s = wallToISO(start, tz);
  const e = wallToISO(end, tz);
  if (!s || !e) return "Escribe la fecha y la hora completas.";
  const diff = Date.parse(e) - Date.parse(s);
  if (diff <= 0) return "El final tiene que ser después del inicio.";
  if (diff > MAX_EVENT_DAYS * 86400000) return `Un evento puede durar hasta ${MAX_EVENT_DAYS} días.`;
  return null;
}

/** ¿Ya terminó? */
export function hasEnded(end: WallTime, tz: string, now: Date): boolean {
  const e = wallToISO(end, tz);
  return e !== null && Date.parse(e) <= now.getTime();
}

// Fechas, horas y horarios en español de Colombia: "Sábado 16 de enero, 4 p. m.".
// Se arman a mano desde los números de Intl para que el texto no dependa de la
// versión de ICU del servidor.

import type { OpenStatus, PlaceDetail, TimeRange, Weekday } from "./types";

const WEEKDAYS = ["lunes", "martes", "miércoles", "jueves", "viernes", "sábado", "domingo"] as const;
const MONTHS = [
  "enero",
  "febrero",
  "marzo",
  "abril",
  "mayo",
  "junio",
  "julio",
  "agosto",
  "septiembre",
  "octubre",
  "noviembre",
  "diciembre",
] as const;

const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export function weekdayName(weekday: number): string {
  return WEEKDAYS[(weekday - 1 + 7) % 7];
}

// --- Horas ---

function parseClock(hhmm: string): { h: number; m: number } | null {
  const match = /^(\d{1,2}):(\d{2})/.exec(hhmm);
  if (!match) return null;
  const h = Number(match[1]);
  const m = Number(match[2]);
  if (h > 24 || m > 59) return null;
  return { h: h % 24, m };
}

function clock(h: number, m: number): string {
  const suffix = h < 12 ? "a. m." : "p. m.";
  const h12 = h % 12 === 0 ? 12 : h % 12;
  return m === 0 ? `${h12} ${suffix}` : `${h12}:${String(m).padStart(2, "0")} ${suffix}`;
}

/** "21:00" → "9 p. m."; "09:30" → "9:30 a. m."; "00:00" → "12 a. m.". */
export function formatClock(hhmm: string): string {
  const t = parseClock(hhmm);
  return t ? clock(t.h, t.m) : hhmm;
}

/** "las 9 p. m.", pero "la 1 p. m.". */
function withArticle(hhmm: string): string {
  const t = parseClock(hhmm);
  const article = t && t.h % 12 === 1 ? "la" : "las";
  return `${article} ${formatClock(hhmm)}`;
}

/** Una franja de 00:00 a 23:59 es "abierto las 24 horas" (contrato N1.3). */
export const ALL_DAY = "Abierto las 24 horas";
const isAllDay = (range: TimeRange) => range.opens.startsWith("00:00") && range.closes.startsWith("23:59");
/** closesAt = "23:59" en openStatus significa abierto las 24 horas. */
const isEndOfDay = (hhmm: string) => hhmm.startsWith("23:59");

export function formatRange(range: TimeRange): string {
  if (isAllDay(range)) return ALL_DAY;
  return `${formatClock(range.opens)} a ${formatClock(range.closes)}`;
}

// --- Fechas en una zona horaria ---

export type ZonedParts = {
  year: number;
  month: number; // 1..12
  day: number;
  weekday: Weekday;
  hour: number;
  minute: number;
};

const WEEKDAY_EN: Record<string, Weekday> = { Mon: 1, Tue: 2, Wed: 3, Thu: 4, Fri: 5, Sat: 6, Sun: 7 };

/** Año, mes, día, día de la semana y hora de un instante en una zona horaria. */
export function zonedParts(date: Date, timeZone: string): ZonedParts {
  let fmt: Intl.DateTimeFormat;
  try {
    fmt = new Intl.DateTimeFormat("en-US", {
      timeZone,
      year: "numeric",
      month: "numeric",
      day: "numeric",
      weekday: "short",
      hour: "numeric",
      minute: "numeric",
      hourCycle: "h23",
    });
  } catch {
    // Zona desconocida: mejor UTC que romper la página.
    return zonedParts(date, "UTC");
  }
  const parts = fmt.formatToParts(date);
  const get = (type: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === type)?.value ?? "";
  return {
    year: Number(get("year")),
    month: Number(get("month")),
    day: Number(get("day")),
    weekday: WEEKDAY_EN[get("weekday")] ?? 1,
    hour: Number(get("hour")) % 24,
    minute: Number(get("minute")),
  };
}

function dayText(p: Pick<ZonedParts, "weekday" | "day" | "month" | "year">, withYear: boolean): string {
  const base = `${weekdayName(p.weekday)} ${p.day} de ${MONTHS[p.month - 1]}`;
  return withYear ? `${base} de ${p.year}` : base;
}

/**
 * ¿Lleva año la fecha? Solo si ya pasó o es más lejana que los próximos 11
 * meses (contados por mes de calendario). Sin `now`, nunca.
 */
function needsYear(date: Date, timeZone: string, now?: Date): boolean {
  if (!now) return false;
  if (date.getTime() < now.getTime()) return true;
  const d = zonedParts(date, timeZone);
  const n = zonedParts(now, timeZone);
  return (d.year - n.year) * 12 + (d.month - n.month) > 11;
}

/** "Sábado 16 de enero"; con año solo si ya pasó o falta más de 11 meses. */
export function formatDay(iso: string, timeZone: string, now?: Date): string {
  const date = new Date(iso);
  return capitalize(dayText(zonedParts(date, timeZone), needsYear(date, timeZone, now)));
}

/** "Sábado 16 de enero, 4 p. m.": tarjetas de eventos. */
export function formatEventMoment(iso: string, timeZone: string, now?: Date): string {
  const p = zonedParts(new Date(iso), timeZone);
  return `${formatDay(iso, timeZone, now)}, ${clock(p.hour, p.minute)}`;
}

/**
 * Horario de un evento para su página: la fecha y el rango de horas.
 * Si termina otro día, lo dice.
 */
export function formatEventSchedule(
  startsAt: string,
  endsAt: string,
  timeZone: string,
  now?: Date,
): { date: string; time: string } {
  const s = zonedParts(new Date(startsAt), timeZone);
  const e = zonedParts(new Date(endsAt), timeZone);
  const date = formatDay(startsAt, timeZone, now);
  const sameDay = s.year === e.year && s.month === e.month && s.day === e.day;
  const start = clock(s.hour, s.minute);
  const end = clock(e.hour, e.minute);
  if (sameDay) return { date, time: `${start} a ${end}` };
  return { date, time: `${start} hasta el ${dayText(e, s.year !== e.year)}, ${end}` };
}

/** Mes corto y día para el calendario de la página del evento: { month: "ene", day: "16" }. */
export function calendarTile(iso: string, timeZone: string): { month: string; day: string } {
  const p = zonedParts(new Date(iso), timeZone);
  return { month: MONTHS[p.month - 1].slice(0, 3), day: String(p.day) };
}

/** Nombre de la zona horaria, por ejemplo "hora de Colombia". */
export function timeZoneLabel(iso: string, timeZone: string): string {
  try {
    const name = new Intl.DateTimeFormat("es-CO", { timeZone, timeZoneName: "long" })
      .formatToParts(new Date(iso))
      .find((p) => p.type === "timeZoneName")?.value;
    return name || timeZone;
  } catch {
    return timeZone;
  }
}

// --- Abierto o cerrado ---

/**
 * Texto de apertura. En la página (`timeZone` conocido) dice "hoy" o "mañana";
 * en las tarjetas, que no traen zona horaria, solo dice si está abierto.
 * Devuelve null si el lugar no tiene horario.
 */
export function openStatusText(
  status: OpenStatus,
  opts: { now?: Date; timeZone?: string } = {},
): string | null {
  const detailed = Boolean(opts.now && opts.timeZone);
  switch (status.state) {
    case "unknown":
      return null;
    case "open":
      if (!status.closesAt) return "Abierto ahora";
      if (isEndOfDay(status.closesAt)) return ALL_DAY;
      return `Abierto ${detailed ? "hoy " : ""}hasta ${withArticle(status.closesAt)}`;
    case "closed": {
      if (!status.opensAt) return "Cerrado";
      if (!detailed) return "Cerrado ahora";
      const today = zonedParts(opts.now!, opts.timeZone!).weekday;
      const at = `a ${withArticle(status.opensAt.time)}`;
      const diff = (status.opensAt.weekday - today + 7) % 7;
      if (diff === 0) return `Cerrado. Abre hoy ${at}`;
      if (diff === 1) return `Cerrado. Abre mañana ${at}`;
      return `Cerrado. Abre el ${weekdayName(status.opensAt.weekday)} ${at}`;
    }
  }
}

// --- Horario por días ---

function pluralDay(name: string): string {
  // sábado → sábados, domingo → domingos; lunes a viernes no cambian.
  return name.endsWith("o") ? `${name}s` : name;
}

function groupLabel(from: number, to: number): string {
  if (from === 1 && to === 7) return "Todos los días";
  if (from === to) return capitalize(weekdayName(from));
  if (to === from + 1) return capitalize(`${pluralDay(weekdayName(from))} y ${pluralDay(weekdayName(to))}`);
  return capitalize(`${weekdayName(from)} a ${weekdayName(to)}`);
}

/**
 * Agrupa días seguidos con el mismo horario: "Lunes a viernes · 8 a. m. a 6 p. m.".
 * Un día sin franjas, o que no viene, sale "Cerrado".
 */
export function groupHours(hours: PlaceDetail["hours"]): { label: string; value: string }[] {
  const byDay = new Map<number, TimeRange[]>();
  for (const h of hours) byDay.set(h.weekday, h.ranges);
  const text = (day: number) => {
    const ranges = byDay.get(day) ?? [];
    if (ranges.length === 0) return "Cerrado";
    if (ranges.some(isAllDay)) return ALL_DAY;
    return ranges.map(formatRange).join(" y ");
  };

  const groups: { from: number; to: number; value: string }[] = [];
  for (let day = 1; day <= 7; day++) {
    const value = text(day);
    const last = groups.at(-1);
    if (last && last.value === value) last.to = day;
    else groups.push({ from: day, to: day, value });
  }
  return groups.map((g) => ({ label: groupLabel(g.from, g.to), value: g.value }));
}

/** Fecha especial: { label: "Jueves 25 de diciembre", value: "Cerrado", note }. */
export function formatSpecialDay(sd: PlaceDetail["specialDays"][number]): {
  label: string;
  value: string;
  note: string;
} {
  const [y, m, d] = sd.day.split("-").map(Number);
  const weekday = (((new Date(Date.UTC(y, m - 1, d)).getUTCDay() + 6) % 7) + 1) as Weekday;
  const label = capitalize(dayText({ weekday, day: d, month: m, year: y }, false));
  const value =
    sd.closed || !sd.opens || !sd.closes ? "Cerrado" : formatRange({ opens: sd.opens, closes: sd.closes });
  return { label, value, note: sd.note };
}

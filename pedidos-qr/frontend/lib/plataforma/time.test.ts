import { describe, expect, it } from "vitest";

import {
  calendarTile,
  formatClock,
  formatDay,
  formatEventMoment,
  formatEventSchedule,
  formatSpecialDay,
  groupHours,
  openStatusText,
  timeZoneLabel,
} from "./time";
import type { OpenStatus, PlaceDetail } from "./types";

const TZ = "America/Bogota";

describe("formatClock", () => {
  it.each([
    ["21:00", "9 p. m."],
    ["09:30", "9:30 a. m."],
    ["00:00", "12 a. m."],
    ["12:00", "12 p. m."],
    ["13:05", "1:05 p. m."],
    ["07:00:00", "7 a. m."],
  ])("%s → %s", (input, expected) => {
    expect(formatClock(input)).toBe(expected);
  });
});

describe("fechas de eventos", () => {
  // 2027-01-16 21:00 UTC = sábado 16 de enero, 4 p. m. en Colombia (UTC-5).
  const start = "2027-01-16T21:00:00Z";

  it("arma 'Sábado 16 de enero, 4 p. m.' en la hora del evento", () => {
    expect(formatEventMoment(start, TZ)).toBe("Sábado 16 de enero, 4 p. m.");
  });

  it("usa la zona horaria del evento, no la del servidor", () => {
    // Las 2 a. m. UTC del 17 siguen siendo el 16 en Colombia.
    expect(formatEventMoment("2027-01-17T02:30:00Z", TZ)).toBe("Sábado 16 de enero, 9:30 p. m.");
  });

  it("sin año si el evento es dentro de los próximos 11 meses, aunque cambie el año", () => {
    expect(formatDay(start, TZ, new Date("2026-12-27T12:00:00Z"))).toBe("Sábado 16 de enero");
    expect(formatEventMoment(start, TZ, new Date("2026-12-27T12:00:00Z"))).toBe("Sábado 16 de enero, 4 p. m.");
    expect(formatDay(start, TZ, new Date("2027-01-02T12:00:00Z"))).toBe("Sábado 16 de enero");
    // Febrero de 2026 → enero de 2027: 11 meses, todavía sin año.
    expect(formatDay(start, TZ, new Date("2026-02-10T12:00:00Z"))).toBe("Sábado 16 de enero");
  });

  it("con año si es más lejano que 11 meses o ya pasó", () => {
    expect(formatDay(start, TZ, new Date("2026-01-20T12:00:00Z"))).toBe("Sábado 16 de enero de 2027");
    expect(formatDay(start, TZ, new Date("2027-01-20T12:00:00Z"))).toBe("Sábado 16 de enero de 2027");
    expect(formatEventSchedule(start, "2027-01-17T00:00:00Z", TZ, new Date("2027-02-01T12:00:00Z")).date).toBe(
      "Sábado 16 de enero de 2027",
    );
  });

  it("muestra el rango de horas del mismo día", () => {
    expect(formatEventSchedule(start, "2027-01-17T00:00:00Z", TZ)).toEqual({
      date: "Sábado 16 de enero",
      time: "4 p. m. a 7 p. m.",
    });
  });

  it("dice cuándo termina si es otro día", () => {
    expect(formatEventSchedule(start, "2027-01-17T07:00:00Z", TZ)).toEqual({
      date: "Sábado 16 de enero",
      time: "4 p. m. hasta el domingo 17 de enero, 2 a. m.",
    });
  });

  it("calendario con mes corto y día", () => {
    expect(calendarTile(start, TZ)).toEqual({ month: "ene", day: "16" });
  });

  it("nombra la zona horaria y no falla con una zona desconocida", () => {
    expect(timeZoneLabel(start, TZ)).toMatch(/Colombia/i);
    expect(timeZoneLabel(start, "Zona/Inventada")).toBe("Zona/Inventada");
    expect(formatEventMoment(start, "Zona/Inventada")).toBe("Sábado 16 de enero, 9 p. m.");
  });
});

describe("openStatusText", () => {
  // Miércoles 30 de diciembre de 2026, 10 a. m. en Colombia.
  const now = new Date("2026-12-30T15:00:00Z");
  const detail = { now, timeZone: TZ };
  const open = (closesAt: string | null): OpenStatus => ({ state: "open", closesAt, opensAt: null });
  const closed = (weekday: 1 | 2 | 3 | 4 | 5 | 6 | 7, time: string): OpenStatus => ({
    state: "closed",
    closesAt: null,
    opensAt: { weekday, time },
  });

  it("abierto: en la tarjeta y en la página", () => {
    expect(openStatusText(open("21:00"))).toBe("Abierto hasta las 9 p. m.");
    expect(openStatusText(open("21:00"), detail)).toBe("Abierto hoy hasta las 9 p. m.");
  });

  it("usa 'la' con la 1", () => {
    expect(openStatusText(open("01:00"))).toBe("Abierto hasta la 1 a. m.");
  });

  it("23:59 es abierto las 24 horas, nunca 'hasta las 11:59 p. m.'", () => {
    expect(openStatusText(open("23:59"))).toBe("Abierto las 24 horas");
    expect(openStatusText(open("23:59"), detail)).toBe("Abierto las 24 horas");
  });

  it("abierto sin hora de cierre", () => {
    expect(openStatusText(open(null))).toBe("Abierto ahora");
  });

  it("cerrado: hoy, mañana u otro día según la hora del lugar", () => {
    expect(openStatusText(closed(3, "18:00"), detail)).toBe("Cerrado. Abre hoy a las 6 p. m.");
    expect(openStatusText(closed(4, "08:00"), detail)).toBe("Cerrado. Abre mañana a las 8 a. m.");
    expect(openStatusText(closed(1, "13:00"), detail)).toBe("Cerrado. Abre el lunes a la 1 p. m.");
  });

  it("en la tarjeta, sin zona horaria, solo dice que está cerrado", () => {
    expect(openStatusText(closed(4, "08:00"))).toBe("Cerrado ahora");
    expect(openStatusText({ state: "closed", closesAt: null, opensAt: null })).toBe("Cerrado");
  });

  it("sin horario no dice nada", () => {
    expect(openStatusText({ state: "unknown", closesAt: null, opensAt: null }, detail)).toBeNull();
  });
});

describe("groupHours", () => {
  const week = (ranges: Partial<Record<number, { opens: string; closes: string }[]>>): PlaceDetail["hours"] =>
    ([1, 2, 3, 4, 5, 6, 7] as const).map((weekday) => ({ weekday, ranges: ranges[weekday] ?? [] }));
  const r = (opens: string, closes: string) => [{ opens, closes }];

  it("agrupa días seguidos con el mismo horario (como el diseño)", () => {
    const wd = r("08:00", "18:00");
    const we = r("07:00", "19:00");
    expect(groupHours(week({ 1: wd, 2: wd, 3: wd, 4: wd, 5: wd, 6: we, 7: we }))).toEqual([
      { label: "Lunes a viernes", value: "8 a. m. a 6 p. m." },
      { label: "Sábados y domingos", value: "7 a. m. a 7 p. m." },
    ]);
  });

  it("todos los días igual", () => {
    const all = r("09:00", "17:00");
    expect(groupHours(week({ 1: all, 2: all, 3: all, 4: all, 5: all, 6: all, 7: all }))).toEqual([
      { label: "Todos los días", value: "9 a. m. a 5 p. m." },
    ]);
  });

  it("00:00 a 23:59 es abierto las 24 horas", () => {
    const allDay = r("00:00", "23:59");
    expect(groupHours(week({ 1: allDay, 2: allDay, 3: allDay, 4: allDay, 5: allDay, 6: allDay, 7: allDay }))).toEqual([
      { label: "Todos los días", value: "Abierto las 24 horas" },
    ]);
    expect(groupHours(week({ 6: allDay }))).toContainEqual({ label: "Sábado", value: "Abierto las 24 horas" });
  });

  it("días sin franjas salen cerrados; varias franjas y cruce de medianoche", () => {
    expect(
      groupHours(
        week({
          2: [
            { opens: "06:30", closes: "11:00" },
            { opens: "17:00", closes: "22:00" },
          ],
          5: r("18:00", "02:00"),
        }),
      ),
    ).toEqual([
      { label: "Lunes", value: "Cerrado" },
      { label: "Martes", value: "6:30 a. m. a 11 a. m. y 5 p. m. a 10 p. m." },
      { label: "Miércoles y jueves", value: "Cerrado" },
      { label: "Viernes", value: "6 p. m. a 2 a. m." },
      { label: "Sábados y domingos", value: "Cerrado" },
    ]);
  });
});

describe("formatSpecialDay", () => {
  it("fecha con día de la semana, cerrado o con horario", () => {
    expect(formatSpecialDay({ day: "2026-12-25", closed: true, opens: null, closes: null, note: "Navidad" })).toEqual({
      label: "Viernes 25 de diciembre",
      value: "Cerrado",
      note: "Navidad",
    });
    expect(formatSpecialDay({ day: "2027-01-01", closed: false, opens: "10:00", closes: "14:00", note: "" }).value).toBe(
      "10 a. m. a 2 p. m.",
    );
  });
});

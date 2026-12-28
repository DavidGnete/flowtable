import { describe, expect, it } from "vitest";

import {
  defaultEventTimes,
  eventTimeError,
  gmtOffset,
  isoToWall,
  shiftEnd,
  timeZoneOptions,
  wallToISO,
} from "./datetime";
import { editorErrorText, missingFromError } from "./errors";
import {
  eventErrors,
  eventFormFrom,
  eventMissing,
  eventPatch,
  newEventForm,
  newPlaceForm,
  placeErrors,
  placeMissing,
  placePatch,
  placeSuggestions,
  missingText,
  setLocationKind,
  type EventForm,
} from "./form";
import {
  addRange,
  copyToAll,
  dayError,
  emptyWeek,
  fromApiHours,
  hasAnyHours,
  initialHoursView,
  isUniform,
  removeRange,
  setDayMode,
  toApiHours,
  updateRange,
  updateWeek,
} from "./hours";
import { eventPreview, placePreview, statusLabel } from "./preview";
import { previewPath, previewSlug } from "./slug";
import type { EventEditable } from "./types";
import { joinUrlDomain, joinUrlError } from "./virtual";
import { ApiError } from "@/lib/panel/errors";

const NOW = new Date("2026-12-27T15:00:00Z"); // 10 a. m. en Bogotá

describe("previewSlug", () => {
  it.each([
    ["Finca El Cafetal", "finca-el-cafetal"],
    ["  Café   Ñapa & Cía. ", "cafe-napa-cia"],
    ["Mirador Las Cometas!!!", "mirador-las-cometas"],
    ["¿¿??", ""],
    ["Árbol--Ñandú", "arbol-nandu"],
  ])("%s → %s", (name, slug) => {
    expect(previewSlug(name)).toBe(slug);
  });

  it("corta en 80 caracteres sin dejar guion al final", () => {
    const s = previewSlug(`${"a".repeat(79)} bcd`);
    expect(s.length).toBeLessThanOrEqual(80);
    expect(s.endsWith("-")).toBe(false);
  });

  it("arma la ruta con la ciudad", () => {
    expect(previewPath("medellin", "Fonda La Palma")).toBe("/medellin/fonda-la-palma");
    expect(previewPath("medellin", "")).toBe("/medellin/…");
  });
});

describe("horario", () => {
  it("convierte de la API al editor y de vuelta, con 24 horas", () => {
    const days = fromApiHours([
      { weekday: 1, ranges: [{ opens: "08:00:00", closes: "18:00:00" }] },
      { weekday: 6, ranges: [{ opens: "00:00", closes: "23:59" }] },
    ]);
    expect(days).toHaveLength(7);
    expect(days[0]).toEqual({ weekday: 1, mode: "open", ranges: [{ opens: "08:00", closes: "18:00" }] });
    expect(days[5].mode).toBe("allDay");
    expect(days[6].mode).toBe("closed");
    const api = toApiHours(days);
    expect(api).toHaveLength(7);
    expect(api[5]).toEqual({ weekday: 6, ranges: [{ opens: "00:00", closes: "23:59" }] });
    expect(api[6]).toEqual({ weekday: 7, ranges: [] });
  });

  it("abrir un día le pone una franja; quitar la última lo cierra", () => {
    let days = setDayMode(emptyWeek(), 3, "open");
    expect(days[2].ranges).toHaveLength(1);
    expect(hasAnyHours(days)).toBe(true);
    days = removeRange(days, 3, 0);
    expect(days[2].mode).toBe("closed");
    expect(hasAnyHours(days)).toBe(false);
  });

  it("máximo 3 franjas por día", () => {
    let days = setDayMode(emptyWeek(), 1, "open");
    days = addRange(addRange(addRange(days, 1), 1), 1);
    expect(days[0].ranges).toHaveLength(3);
  });

  it("detecta franjas que se cruzan y horas iguales", () => {
    expect(
      dayError({
        weekday: 1,
        mode: "open",
        ranges: [
          { opens: "08:00", closes: "12:00" },
          { opens: "11:00", closes: "15:00" },
        ],
      }),
    ).toMatch(/cruzan/);
    expect(dayError({ weekday: 1, mode: "open", ranges: [{ opens: "08:00", closes: "08:00" }] })).toMatch(/iguales/);
    expect(
      dayError({
        weekday: 1,
        mode: "open",
        ranges: [
          { opens: "08:00", closes: "12:00" },
          { opens: "14:00", closes: "18:00" },
        ],
      }),
    ).toBeNull();
  });

  it("una franja que cruza la medianoche es válida, pero no puede pisar otra de la noche", () => {
    expect(dayError({ weekday: 5, mode: "open", ranges: [{ opens: "20:00", closes: "02:00" }] })).toBeNull();
    expect(
      dayError({
        weekday: 5,
        mode: "open",
        ranges: [
          { opens: "20:00", closes: "02:00" },
          { opens: "22:00", closes: "23:00" },
        ],
      }),
    ).toMatch(/cruzan/);
  });

  it("abre en \"mismo horario\" si todos los días son iguales, y por día si no", () => {
    expect(initialHoursView(emptyWeek())).toBe("week");
    expect(initialHoursView(copyToAll(setDayMode(emptyWeek(), 1, "open"), 1))).toBe("week");
    expect(initialHoursView(setDayMode(emptyWeek(), 6, "allDay"))).toBe("days");
    const split = fromApiHours([
      { weekday: 1, ranges: [{ opens: "08:00", closes: "12:00" }] },
      { weekday: 2, ranges: [{ opens: "08:00", closes: "13:00" }] },
    ]);
    expect(isUniform(split)).toBe(false);
  });

  it("en \"mismo horario\" cada cambio se aplica a los 7 días", () => {
    let days = updateWeek(emptyWeek(), (all) => setDayMode(all, 1, "open"));
    expect(days.every((d) => d.mode === "open" && d.ranges[0].opens === "08:00")).toBe(true);
    days = updateWeek(days, (all) => updateRange(all, 1, 0, { opens: "09:00", closes: "17:00" }));
    expect(toApiHours(days).every((d) => d.ranges[0].opens === "09:00" && d.ranges[0].closes === "17:00")).toBe(true);
    days = updateWeek(days, (all) => setDayMode(all, 1, "allDay"));
    expect(toApiHours(days).every((d) => d.ranges[0].closes === "23:59")).toBe(true);
    expect(isUniform(days)).toBe(true);
  });

  it("copia un día a toda la semana", () => {
    const days = copyToAll(setDayMode(emptyWeek(), 1, "allDay"), 1);
    expect(days.every((d) => d.mode === "allDay")).toBe(true);
  });
});

describe("fechas con zona", () => {
  it("de hora de Bogotá a UTC y de vuelta", () => {
    expect(wallToISO({ date: "2027-01-16", time: "16:00" }, "America/Bogota")).toBe("2027-01-16T21:00:00Z");
    expect(isoToWall("2027-01-16T21:00:00Z", "America/Bogota")).toEqual({ date: "2027-01-16", time: "16:00" });
  });

  it("respeta el horario de verano de Madrid", () => {
    expect(wallToISO({ date: "2027-07-01", time: "12:00" }, "Europe/Madrid")).toBe("2027-07-01T10:00:00Z");
    expect(wallToISO({ date: "2027-01-15", time: "12:00" }, "Europe/Madrid")).toBe("2027-01-15T11:00:00Z");
  });

  it("rechaza datos incompletos o zonas inválidas", () => {
    expect(wallToISO({ date: "2027-01-16", time: "" }, "America/Bogota")).toBeNull();
    expect(wallToISO({ date: "16/01/2027", time: "10:00" }, "America/Bogota")).toBeNull();
    expect(wallToISO({ date: "2027-01-16", time: "10:00" }, "Marte/Olympus")).toBeNull();
  });

  it("muestra el desfase GMT", () => {
    expect(gmtOffset("America/Bogota")).toBe("GMT-5");
    expect(gmtOffset("UTC")).toBe("GMT");
    expect(gmtOffset("Asia/Kolkata")).toBe("GMT+5:30");
  });

  it("agrega la zona del evento si no está en la lista", () => {
    const opts = timeZoneOptions("Asia/Tokyo", NOW);
    expect(opts[0].id).toBe("Asia/Tokyo");
    expect(opts.find((o) => o.id === "America/Bogota")?.label).toBe("Bogotá (GMT-5)");
    expect(timeZoneOptions("America/Bogota", NOW)[0].id).toBe("America/Bogota");
  });

  it("valida fin después del inicio y máximo 30 días", () => {
    const tz = "America/Bogota";
    expect(eventTimeError({ date: "2027-01-16", time: "18:00" }, { date: "2027-01-16", time: "21:00" }, tz)).toBeNull();
    expect(eventTimeError({ date: "2027-01-16", time: "18:00" }, { date: "2027-01-16", time: "18:00" }, tz)).toMatch(
      /después/,
    );
    expect(eventTimeError({ date: "2027-01-16", time: "18:00" }, { date: "2027-02-20", time: "18:00" }, tz)).toMatch(
      /30 días/,
    );
  });

  it("por defecto, pasado mañana de 6 a 9 p. m.", () => {
    expect(defaultEventTimes(NOW)).toEqual({
      start: { date: "2026-12-29", time: "18:00" },
      end: { date: "2026-12-29", time: "21:00" },
    });
  });

  it("mover el inicio mueve el fin con la misma duración", () => {
    const end = shiftEnd(
      { date: "2027-01-16", time: "18:00" },
      { date: "2027-01-17", time: "19:00" },
      { date: "2027-01-16", time: "21:00" },
      "America/Bogota",
    );
    expect(end).toEqual({ date: "2027-01-17", time: "22:00" });
  });
});

describe("enlace del evento virtual", () => {
  it("saca el dominio para mostrar \"Se abre en …\"", () => {
    expect(joinUrlDomain("https://meet.google.com/abc-defg-hij")).toBe("meet.google.com");
    expect(joinUrlDomain("https://www.youtube.com/live/x")).toBe("youtube.com");
    expect(joinUrlDomain("http://meet.google.com/x")).toBeNull();
    expect(joinUrlDomain("javascript:alert(1)")).toBeNull();
  });

  it.each([
    ["", /obligatorio/],
    ["http://zoom.us/j/1", /https/],
    ["javascript:alert(1)", /https/],
    ["https://meet.google.com/a b", /espacios/],
    [`https://x.co/${"a".repeat(500)}`, /largo/],
    ["https://localhost", /dirección web/],
  ])("rechaza %j", (url, msg) => {
    expect(joinUrlError(url)).toMatch(msg);
  });

  it("acepta un enlace https", () => {
    expect(joinUrlError("https://zoom.us/j/123456")).toBeNull();
  });
});

describe("formulario de lugar", () => {
  it("valida nombre y longitudes", () => {
    const f = newPlaceForm("restaurant");
    expect(placeErrors(f).name).toBeDefined();
    expect(placeErrors({ ...f, name: "Fonda La Palma" })).toEqual({});
    expect(placeErrors({ ...f, name: "Fonda", address: "x".repeat(201) }).address).toBeDefined();
    expect(placeErrors({ ...f, name: "Fonda", description: "x".repeat(1001) }).description).toBeDefined();
  });

  it("para publicar un lugar solo falta la foto: descripción, dirección y horario son opcionales", () => {
    const f = { ...newPlaceForm("hotel"), name: "Hotel Los Balcones" };
    expect(placeMissing(f, 0)).toEqual(["photos"]);
    expect(placeMissing(f, 1)).toEqual([]);
    expect(placeErrors(f)).toEqual({});
  });

  it("sugiere, sin bloquear, descripción, dirección y horario", () => {
    const f = { ...newPlaceForm("hotel"), name: "Hotel Los Balcones" };
    expect(placeSuggestions(f)).toHaveLength(3);
    const full = {
      ...f,
      description: "Habitaciones con balcón sobre el parque.",
      address: "Calle 10 # 40-20",
      hours: setDayMode(emptyWeek(), 1, "allDay"),
    };
    expect(placeSuggestions(full)).toEqual([]);
  });

  it("solo envía lo que cambió", () => {
    const saved = { ...newPlaceForm("hotel"), name: "Hotel" };
    expect(placePatch(saved, { ...saved })).toEqual({});
    expect(placePatch(saved, { ...saved, name: " Hotel Nuevo ", color: "wine" })).toEqual({
      name: "Hotel Nuevo",
      color: "wine",
    });
  });
});

describe("formulario de evento: presencial o virtual", () => {
  const base: EventForm = {
    ...newEventForm(NOW),
    title: "Festival de cometas",
    description: "Trae tu cometa y vuela con nosotros toda la tarde.",
    address: "Cerro de las Tres Cruces",
  };

  it("presencial: nunca envía enlace", () => {
    const p = eventPatch({ ...base, address: "" }, { ...base });
    expect(p).toEqual({ address: "Cerro de las Tres Cruces" });
    expect("joinUrl" in p).toBe(false);
  });

  it("al pasar de virtual a presencial el enlace desaparece y no se envía", () => {
    const saved: EventForm = { ...base, locationKind: "virtual", joinUrl: "https://meet.google.com/abc", address: "" };
    const next = setLocationKind(saved, "in_person");
    expect(next.joinUrl).toBe("");
    const p = eventPatch(saved, { ...next, address: "Parque Lleras" });
    expect(p.locationKind).toBe("in_person");
    expect(p.address).toBe("Parque Lleras");
    expect("joinUrl" in p).toBe(false);
  });

  it("virtual: el enlace es obligatorio y debe ser https para publicar", () => {
    const v = setLocationKind(base, "virtual");
    expect(eventMissing(v, 1, NOW)).toContain("joinUrl");
    expect(eventErrors(v, { requireJoinUrl: true }).joinUrl).toMatch(/obligatorio/);
    expect(eventErrors({ ...v, joinUrl: "http://x.co" }).joinUrl).toMatch(/https/);
    expect(eventMissing({ ...v, joinUrl: "https://meet.google.com/abc" }, 1, NOW)).toEqual([]);
  });

  it("virtual sin enlace válido no cambia el tipo en el servidor todavía", () => {
    const p = eventPatch(base, setLocationKind(base, "virtual"));
    expect(p.locationKind).toBeUndefined();
    expect(p.joinUrl).toBeUndefined();
  });

  it("virtual con enlace válido envía tipo y enlace juntos, y vacía la dirección", () => {
    const p = eventPatch(base, { ...setLocationKind(base, "virtual"), joinUrl: " https://zoom.us/j/1 " });
    expect(p).toMatchObject({ locationKind: "virtual", joinUrl: "https://zoom.us/j/1", address: "" });
  });

  it("presencial necesita dirección o lugar", () => {
    expect(eventMissing({ ...base, address: "" }, 1, NOW)).toEqual(["address"]);
    expect(eventMissing({ ...base, address: "", placeSlug: "fonda-la-palma" }, 1, NOW)).toEqual([]);
  });

  it("un evento terminado no se publica", () => {
    const past = { ...base, start: { date: "2026-12-20", time: "10:00" }, end: { date: "2026-12-20", time: "12:00" } };
    expect(eventMissing(past, 1, NOW)).toContain("ended");
  });

  it("envía fechas en UTC con su zona solo si cambian", () => {
    expect(eventPatch(base, { ...base })).toEqual({});
    const p = eventPatch(base, { ...base, start: { date: "2027-01-16", time: "16:00" }, end: { date: "2027-01-16", time: "20:00" } });
    expect(p).toEqual({ startsAt: "2027-01-16T21:00:00Z", endsAt: "2027-01-17T01:00:00Z", timezone: "America/Bogota" });
    // Fechas inválidas no se envían (el formulario muestra el error).
    expect(eventPatch(base, { ...base, end: base.start }).startsAt).toBeUndefined();
  });

  it("lee el evento de la API sin enlace si es presencial", () => {
    const e = {
      title: "Feria",
      color: "sky",
      description: "",
      hostName: "",
      startsAt: "2027-01-16T21:00:00Z",
      endsAt: "2027-01-17T01:00:00Z",
      timezone: "America/Bogota",
      locationKind: "in_person",
      venueName: "",
      address: "",
      joinUrl: "https://viejo.example.com",
      place: null,
    } as unknown as EventEditable;
    const f = eventFormFrom(e);
    expect(f.joinUrl).toBe("");
    expect(f.start).toEqual({ date: "2027-01-16", time: "16:00" });
  });
});

describe("vista previa", () => {
  const city = { slug: "medellin", name: "Medellín" };
  const type = { slug: "hotel", name: "Hotel", namePlural: "Hoteles", pathSegment: "hoteles", schemaType: "Hotel" };

  it("arma un PlaceDetail con las fotos en orden", () => {
    const p = placePreview(
      { ...newPlaceForm("hotel"), name: "Hotel Sol", description: "Linda vista" },
      {
        type,
        city,
        photos: [
          { id: "b", key: "demo/b.svg", alt: "", position: 2 },
          { id: "a", key: "demo/a.svg", alt: "Fachada", position: 1 },
        ],
      },
    );
    expect(p.slug).toBe("hotel-sol");
    expect(p.photos.map((x) => x.key)).toEqual(["demo/a.svg", "demo/b.svg"]);
    expect(p.photo.alt).toBe("Fachada");
    expect(p.hours).toHaveLength(7);
  });

  it("un evento virtual no muestra dirección ni lugar", () => {
    const f = { ...newEventForm(NOW), title: "Charla", locationKind: "virtual" as const, address: "Calle 1" };
    const e = eventPreview(f, { city, photos: [], place: { slug: "x", name: "X" }, now: NOW });
    expect(e.address).toBe("");
    expect(e.place).toBeNull();
    expect(e.ended).toBe(false);
  });

  it("nombra los estados", () => {
    expect(statusLabel("draft")).toBe("Borrador");
    expect(statusLabel("published")).toBe("Publicado");
    expect(statusLabel("suspended")).toBe("Oculto por el equipo");
  });
});

describe("errores de /me", () => {
  it("traduce los códigos del editor", () => {
    expect(editorErrorText(new ApiError(409, "PHOTO_LIMIT", "x"))).toMatch(/todas las fotos/);
    expect(editorErrorText(new ApiError(422, "VALIDATION_ERROR", "El nombre es muy corto."))).toBe(
      "El nombre es muy corto.",
    );
    expect(editorErrorText(new ApiError(418, "OTRO", "Mensaje de la API"))).toBe("Mensaje de la API");
  });

  it("lee details.missing de NOT_READY", () => {
    expect(missingFromError(new ApiError(422, "NOT_READY", "", { missing: ["photos", 3] }))).toEqual(["photos"]);
    expect(missingFromError(new ApiError(422, "OTRO", ""))).toBeNull();
  });
});

describe("textos de lo que falta", () => {
  it("la descripción usa la frase de su campo según el tipo", () => {
    expect(missingText("description", "event")).toMatch(/de qué se trata/);
    expect(missingText("description", "place")).toMatch(/cómo es/);
    expect(missingText("address", "event")).toMatch(/elige el lugar/);
  });
});

import { describe, expect, it } from "vitest";

import { mockEnabled } from "./config";
import { mockResponse } from "./mock";
import type { DiscoverResponse, EventsResponse, PageResponse, PlacesResponse } from "./types";

// Los datos simulados deben cumplir el contrato (N1.2 y N1.3): si no, las
// pantallas se prueban contra algo que la API real nunca entregará.
const now = new Date("2026-12-30T15:00:00Z");

const data = <T>(path: string) => {
  const res = mockResponse(path, now);
  if (res.kind !== "ok") throw new Error(`404 en ${path}`);
  return res.data as T;
};

describe("datos simulados", () => {
  it("solo se activan fuera de producción y con la variable", () => {
    expect(mockEnabled({ PLATFORM_API_MOCK: "1", APP_ENV: "development" } as unknown as NodeJS.ProcessEnv)).toBe(true);
    expect(mockEnabled({ PLATFORM_API_MOCK: "1", APP_ENV: "production" } as unknown as NodeJS.ProcessEnv)).toBe(false);
    expect(mockEnabled({ APP_ENV: "development" } as unknown as NodeJS.ProcessEnv)).toBe(false);
  });

  it("lo que no existe responde 404", () => {
    for (const path of [
      "/public/regions/guatape",
      "/public/cities/guatape/places",
      "/public/cities/medellin/places?type=bares",
      "/public/cities/medellin/pages/no-existe",
    ]) {
      expect(mockResponse(path, now)).toEqual({ kind: "not_found" });
    }
  });

  it("nunca más de 3 fotos y al menos 1", () => {
    const { places } = data<PlacesResponse>("/public/cities/medellin/places?limit=48");
    for (const p of places) {
      const page = data<PageResponse>(`/public/cities/medellin/pages/${p.slug}`);
      if (page.kind !== "place") throw new Error("esperaba un lugar");
      expect(page.place.photos.length).toBeGreaterThanOrEqual(1);
      expect(page.place.photos.length).toBeLessThanOrEqual(3);
      expect(page.place.hours).toHaveLength(7);
      expect(p.summary.length).toBeLessThanOrEqual(160);
    }
  });

  it("los listados de eventos solo traen próximos, ordenados; el terminado abre con ended", () => {
    const { events } = data<EventsResponse>("/public/cities/medellin/events");
    expect(events.length).toBe(3);
    expect(events.map((e) => e.startsAt)).toEqual([...events.map((e) => e.startsAt)].sort());
    const ended = data<PageResponse>("/public/cities/medellin/pages/feria-del-libro-barrial");
    expect(ended).toMatchObject({ kind: "event", event: { ended: true } });
  });

  it("descubrir trae un grupo por tipo con lugares", () => {
    const d = data<DiscoverResponse>("/public/discover?limit=2");
    expect(d.placeGroups.map((g) => g.type.pathSegment)).toEqual(["restaurantes", "hoteles", "sitios-turisticos"]);
    expect(d.placeGroups.every((g) => g.places.length <= 2)).toBe(true);
  });
});

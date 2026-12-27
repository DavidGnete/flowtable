import { describe, expect, it } from "vitest";

import { googleMapsURL, projectPoints } from "./map";

const box = { width: 350, height: 190, padding: 20 };

describe("projectPoints", () => {
  it("omite los puntos sin coordenadas", () => {
    expect(projectPoints([{ lat: null, lng: null }], box)).toEqual([]);
    expect(projectPoints([{ lat: 6.2, lng: null }], box)).toEqual([]);
  });

  it("un solo punto queda en el centro", () => {
    const [p] = projectPoints([{ lat: 6.2446, lng: -75.5903 }], box);
    expect(p).toMatchObject({ x: 175, y: 95 });
  });

  it("el norte queda arriba y el oriente a la derecha", () => {
    const [north, south, east] = projectPoints(
      [
        { id: "n", lat: 6.28, lng: -75.59 },
        { id: "s", lat: 6.2, lng: -75.59 },
        { id: "e", lat: 6.24, lng: -75.55 },
      ],
      box,
    );
    expect(north.y).toBeLessThan(south.y);
    expect(east.x).toBeGreaterThan(north.x);
    expect(north.id).toBe("n");
  });

  it("todos los puntos quedan dentro del recuadro, respetando el margen", () => {
    const pts = projectPoints(
      [
        { lat: 6.2088, lng: -75.5675 },
        { lat: 6.28, lng: -75.615 },
        { lat: 6.257, lng: -75.562 },
        { lat: 6.231, lng: -75.602 },
      ],
      box,
    );
    for (const p of pts) {
      expect(p.x).toBeGreaterThanOrEqual(box.padding - 0.1);
      expect(p.x).toBeLessThanOrEqual(box.width - box.padding + 0.1);
      expect(p.y).toBeGreaterThanOrEqual(box.padding - 0.1);
      expect(p.y).toBeLessThanOrEqual(box.height - box.padding + 0.1);
    }
    // El eje más largo (aquí, el norte-sur) ocupa todo el alto disponible.
    const ys = pts.map((p) => p.y);
    expect(Math.max(...ys) - Math.min(...ys)).toBeCloseTo(box.height - 2 * box.padding, 0);
  });

  it("puntos en la misma latitud quedan en una línea horizontal centrada", () => {
    const pts = projectPoints(
      [
        { lat: 6.24, lng: -75.6 },
        { lat: 6.24, lng: -75.55 },
      ],
      box,
    );
    expect(pts[0].y).toBe(95);
    expect(pts[1].y).toBe(95);
    expect(pts[0].x).toBeCloseTo(20, 0);
    expect(pts[1].x).toBeCloseTo(330, 0);
  });
});

describe("googleMapsURL", () => {
  it("arma el enlace normal de búsqueda", () => {
    expect(googleMapsURL(6.2446, -75.5903)).toBe(
      "https://www.google.com/maps/search/?api=1&query=6.2446,-75.5903",
    );
  });
});

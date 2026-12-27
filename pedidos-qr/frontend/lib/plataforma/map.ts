// Mapa ilustrado (contracts.md N1.4): ubica los puntos proyectando lat/lng
// dentro del recuadro de los puntos que muestra. Sin proveedor de mapas.

export type Box = { width: number; height: number; padding: number };

type Located = { lat: number | null; lng: number | null };

export type Projected<T> = T & { x: number; y: number };

const hasCoords = <T extends Located>(p: T): p is T & { lat: number; lng: number } =>
  typeof p.lat === "number" &&
  typeof p.lng === "number" &&
  Number.isFinite(p.lat) &&
  Number.isFinite(p.lng);

/**
 * Proyecta los puntos con coordenadas al recuadro, con el norte arriba y la
 * misma escala en los dos ejes (corrigiendo la longitud por la latitud).
 * Los que no tienen coordenadas se omiten. Un solo punto queda en el centro.
 */
export function projectPoints<T extends Located>(items: T[], box: Box): Projected<T>[] {
  const pts = items.filter(hasCoords);
  if (pts.length === 0) return [];

  const lats = pts.map((p) => p.lat);
  const lngs = pts.map((p) => p.lng);
  const minLat = Math.min(...lats);
  const maxLat = Math.max(...lats);
  const minLng = Math.min(...lngs);
  const maxLng = Math.max(...lngs);
  const kx = Math.cos((((minLat + maxLat) / 2) * Math.PI) / 180);

  const spanX = (maxLng - minLng) * kx;
  const spanY = maxLat - minLat;
  const innerW = Math.max(box.width - 2 * box.padding, 0);
  const innerH = Math.max(box.height - 2 * box.padding, 0);

  const scales = [spanX > 0 ? innerW / spanX : Infinity, spanY > 0 ? innerH / spanY : Infinity];
  const scale = Math.min(...scales);
  const cx = box.width / 2;
  const cy = box.height / 2;

  return pts.map((p) => {
    if (!Number.isFinite(scale)) return { ...p, x: cx, y: cy };
    const x = cx + ((p.lng - (minLng + maxLng) / 2) * kx) * scale;
    const y = cy - (p.lat - (minLat + maxLat) / 2) * scale;
    return { ...p, x: round(x), y: round(y) };
  });
}

const round = (n: number) => Math.round(n * 10) / 10;

/** Enlace normal a Google Maps (N1.4). */
export function googleMapsURL(lat: number, lng: number): string {
  return `https://www.google.com/maps/search/?api=1&query=${lat},${lng}`;
}

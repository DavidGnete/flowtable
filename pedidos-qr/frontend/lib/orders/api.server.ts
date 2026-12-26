// Seguimiento pedido desde el servidor de Next.js (primera carga, con el tema
// aplicado sin parpadeo). No importar en componentes de cliente.

import { normalizeTracking } from "./normalize";
import type { Tracking } from "./types";

const API = (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(/\/$/, "");
const TRACKING = /^[A-Za-z0-9_-]{8,128}$/;

export type TrackingResult = { kind: "ok"; tracking: Tracking } | { kind: "not_found" };

/** Lanza error si la API falla (lo atrapa error.tsx). */
export async function getTracking(trackingToken: string): Promise<TrackingResult> {
  if (!TRACKING.test(trackingToken)) return { kind: "not_found" };
  const res = await fetch(`${API}/api/public/orders/${trackingToken}`, { cache: "no-store" });
  if (res.status === 404) return { kind: "not_found" };
  if (!res.ok) throw new Error(`tracking: HTTP ${res.status}`);
  return { kind: "ok", tracking: normalizeTracking(await res.json()) };
}

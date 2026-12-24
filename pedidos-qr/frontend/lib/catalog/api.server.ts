// Llamadas a la API desde el servidor de Next.js. No importar en componentes
// de cliente: usa la URL interna de la API.

import type { PublicCatalog } from "./types";

const API = (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(/\/$/, "");
const TOKEN = /^[A-Za-z0-9_-]{22}$/;

export type CatalogResult = { kind: "ok"; catalog: PublicCatalog } | { kind: "not_found" };

/** Catálogo de un QR. Lanza error si la API falla (lo atrapa error.tsx). */
export async function getCatalog(qrToken: string): Promise<CatalogResult> {
  if (!TOKEN.test(qrToken)) return { kind: "not_found" };

  const res = await fetch(`${API}/api/public/catalog/${qrToken}`, { cache: "no-store" });
  if (res.status === 404) return { kind: "not_found" };
  if (!res.ok) throw new Error(`catalog: HTTP ${res.status}`);
  return { kind: "ok", catalog: (await res.json()) as PublicCatalog };
}

// API pública de la plataforma (contracts.md N1.3), llamada desde el servidor
// de Next.js. No importar en componentes de cliente: usa la URL interna.
//
// Cada petición reenvía la IP del visitante (X-Forwarded-For) para que el
// límite por IP de la API sea por persona y no para todo el sitio. Por eso no
// se usa la caché de datos de Next (cache: "no-store"); dentro de una misma
// petición, React `cache` evita pedir lo mismo dos veces (metadata y página).

import { headers } from "next/headers";
import { connection } from "next/server";
import { cache } from "react";

import { forwardedClientIP } from "./client-ip";
import { mockEnabled } from "./config";
import { mockResponse } from "./mock";
import type {
  ApiResult,
  DiscoverResponse,
  EventsResponse,
  PageResponse,
  PlacesResponse,
  RegionResponse,
  RegionsResponse,
  SitemapResponse,
} from "./types";

const API = (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(/\/$/, "");

/** Rutas de ciudades, departamentos, lugares y eventos (igual que en la base). */
export const SLUG = /^[a-z0-9]+(-[a-z0-9]+)*$/;

/** 404 de la API como resultado; cualquier otro error se lanza (lo atrapa error.tsx). */
const fetchPublic = cache(async (path: string): Promise<ApiResult<unknown>> => {
  if (mockEnabled()) return mockResponse(path, await requestTime());

  // Solo la IP validada; nunca la cadena completa ni otras cabeceras del visitante.
  const ip = forwardedClientIP((await headers()).get("x-forwarded-for"));
  const res = await fetch(`${API}/api${path}`, {
    cache: "no-store",
    headers: { Accept: "application/json", ...(ip ? { "X-Forwarded-For": ip } : {}) },
  });
  if (res.status === 404) return { kind: "not_found" };
  if (!res.ok) throw new Error(`plataforma: HTTP ${res.status} en ${path}`);
  return { kind: "ok", data: await res.json() };
});

function get<T>(path: string): Promise<ApiResult<T>> {
  return fetchPublic(path) as Promise<ApiResult<T>>;
}

/**
 * La hora de la petición (para "hoy", "mañana" y el año de las fechas). Con
 * Cache Components, leer la hora exige marcar antes que la página es por petición.
 */
export async function requestTime(): Promise<Date> {
  await connection();
  return new Date();
}

const enc = encodeURIComponent;

export function getRegions() {
  return get<RegionsResponse>("/public/regions");
}

export function getRegion(slug: string) {
  return get<RegionResponse>(`/public/regions/${enc(slug)}`);
}

export function getCityPlaces(city: string, opts: { type?: string; limit?: number; offset?: number } = {}) {
  const q = new URLSearchParams();
  if (opts.type) q.set("type", opts.type);
  q.set("limit", String(opts.limit ?? 24));
  if (opts.offset) q.set("offset", String(opts.offset));
  return get<PlacesResponse>(`/public/cities/${enc(city)}/places?${q}`);
}

export function getCityEvents(city: string, opts: { limit?: number; offset?: number } = {}) {
  const q = new URLSearchParams({ limit: String(opts.limit ?? 24) });
  if (opts.offset) q.set("offset", String(opts.offset));
  return get<EventsResponse>(`/public/cities/${enc(city)}/events?${q}`);
}

export function getCityPage(city: string, slug: string) {
  return get<PageResponse>(`/public/cities/${enc(city)}/pages/${enc(slug)}`);
}

export function getDiscover(limit = 8) {
  return get<DiscoverResponse>(`/public/discover?limit=${limit}`);
}

export function getSitemap() {
  return get<SitemapResponse>("/public/sitemap");
}

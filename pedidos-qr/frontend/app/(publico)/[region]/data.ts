// Carga de la región (ciudad o departamento) para las páginas bajo /{region}.
// La usan la página y su generateMetadata; la caché de api.server evita pedirla dos veces.

import { notFound } from "next/navigation";

import { getRegion, SLUG } from "@/lib/plataforma/api.server";
import type { CityRegion, RegionResponse } from "@/lib/plataforma/types";

export async function loadRegion(slug: string): Promise<RegionResponse> {
  if (!SLUG.test(slug)) notFound();
  const res = await getRegion(slug);
  if (res.kind === "not_found") notFound();
  return res.data;
}

/** Solo ciudades: un departamento no tiene categorías, eventos ni páginas. */
export async function loadCity(slug: string): Promise<CityRegion> {
  const region = await loadRegion(slug);
  if (region.kind !== "city") notFound();
  return region;
}

/** Número de página de ?pagina=N; cualquier otra cosa es la 1. */
export function pageNumber(value: string | string[] | undefined): number {
  const n = typeof value === "string" && /^\d{1,4}$/.test(value) ? Number(value) : 1;
  return Math.max(1, n);
}

export const PAGE_SIZE = 24;

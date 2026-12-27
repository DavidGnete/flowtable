// Buscador de ciudades y pueblos del inicio: filtra la lista de
// GET /public/regions sin tildes ni mayúsculas ("medellin" encuentra "Medellín").

import type { RegionsResponse } from "./types";

export type RegionSuggestion = {
  slug: string;
  name: string;
  /** "Antioquia" para una ciudad; "Departamento · 3 ciudades" para un departamento. */
  detail: string;
  kind: "city" | "department";
};

export function normalize(text: string): string {
  return text
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
}

export function toSuggestions(regions: RegionsResponse): RegionSuggestion[] {
  return [
    ...regions.cities.map((c) => ({
      slug: c.slug,
      name: c.name,
      detail: c.department.name,
      kind: "city" as const,
    })),
    ...regions.departments.map((d) => ({
      slug: d.slug,
      name: d.name,
      detail: `Departamento · ${d.cityCount === 1 ? "1 ciudad o pueblo" : `${d.cityCount} ciudades y pueblos`}`,
      kind: "department" as const,
    })),
  ];
}

/**
 * Sugerencias para lo que escribió la persona: primero las que empiezan igual,
 * luego las que lo contienen en otra palabra; ciudades antes que departamentos.
 */
export function searchRegions(query: string, all: RegionSuggestion[], limit = 6): RegionSuggestion[] {
  const q = normalize(query);
  if (!q) return all.slice(0, limit);
  const scored = all
    .map((s) => {
      const name = normalize(s.name);
      const detail = normalize(s.detail);
      let score = -1;
      if (name.startsWith(q)) score = 0;
      else if (name.split(" ").some((w) => w.startsWith(q))) score = 1;
      else if (name.includes(q)) score = 2;
      else if (detail.startsWith(q)) score = 3;
      return { s, score: score < 0 ? -1 : score * 2 + (s.kind === "city" ? 0 : 1) };
    })
    .filter((x) => x.score >= 0);
  scored.sort((a, b) => a.score - b.score || a.s.name.localeCompare(b.s.name, "es"));
  return scored.slice(0, limit).map((x) => x.s);
}

// Ruta de vista previa: la misma regla que usa el servidor para crear el slug
// (contracts.md N2.3): minúsculas, sin tildes y con guiones. El servidor
// decide la ruta final (puede agregar -2, -3…) y ya no cambia.

const MAX = 80;

export function previewSlug(name: string): string {
  return name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, MAX)
    .replace(/-+$/g, "");
}

/** "/medellin/finca-el-cafetal"; sin nombre todavía, "/medellin/…". */
export function previewPath(citySlug: string, name: string): string {
  return `/${citySlug}/${previewSlug(name) || "…"}`;
}

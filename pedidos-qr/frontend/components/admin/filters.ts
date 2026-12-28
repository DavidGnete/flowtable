// Lógica pura de /admin (contracts.md N2.5 y N2.6): pestañas, filtros de la
// URL, consulta a la API, acciones posibles por fila y validación de los
// diálogos. Sin React ni Next, para probarla con vitest.

import type { AdminAction, AdminActionKind, AdminItem, AdminKind } from "./types";

export const PAGE_SIZE = 20;
export const ACTIONS_LIMIT = 100;
export const MAX_QUERY = 80;
/** Igual que el CHECK de admin_actions.reason y moderation_note (00007). */
export const MAX_REASON = 300;

export const TABS = [
  { id: "lugares", label: "Lugares", kind: "place" },
  { id: "eventos", label: "Eventos", kind: "event" },
  { id: "registro", label: "Registro", kind: null },
] as const satisfies readonly { id: string; label: string; kind: AdminKind | null }[];

export type AdminTab = (typeof TABS)[number]["id"];

export const STATUS_FILTERS = [
  { id: "todos", label: "Todos" },
  { id: "publicados", label: "Publicados" },
  { id: "borradores", label: "Borradores" },
  { id: "ocultos", label: "Ocultos" },
  { id: "eliminados", label: "Eliminados" },
] as const;

export type StatusFilter = (typeof STATUS_FILTERS)[number]["id"];

export type AdminFilters = { tab: AdminTab; status: StatusFilter; q: string; page: number };

export const DEFAULT_FILTERS: AdminFilters = { tab: "lugares", status: "todos", q: "", page: 1 };

type SearchParams = Record<string, string | string[] | undefined>;

const first = (v: string | string[] | undefined) => (Array.isArray(v) ? v[0] : v);

/** Filtros de la URL de /admin. Todo valor desconocido vuelve al de por defecto. */
export function parseAdminFilters(sp: SearchParams): AdminFilters {
  const tab = TABS.find((t) => t.id === first(sp.tab))?.id ?? DEFAULT_FILTERS.tab;
  const status = STATUS_FILTERS.find((s) => s.id === first(sp.estado))?.id ?? DEFAULT_FILTERS.status;
  const q = normalizeQuery(first(sp.q) ?? "");
  const n = Number(first(sp.pagina));
  const page = Number.isInteger(n) && n >= 1 && n <= 10_000 ? n : 1;
  return { tab, status, q, page };
}

/** Búsqueda sin espacios de sobra, sin caracteres de control y de largo acotado. */
export function normalizeQuery(raw: string): string {
  return raw
    .replace(/[\u0000-\u001f\u007f]/g, " ")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, MAX_QUERY);
}

export function tabKind(tab: AdminTab): AdminKind | null {
  return TABS.find((t) => t.id === tab)?.kind ?? null;
}

/**
 * Consulta de GET /admin/items para los filtros. "Eliminados" es
 * `deleted=true` (sin estado); el resto, `deleted=false` y su estado.
 */
export function itemsQuery(f: AdminFilters): string | null {
  const kind = tabKind(f.tab);
  if (!kind) return null;
  const q = new URLSearchParams({ kind });
  const status = { publicados: "published", borradores: "draft", ocultos: "suspended" } as const;
  if (f.status in status) q.set("status", status[f.status as keyof typeof status]);
  if (f.q) q.set("q", f.q);
  q.set("deleted", f.status === "eliminados" ? "true" : "false");
  q.set("limit", String(PAGE_SIZE));
  q.set("offset", String((f.page - 1) * PAGE_SIZE));
  return q.toString();
}

/**
 * Enlace de /admin con los filtros cambiados. Cambiar de pestaña, estado o
 * búsqueda vuelve a la página 1. Los valores por defecto no van en la URL.
 */
export function adminHref(f: AdminFilters, patch: Partial<AdminFilters> = {}): string {
  const next = { ...f, ...patch };
  const resets = patch.tab !== undefined || patch.status !== undefined || patch.q !== undefined;
  if (resets && patch.page === undefined) next.page = 1;
  if (patch.tab !== undefined && patch.tab !== f.tab && patch.status === undefined) next.status = "todos";
  const q = new URLSearchParams();
  if (next.tab !== DEFAULT_FILTERS.tab) q.set("tab", next.tab);
  if (next.tab !== "registro") {
    if (next.status !== DEFAULT_FILTERS.status) q.set("estado", next.status);
    if (next.q) q.set("q", next.q);
    if (next.page > 1) q.set("pagina", String(next.page));
  }
  const s = q.toString();
  return s ? `/admin?${s}` : "/admin";
}

/** Lo más reciente primero (por `updatedAt`), aunque la API ya lo ordena. */
export function sortRecent<T extends { updatedAt?: string; createdAt?: string }>(items: T[]): T[] {
  const key = (x: T) => Date.parse(x.updatedAt ?? x.createdAt ?? "") || 0;
  return [...items].sort((a, b) => key(b) - key(a));
}

export function totalPages(total: number): number {
  return Math.max(1, Math.ceil(Math.max(0, total) / PAGE_SIZE));
}

export type StatusBadge = { label: string; tone: "green" | "gray" | "red" | "dark" | "yellow" };

export function statusBadge(item: Pick<AdminItem, "status" | "deleted">): StatusBadge {
  if (item.deleted) return { label: "Eliminado", tone: "dark" };
  switch (item.status) {
    case "published":
      return { label: "Publicado", tone: "green" };
    case "suspended":
      return { label: "Oculto", tone: "red" };
    case "in_review":
      return { label: "En revisión", tone: "yellow" };
    default:
      return { label: "Borrador", tone: "gray" };
  }
}

export type RowActions = { hide: boolean; unhide: boolean; remove: boolean; menu: boolean; view: boolean };

/** Qué se puede hacer con una fila. Lo eliminado ya no tiene acciones. */
export function rowActions(item: Pick<AdminItem, "kind" | "status" | "deleted" | "supportsMenu">): RowActions {
  const alive = !item.deleted;
  return {
    hide: alive && item.status !== "suspended",
    unhide: alive && item.status === "suspended",
    remove: alive,
    // El interruptor sale de los datos: supportsMenu lo decide el tipo de
    // lugar en la base (restaurantes). Nada de "if tipo" en el código.
    menu: alive && item.kind === "place" && item.supportsMenu === true,
    view: alive && item.status === "published",
  };
}

/** Eliminar un lugar con menú digital activo también lo apaga (y sus QR). */
export function deleteStopsMenu(item: Pick<AdminItem, "kind" | "supportsMenu" | "menuEnabled">): boolean {
  return item.kind === "place" && item.supportsMenu === true && item.menuEnabled === true;
}

/** Error del motivo, o null si está bien. */
export function reasonError(reason: string): string | null {
  const r = reason.trim();
  if (r.length === 0) return "Escribe el motivo. La persona dueña lo verá.";
  if (r.length > MAX_REASON) return `El motivo puede tener hasta ${MAX_REASON} caracteres.`;
  return null;
}

/** Eliminar se confirma escribiendo el nombre tal cual (sin contar espacios de los bordes). */
export function nameConfirmed(typed: string, name: string): boolean {
  const want = name.trim();
  return want.length > 0 && typed.trim() === want;
}

/** Ruta de la API para cada acción (sin el prefijo /api). */
export function actionPath(kind: AdminKind, id: string, action: "hide" | "unhide" | "delete" | "menu"): string {
  const base = kind === "place" ? "places" : "events";
  return `/admin/${base}/${encodeURIComponent(id)}/${action}`;
}

const ACTION_LABELS: Record<AdminActionKind, string> = {
  hide: "Ocultó",
  unhide: "Reactivó",
  delete: "Eliminó",
  menu_on: "Activó el menú digital de",
  menu_off: "Desactivó el menú digital de",
};

export function actionLabel(action: string): string {
  return ACTION_LABELS[action as AdminActionKind] ?? action;
}

/** "Ocultó el lugar «Fonda La Palma»", "Activó el menú digital del lugar «…»". */
export function actionSentence(a: Pick<AdminAction, "action" | "kind" | "targetName" | "targetId">): string {
  return `${actionLabel(a.action)} ${actionTarget(a)}`.replace(/ de el /, " del ");
}

/** "el lugar «Fonda La Palma»" o "el evento 3f2a…" si no hay nombre. */
export function actionTarget(a: Pick<AdminAction, "kind" | "targetName" | "targetId">): string {
  const what = a.kind === "event" ? "el evento" : "el lugar";
  return a.targetName ? `${what} «${a.targetName}»` : `${what} ${a.targetId.slice(0, 8)}…`;
}

const DATE_FMT = new Intl.DateTimeFormat("es-CO", {
  timeZone: "America/Bogota",
  day: "numeric",
  month: "short",
  year: "numeric",
  hour: "numeric",
  minute: "2-digit",
});

/** "27 de dic de 2026, 3:05 p. m." en hora de Colombia. */
export function formatAdminDate(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return DATE_FMT.format(d);
}

// Lecturas de /api/admin desde el servidor de Next (contracts.md N2.5). Reenvía
// la persona de prueba (X-Dev-Person) y la IP del visitante. No importar en
// componentes de cliente.

import { serverApiHeaders } from "@/lib/dev/server";

import { ACTIONS_LIMIT, itemsQuery, sortRecent, type AdminFilters } from "./filters";
import type { AdminAction, AdminItem } from "./types";

const API = (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(/\/$/, "");

/** Lo que puede pasar al pedir datos de administración. */
export type AdminResult<T> =
  | { kind: "ok"; data: T }
  | { kind: "no_person" } // 401: no hay persona elegida (o no hay modo dev)
  | { kind: "forbidden" } // 403: la persona no es admin
  | { kind: "unavailable" }; // la API no responde o la ruta aún no existe

async function getAdmin(path: string): Promise<AdminResult<unknown>> {
  let res: Response;
  try {
    res = await fetch(`${API}/api${path}`, { cache: "no-store", headers: await serverApiHeaders() });
  } catch {
    return { kind: "unavailable" };
  }
  if (res.status === 401) return { kind: "no_person" };
  if (res.status === 403) return { kind: "forbidden" };
  if (!res.ok) return { kind: "unavailable" };
  try {
    return { kind: "ok", data: await res.json() };
  } catch {
    return { kind: "unavailable" };
  }
}

export async function getAdminItems(f: AdminFilters): Promise<AdminResult<{ items: AdminItem[]; total: number }>> {
  const query = itemsQuery(f);
  if (!query) return { kind: "ok", data: { items: [], total: 0 } };
  const r = await getAdmin(`/admin/items?${query}`);
  if (r.kind !== "ok") return r;
  const body = r.data as { items?: unknown; total?: unknown };
  const items = Array.isArray(body.items) ? (body.items as AdminItem[]) : [];
  const total = typeof body.total === "number" ? body.total : items.length;
  return { kind: "ok", data: { items: sortRecent(items), total } };
}

export async function getAdminActions(): Promise<AdminResult<AdminAction[]>> {
  const r = await getAdmin(`/admin/actions?limit=${ACTIONS_LIMIT}`);
  if (r.kind !== "ok") return r;
  const body = r.data as { actions?: unknown };
  const actions = Array.isArray(body.actions) ? (body.actions as AdminAction[]) : [];
  return { kind: "ok", data: sortRecent(actions) };
}

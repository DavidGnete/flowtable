// Cliente HTTP del panel. Corre en el navegador: llama a /api/panel/... en el
// mismo dominio (Next.js lo reenvía a la API en Go) y manda X-Store-Slug en
// cada petición (modo de desarrollo sin login; ver skill flujo-completo).
// Un 401 NO_STORE lo atiende useResource: vuelve a /panel.

import { ApiError, parseApiError } from "./errors";
import { isValidSlug } from "./labels";
import type {
  AdminCategory,
  AdminProduct,
  Board,
  BoardOrder,
  GroupInput,
  OrderStatus,
  Point,
  ProductInput,
  Store,
  StorePatch,
  StoreSummary,
  Theme,
  ThemeInput,
} from "./types";

const BASE = "/api/panel";

type Options = { method?: string; body?: unknown; form?: FormData };

async function request(slug: string | null, path: string, opts: Options = {}): Promise<Response> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (slug !== null) {
    if (!isValidSlug(slug)) {
      throw new ApiError(401, "NO_STORE", "No encontramos ese local. Elige uno de la lista.");
    }
    headers["X-Store-Slug"] = slug;
  }
  let body: BodyInit | undefined;
  if (opts.form) body = opts.form;
  else if (opts.body !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(opts.body);
  }

  let res: Response;
  try {
    res = await fetch(`${BASE}${path}`, {
      method: opts.method ?? "GET",
      headers,
      body,
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, "NETWORK", "No hay conexión con el servidor. Revisa tu internet e intenta de nuevo.");
  }
  if (!res.ok) {
    const data: unknown = await res.json().catch(() => null);
    throw parseApiError(res.status, data);
  }
  return res;
}

async function json<T>(slug: string | null, path: string, opts?: Options): Promise<T> {
  const res = await request(slug, path, opts);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const id = (v: string) => encodeURIComponent(v);

// Locales (sin X-Store-Slug)
export const listStores = () =>
  json<{ stores: StoreSummary[] }>(null, "/stores").then((r) => r.stores ?? []);
export const createStore = (name: string, businessType: string) =>
  json<{ slug: string }>(null, "/stores", { method: "POST", body: { name, businessType } });

// Local
export const getStore = (slug: string) => json<Store>(slug, "/store");
export const updateStore = (slug: string, patch: StorePatch) =>
  json<Store>(slug, "/store", { method: "PATCH", body: patch });

// Tema
export const getTheme = (slug: string) => json<Theme>(slug, "/theme");
export const saveTheme = (slug: string, input: ThemeInput) =>
  json<Theme>(slug, "/theme", { method: "PUT", body: input });

// Catálogo
export const getCatalog = (slug: string) =>
  json<{ categories: AdminCategory[] }>(slug, "/catalog").then((r) => r.categories ?? []);
export const createCategory = (slug: string, name: string) =>
  json<AdminCategory>(slug, "/categories", { method: "POST", body: { name } });
export const updateCategory = (slug: string, cid: string, patch: { name?: string; isActive?: boolean }) =>
  json<AdminCategory>(slug, `/categories/${id(cid)}`, { method: "PATCH", body: patch });
export const deleteCategory = (slug: string, cid: string) =>
  json<void>(slug, `/categories/${id(cid)}`, { method: "DELETE" });
export const reorderCategories = (slug: string, ids: string[]) =>
  json<void>(slug, "/categories/reorder", { method: "POST", body: { ids } });
export const createProduct = (slug: string, input: ProductInput) =>
  json<AdminProduct>(slug, "/products", { method: "POST", body: input });
export const updateProduct = (slug: string, pid: string, input: Partial<ProductInput>) =>
  json<AdminProduct>(slug, `/products/${id(pid)}`, { method: "PATCH", body: input });
export const archiveProduct = (slug: string, pid: string) =>
  json<void>(slug, `/products/${id(pid)}`, { method: "DELETE" });
export const setAvailability = (slug: string, pid: string, isAvailable: boolean) =>
  json<AdminProduct>(slug, `/products/${id(pid)}/availability`, {
    method: "PATCH",
    body: { isAvailable },
  });
export const setModifierGroups = (slug: string, pid: string, groups: GroupInput[]) =>
  json<AdminProduct>(slug, `/products/${id(pid)}/modifier-groups`, {
    method: "PUT",
    body: { groups },
  });
export const reorderProducts = (slug: string, categoryId: string, ids: string[]) =>
  json<void>(slug, "/products/reorder", { method: "POST", body: { categoryId, ids } });

// Imágenes
export async function uploadImage(slug: string, file: File): Promise<string> {
  const form = new FormData();
  form.append("file", file);
  const r = await json<{ imageKey: string }>(slug, "/images", { method: "POST", form });
  return r.imageKey;
}

// Puntos QR
export const listPoints = (slug: string) =>
  json<{ points: Point[] }>(slug, "/service-points").then((r) => r.points ?? []);
export const createPoint = (
  slug: string,
  body:
    | { label: string; kind: string; fulfillment: string }
    | { prefix: string; from: number; to: number; kind: string; fulfillment: string },
) => json<{ points: Point[] }>(slug, "/service-points", { method: "POST", body }).then((r) => r.points ?? []);
export const updatePoint = (slug: string, pid: string, patch: { label?: string; isActive?: boolean }) =>
  json<Point>(slug, `/service-points/${id(pid)}`, { method: "PATCH", body: patch });
export const regeneratePoint = (slug: string, pid: string) =>
  json<Point>(slug, `/service-points/${id(pid)}/regenerate`, { method: "POST" });
/** El PNG del QR. Se pide con fetch porque necesita X-Store-Slug. */
export async function getQRImage(slug: string, pid: string): Promise<Blob> {
  const res = await request(slug, `/service-points/${id(pid)}/qr.png`);
  return res.blob();
}

// Caja
export const getBoard = (slug: string) => json<Board>(slug, "/orders");
export const confirmCash = (slug: string, oid: string) =>
  json<BoardOrder>(slug, `/orders/${id(oid)}/confirm-cash`, { method: "POST" });
export const transitionOrder = (slug: string, oid: string, to: OrderStatus, reason?: string) =>
  json<BoardOrder>(slug, `/orders/${id(oid)}/transition`, {
    method: "POST",
    body: reason ? { to, reason } : { to },
  });

/** Cancela los pedidos sin pagar (pago en caja) de un punto. */
export const discardPending = (slug: string, servicePointId: string) =>
  json<{ cancelled: number }>(slug, "/orders/discard-pending", {
    method: "POST",
    body: { servicePointId },
  });

/** Ruta del stream de pedidos (para useEventStream, con X-Store-Slug). */
export const BOARD_STREAM_URL = `${BASE}/orders/stream`;

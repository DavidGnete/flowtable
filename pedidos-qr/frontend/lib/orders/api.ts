// Llamadas a la API de pedidos desde el navegador. Van por /api (el rewrite
// de Next.js las lleva a la API en Go).

import { parseApiError, type ApiResult, type CreateOrderResult } from "./errors";
import { normalizeTracking } from "./normalize";
import { isLive } from "./payment";
import type { CreateOrderRequest, CreateOrderResponse, Tracking } from "./types";

async function readJSON(res: Response): Promise<unknown> {
  try {
    return await res.json();
  } catch {
    return null; // cuerpo vacío o no JSON
  }
}

export async function createOrder(
  body: CreateOrderRequest,
  idempotencyKey: string,
): Promise<CreateOrderResult> {
  let res: Response;
  try {
    res = await fetch("/api/public/orders", {
      method: "POST",
      headers: { "Content-Type": "application/json", "Idempotency-Key": idempotencyKey },
      body: JSON.stringify(body),
      cache: "no-store",
    });
  } catch {
    return { kind: "network" };
  }
  const data = await readJSON(res);
  if (res.ok && data && typeof (data as CreateOrderResponse).trackingToken === "string") {
    return { kind: "ok", order: data as CreateOrderResponse };
  }
  return { kind: "error", status: res.status, error: parseApiError(data, res.status) };
}

export type TrackingFetch = { kind: "ok"; tracking: Tracking } | { kind: "not_found" } | { kind: "failed" };

export function trackingURL(trackingToken: string): string {
  return `/api/public/orders/${encodeURIComponent(trackingToken)}`;
}

/**
 * Ruta del stream del seguimiento, o null si el pedido ya no cambia
 * (cancelado, entregado y pagado, o vencido sin "Ya pagué"): el servidor
 * responde 404 a esos streams y, si se conectara, la pantalla diría "Sin
 * conexión" para siempre (contracts.md §5 y §6.3).
 */
export function trackingStreamURL(
  trackingToken: string,
  t: Pick<Tracking, "status" | "paid" | "paymentClaimed">,
): string | null {
  if (!isLive(t)) return null;
  return `${trackingURL(trackingToken)}/stream`;
}

export async function fetchTracking(trackingToken: string): Promise<TrackingFetch> {
  try {
    const res = await fetch(trackingURL(trackingToken), { cache: "no-store" });
    if (res.status === 404) return { kind: "not_found" };
    if (!res.ok) return { kind: "failed" };
    return { kind: "ok", tracking: normalizeTracking(await res.json()) };
  } catch {
    return { kind: "failed" };
  }
}

/**
 * "Ya pagué": POST /public/orders/{trackingToken}/payment-claim, multipart con
 * la captura opcional en `file`. Responde el seguimiento actualizado.
 */
export async function claimPayment(trackingToken: string, file: Blob | null): Promise<ApiResult<Tracking>> {
  const form = new FormData();
  if (file) form.append("file", file, file instanceof File ? file.name : "captura");
  let res: Response;
  try {
    // Sin Content-Type: el navegador pone multipart con su boundary.
    res = await fetch(`${trackingURL(trackingToken)}/payment-claim`, {
      method: "POST",
      body: form,
      cache: "no-store",
    });
  } catch {
    return { kind: "network" };
  }
  const data = await readJSON(res);
  if (res.ok && data && typeof data === "object" && "status" in data) {
    return { kind: "ok", value: normalizeTracking(data) };
  }
  return { kind: "error", status: res.status, error: parseApiError(data, res.status) };
}

// Llamadas a la API de pedidos desde el navegador. Van por /api (el rewrite
// de Next.js las lleva a la API en Go).

import { parseApiError, type CreateOrderResult } from "./errors";
import type { CreateOrderRequest, CreateOrderResponse, OrderStatus, Tracking } from "./types";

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
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    // cuerpo vacío o no JSON
  }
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
 * Ruta del stream del seguimiento, o null si el pedido ya terminó (entregado,
 * cancelado o vencido): el servidor responde 404 a esos streams y, si se
 * conectara, la pantalla diría "Sin conexión" para siempre (contracts.md, sección 5).
 */
export function trackingStreamURL(trackingToken: string, status: OrderStatus): string | null {
  if (status === "delivered" || status === "cancelled" || status === "expired") return null;
  return `${trackingURL(trackingToken)}/stream`;
}

export async function fetchTracking(trackingToken: string): Promise<TrackingFetch> {
  try {
    const res = await fetch(trackingURL(trackingToken), { cache: "no-store" });
    if (res.status === 404) return { kind: "not_found" };
    if (!res.ok) return { kind: "failed" };
    return { kind: "ok", tracking: (await res.json()) as Tracking };
  } catch {
    return { kind: "failed" };
  }
}

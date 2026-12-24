// Pedidos que hizo este celular desde un QR, para volver a su seguimiento.
// Se guardan en localStorage, clave pqr:orders:v1:<qrToken>, los más recientes primero.

export const MAX_SAVED_ORDERS = 20;

export type SavedOrder = { trackingToken: string; number: number; createdAt: string };

export function ordersStorageKey(qrToken: string): string {
  return `pqr:orders:v1:${qrToken}`;
}

const TRACKING = /^[A-Za-z0-9_-]{8,128}$/;

/** Agrega (o sube al inicio) un pedido. */
export function addSavedOrder(list: SavedOrder[], order: SavedOrder): SavedOrder[] {
  return [order, ...list.filter((o) => o.trackingToken !== order.trackingToken)].slice(
    0,
    MAX_SAVED_ORDERS,
  );
}

/** Lee la lista guardada. Cualquier dato raro se descarta, nunca rompe la página. */
export function parseSavedOrders(raw: string | null): SavedOrder[] {
  if (!raw) return [];
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(data)) return [];
  const out: SavedOrder[] = [];
  for (const o of data) {
    if (!o || typeof o !== "object") continue;
    const { trackingToken, number, createdAt } = o as Record<string, unknown>;
    if (
      typeof trackingToken !== "string" ||
      !TRACKING.test(trackingToken) ||
      typeof number !== "number" ||
      !Number.isInteger(number) ||
      typeof createdAt !== "string" ||
      Number.isNaN(Date.parse(createdAt)) ||
      out.some((x) => x.trackingToken === trackingToken)
    ) {
      continue;
    }
    out.push({ trackingToken, number, createdAt });
    if (out.length === MAX_SAVED_ORDERS) break;
  }
  return out;
}

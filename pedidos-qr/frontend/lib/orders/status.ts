// Textos del seguimiento (contracts.md, sección 4). Deben quedar exactos.

import type { Tracking } from "./types";

export function statusText(t: Pick<Tracking, "status" | "number" | "point">): string {
  switch (t.status) {
    case "awaiting_payment":
      return `Paga en la caja. Muestra este número: ${t.number}`;
    case "received":
      return "Recibimos tu pedido";
    case "preparing":
      return "Estamos preparando tu pedido";
    case "ready":
      return t.point.fulfillment === "serve"
        ? `Tu pedido está listo. Te lo llevamos a ${t.point.label}`
        : `Tu pedido está listo. Pasa a recogerlo en ${t.point.label}`;
    case "delivered":
      return "Pedido entregado. ¡Gracias!";
    case "expired":
      return "Tu pedido venció porque no se pagó a tiempo";
    case "cancelled":
      return "El local canceló tu pedido";
    default:
      return "Estamos revisando tu pedido";
  }
}

/** Estados en los que el pedido ya no cambia más (salvo un pago tardío desde expired). */
export function isFinal(status: Tracking["status"]): boolean {
  return status === "delivered" || status === "cancelled";
}

/** Minutos que faltan para vencer, redondeando hacia arriba; 0 si ya pasó o la fecha es inválida. */
export function minutesLeft(expiresAt: string, nowMs: number): number {
  const end = Date.parse(expiresAt);
  if (Number.isNaN(end)) return 0;
  return Math.max(0, Math.ceil((end - nowMs) / 60_000));
}

export function minutesLeftText(minutes: number): string {
  if (minutes <= 0) return "El tiempo para pagar está por terminar.";
  return minutes === 1
    ? "Tienes 1 minuto para pagar."
    : `Tienes ${minutes} minutos para pagar.`;
}

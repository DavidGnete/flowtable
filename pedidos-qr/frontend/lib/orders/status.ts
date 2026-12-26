// Textos del seguimiento (contracts.md, secciones 4 y 6.3). Deben quedar exactos.

import type { Tracking } from "./types";

type StatusInput = Pick<Tracking, "status" | "number" | "point"> &
  Partial<Pick<Tracking, "paymentMethod" | "paymentClaimed" | "paid">>;

/** Esperando que el local revise un "Ya pagué" (también si venció después de avisar). */
function verifying(t: StatusInput): boolean {
  return (
    t.paymentMethod === "transfer" &&
    !t.paid &&
    t.paymentClaimed === true &&
    (t.status === "awaiting_payment" || t.status === "expired")
  );
}

export function statusText(t: StatusInput): string {
  if (verifying(t)) return "Estamos verificando tu pago";
  switch (t.status) {
    case "awaiting_payment":
      if (t.paymentMethod === "transfer") {
        return "Paga por transferencia";
      }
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

/** El pedido se ve como terminado (vencido sin "Ya pagué", o cancelado). */
export function looksEnded(t: StatusInput): boolean {
  if (t.status === "cancelled") return true;
  return t.status === "expired" && !verifying(t);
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

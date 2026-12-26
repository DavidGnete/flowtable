// Pasos del seguimiento y "qué sigue". Solo textos: el estado real lo decide
// la máquina de estados del servidor (internal/order/machine.go).

import type { OrderStatus, Tracking } from "./types";

export type ProgressStep = { status: OrderStatus; label: string };

type Input = Pick<Tracking, "status" | "number" | "point" | "paymentMethod"> &
  Partial<Pick<Tracking, "paymentClaimed" | "paid">> & {
    store: Pick<Tracking["store"], "hasPreparation">;
  };

/**
 * Pasos visibles del pedido y el índice del actual. Sin preparación, el
 * pedido pasa de recibido a listo. Vencido o cancelado no muestran pasos,
 * salvo un vencido con "Ya pagué" (sigue en el paso de pagar).
 */
export function orderProgress(t: Input): { steps: ProgressStep[]; current: number } | null {
  if (t.status === "cancelled") return null;
  if (t.status === "expired" && !(t.paymentClaimed && !t.paid)) return null;
  const steps: ProgressStep[] = [];
  if (t.paymentMethod === "counter" || t.paymentMethod === "transfer") {
    steps.push({ status: "awaiting_payment", label: "Pagar" });
  }
  steps.push({ status: "received", label: "Recibido" });
  if (t.store.hasPreparation) steps.push({ status: "preparing", label: "Preparando" });
  steps.push({ status: "ready", label: "Listo" });
  steps.push({ status: "delivered", label: "Entregado" });
  const current = steps.findIndex((s) => s.status === t.status);
  return { steps, current: Math.max(0, current) };
}

/** Qué sigue para la persona, en una frase. */
export function nextStepText(t: Input): string {
  const transfer = t.paymentMethod === "transfer";
  if (transfer && t.paymentClaimed && !t.paid && (t.status === "awaiting_payment" || t.status === "expired")) {
    return "El local está revisando que el dinero haya llegado. Te avisamos aquí, no necesitas recargar.";
  }
  switch (t.status) {
    case "awaiting_payment":
      return transfer
        ? "Cuando el local reciba tu transferencia, empieza con tu pedido."
        : "Cuando pagues, el local empieza con tu pedido.";
    case "received":
      return t.store.hasPreparation
        ? "En un momento empiezan a prepararlo."
        : "En un momento lo tienen listo.";
    case "preparing":
      return "Te avisamos aquí cuando esté listo. No necesitas recargar.";
    case "ready":
      return t.point.fulfillment === "serve"
        ? `Quédate en ${t.point.label}.`
        : `Muestra el número ${t.number} al recogerlo.`;
    case "delivered":
      return "Que lo disfrutes.";
    case "expired":
      return "Si aún lo quieres, haz el pedido de nuevo.";
    case "cancelled":
      return "Si tienes dudas, pregunta en la caja.";
    default:
      return "Te avisamos aquí cuando cambie.";
  }
}

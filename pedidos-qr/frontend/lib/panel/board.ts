// Reglas del tablero de caja (contracts.md, sección 2 y sección 4 "Caja").
// Solo deciden qué se muestra y qué botón aparece: el cambio de estado lo
// hace siempre el servidor con su máquina de estados.

import { formatCOP } from "@/lib/money";

import type { BoardOrder, OrderStatus } from "./types";

export type ColumnId = "due" | "new" | "prep" | "ready" | "deliver" | "done";

export type Column = {
  id: ColumnId;
  title: string;
  statuses: OrderStatus[];
  /** Token de color del panel (--p-*), siempre acompañado de texto. */
  tone: "due" | "new" | "prep" | "ready" | "muted";
};

/** Columnas del tablero según si el local prepara los pedidos. */
export function boardColumns(hasPreparation: boolean): Column[] {
  if (hasPreparation) {
    return [
      { id: "due", title: "Por cobrar", statuses: ["awaiting_payment"], tone: "due" },
      { id: "new", title: "Nuevos", statuses: ["received"], tone: "new" },
      { id: "prep", title: "Preparando", statuses: ["preparing"], tone: "prep" },
      { id: "ready", title: "Listos", statuses: ["ready"], tone: "ready" },
    ];
  }
  return [
    { id: "due", title: "Por cobrar", statuses: ["awaiting_payment"], tone: "due" },
    { id: "deliver", title: "Por entregar", statuses: ["received", "ready"], tone: "new" },
    { id: "done", title: "Entregados", statuses: ["delivered"], tone: "muted" },
  ];
}

/** Reparte los pedidos en columnas, en el orden en que llegaron. */
export function groupByColumn(
  orders: BoardOrder[],
  hasPreparation: boolean,
): { column: Column; orders: BoardOrder[] }[] {
  return boardColumns(hasPreparation).map((column) => ({
    column,
    orders: orders.filter((o) => column.statuses.includes(o.status)),
  }));
}

/** Entregados recientes que no tienen columna propia (local con preparación). */
export function deliveredOutsideColumns(
  orders: BoardOrder[],
  hasPreparation: boolean,
): BoardOrder[] {
  return hasPreparation ? orders.filter((o) => o.status === "delivered") : [];
}

export type PrimaryAction =
  | { kind: "confirm-cash"; label: string }
  | { kind: "transition"; to: OrderStatus; label: string };

/** El botón grande que avanza el pedido. null si no hay nada que hacer. */
export function primaryAction(order: BoardOrder, hasPreparation: boolean): PrimaryAction | null {
  switch (order.status) {
    case "awaiting_payment":
    case "expired":
      if (order.paymentMethod === "counter" && !order.paid) {
        return { kind: "confirm-cash", label: `Confirmar pago · ${formatCOP(order.totalCents)}` };
      }
      return null;
    case "received":
      return hasPreparation
        ? { kind: "transition", to: "preparing", label: "Empezar a preparar" }
        : { kind: "transition", to: "delivered", label: "Entregar" };
    case "preparing":
      return { kind: "transition", to: "ready", label: "Marcar listo" };
    case "ready":
      return { kind: "transition", to: "delivered", label: "Entregar" };
    default:
      return null;
  }
}

/** Se puede cancelar desde el menú secundario. */
export function canCancel(status: OrderStatus): boolean {
  return ["awaiting_payment", "received", "preparing", "ready"].includes(status);
}

/** Cancelar un pedido ya pagado (en curso) exige motivo. */
export function cancelNeedsReason(status: OrderStatus): boolean {
  return status === "received" || status === "preparing" || status === "ready";
}

/** Diferencia entre el reloj del servidor y el del navegador, en ms. */
export function clockOffset(serverTime: string, clientNow: number): number {
  const server = Date.parse(serverTime);
  return Number.isNaN(server) ? 0 : server - clientNow;
}

/** Minutos completos desde `since`, con la hora corregida del servidor. Nunca negativo. */
export function minutesSince(since: string, clientNow: number, offsetMs: number): number {
  const t = Date.parse(since);
  if (Number.isNaN(t)) return 0;
  return Math.max(0, Math.floor((clientNow + offsetMs - t) / 60000));
}

/** Minutos que faltan hasta `until` (redondeado hacia arriba). Nunca negativo. */
export function minutesUntil(until: string, clientNow: number, offsetMs: number): number {
  const t = Date.parse(until);
  if (Number.isNaN(t)) return 0;
  return Math.max(0, Math.ceil((t - clientNow - offsetMs) / 60000));
}

/** "Hace 1 min", "Hace 12 min", "Ahora". */
export function elapsedLabel(minutes: number): string {
  return minutes < 1 ? "Ahora" : `Hace ${minutes} min`;
}

/**
 * Dato más grande de la tarjeta: el punto ("Mesa 7"). Si el QR es del local
 * completo, el número del pedido.
 */
export function cardHeadline(order: BoardOrder): { title: string; subtitle: string } {
  if (order.pointKind === "storefront") {
    return { title: `#${order.number}`, subtitle: order.pointLabel };
  }
  return { title: order.pointLabel, subtitle: `Pedido #${order.number}` };
}

/** IDs que aparecen en `orders` y no estaban en `known`: pedidos que acaban de entrar. */
export function newOrderIds(known: ReadonlySet<string>, orders: BoardOrder[]): string[] {
  return orders.filter((o) => !known.has(o.id)).map((o) => o.id);
}

// Reglas del tablero de caja (contracts.md, sección 2 y sección 4 "Caja").
// Solo deciden qué se muestra y qué botón aparece: el cambio de estado lo
// hace siempre el servidor con su máquina de estados.

import { formatCOP } from "@/lib/money";

import type { Board, BoardOrder, DuplicateKind, OrderStatus, Proof } from "./types";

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
  // "Por cobrar" también muestra los vencidos que dicen "Ya pagué" (el tablero
  // solo los trae en ese caso): la caja puede confirmarlos como pago tardío.
  if (hasPreparation) {
    return [
      { id: "due", title: "Por cobrar", statuses: ["awaiting_payment", "expired"], tone: "due" },
      { id: "new", title: "Nuevos", statuses: ["received"], tone: "new" },
      { id: "prep", title: "Preparando", statuses: ["preparing"], tone: "prep" },
      { id: "ready", title: "Listos", statuses: ["ready"], tone: "ready" },
    ];
  }
  return [
    { id: "due", title: "Por cobrar", statuses: ["awaiting_payment", "expired"], tone: "due" },
    { id: "deliver", title: "Por entregar", statuses: ["received", "ready"], tone: "new" },
    { id: "done", title: "Entregados", statuses: ["delivered"], tone: "muted" },
  ];
}

/** Entregado y sin pagar: va aparte, en "Entregados sin pagar", hasta que se cobre o se cierre. */
export function isDeliveredUnpaid(order: BoardOrder): boolean {
  return order.status === "delivered" && !order.paid;
}

/** Reparte los pedidos en columnas, en el orden en que llegaron. Los entregados sin pagar van aparte. */
export function groupByColumn(
  orders: BoardOrder[],
  hasPreparation: boolean,
): { column: Column; orders: BoardOrder[] }[] {
  return boardColumns(hasPreparation).map((column) => ({
    column,
    orders: orders.filter((o) => column.statuses.includes(o.status) && !isDeliveredUnpaid(o)),
  }));
}

/** Entregados (y pagados) recientes que no tienen columna propia (local con preparación). */
export function deliveredOutsideColumns(
  orders: BoardOrder[],
  hasPreparation: boolean,
): BoardOrder[] {
  return hasPreparation ? orders.filter((o) => o.status === "delivered" && o.paid) : [];
}

/** Entregados sin pagar, el más antiguo primero (como llegan del servidor). */
export function deliveredUnpaid(orders: BoardOrder[]): BoardOrder[] {
  return orders.filter(isDeliveredUnpaid);
}

/** Pagos que una persona del local puede confirmar (en línea lo confirma la pasarela). */
function payableByHand(order: BoardOrder): boolean {
  return !order.paid && (order.paymentMethod === "counter" || order.paymentMethod === "transfer");
}

export type PrimaryAction =
  | { kind: "confirm-payment"; label: string }
  | { kind: "transition"; to: OrderStatus; label: string };

/** El botón grande que avanza el pedido. null si no hay nada que hacer. */
export function primaryAction(order: BoardOrder, hasPreparation: boolean): PrimaryAction | null {
  const total = formatCOP(order.totalCents);
  switch (order.status) {
    case "awaiting_payment":
    case "expired":
      if (!payableByHand(order)) return null;
      // En caja el cliente paga ahí mismo; por transferencia, la caja revisa su app del banco.
      return order.paymentMethod === "counter"
        ? { kind: "confirm-payment", label: `Confirmar pago · ${total}` }
        : { kind: "confirm-payment", label: `Pago recibido · ${total}` };
    case "received":
      return hasPreparation
        ? { kind: "transition", to: "preparing", label: "Empezar a preparar" }
        : { kind: "transition", to: "delivered", label: "Entregar" };
    case "preparing":
      return { kind: "transition", to: "ready", label: "Marcar listo" };
    case "ready":
      return { kind: "transition", to: "delivered", label: "Entregar" };
    case "delivered":
      return payableByHand(order) ? { kind: "confirm-payment", label: `Pago recibido · ${total}` } : null;
    default:
      return null;
  }
}

export type SecondaryAction =
  | { kind: "reject-payment"; label: string }
  | { kind: "accept-unpaid"; label: string }
  | { kind: "confirm-payment"; label: string };

/**
 * Botones de pago que acompañan al principal, en este orden: "No llegó",
 * "Preparar sin pago" y "Pago recibido" (este último cuando el pedido ya
 * avanza sin pagar y el botón grande es el de preparar o entregar).
 */
export function secondaryActions(order: BoardOrder, prepareBeforePayment: boolean): SecondaryAction[] {
  const out: SecondaryAction[] = [];
  if (order.paid || order.status === "cancelled") return out;
  if (order.paymentMethod === "transfer" && order.paymentClaimed) {
    out.push({ kind: "reject-payment", label: "No llegó" });
  }
  if (order.status === "awaiting_payment" && prepareBeforePayment && payableByHand(order)) {
    out.push({ kind: "accept-unpaid", label: "Preparar sin pago" });
  }
  if (["received", "preparing", "ready"].includes(order.status) && payableByHand(order)) {
    out.push({ kind: "confirm-payment", label: `Pago recibido · ${formatCOP(order.totalCents)}` });
  }
  return out;
}

/** Se puede cancelar desde el menú secundario. */
export function canCancel(status: OrderStatus): boolean {
  return ["awaiting_payment", "received", "preparing", "ready"].includes(status);
}

/** Cancelar un pedido en curso exige motivo. */
export function cancelNeedsReason(status: OrderStatus): boolean {
  return status === "received" || status === "preparing" || status === "ready";
}

export type CancelOption = {
  /** Texto del menú: "Cancelar pedido" o "No pagó". */
  label: string;
  needsReason: boolean;
  /** Motivo sugerido para el campo. */
  defaultReason: string;
};

/** Qué ofrece el menú secundario de la tarjeta. null si no se puede cerrar. */
export function cancelOption(order: BoardOrder): CancelOption | null {
  if (isDeliveredUnpaid(order) && payableByHand(order)) {
    return { label: "No pagó", needsReason: true, defaultReason: "No pagó" };
  }
  if (!canCancel(order.status)) return null;
  return { label: "Cancelar pedido", needsReason: cancelNeedsReason(order.status), defaultReason: "" };
}

export type PaymentBadge = { label: string; tone: "neutral" | "due" | "new" | "ready" | "alert" };

const methodLabel: Record<BoardOrder["paymentMethod"], string> = {
  counter: "Efectivo",
  transfer: "Transferencia",
  online: "En línea",
};

/** Insignias de pago de la tarjeta: medio, y si está pagado, por verificar o sin pagar. */
export function paymentBadges(order: BoardOrder): PaymentBadge[] {
  const out: PaymentBadge[] = [{ label: methodLabel[order.paymentMethod] ?? "Pago", tone: "neutral" }];
  if (order.paid) out.push({ label: "Pagado", tone: "ready" });
  else if (order.paymentClaimed) out.push({ label: "Ya pagó · por verificar", tone: "new" });
  else if (order.status === "awaiting_payment" || order.status === "expired") {
    out.push({ label: "Por cobrar", tone: "due" });
  } else out.push({ label: "Sin pagar", tone: "alert" });
  return out;
}

/**
 * Marca de "Ya pagué" de cada pedido: cambia cuando el cliente reclama el pago
 * o sube otra captura. null si no hay nada por revisar.
 */
export function claimMark(order: BoardOrder): string | null {
  if (order.paid || !order.paymentClaimed) return null;
  return `${order.id}:${order.proofs[0]?.id ?? ""}`;
}

/** IDs de pedidos con un "Ya pagué" (o una captura) que no estaba en `known`. */
export function newClaimIds(known: ReadonlySet<string>, orders: BoardOrder[]): string[] {
  const out: string[] = [];
  for (const o of orders) {
    const mark = claimMark(o);
    if (mark && !known.has(mark)) out.push(o.id);
  }
  return out;
}

/** Todas las marcas de "Ya pagué" del tablero (para comparar en la siguiente recarga). */
export function claimMarks(orders: BoardOrder[]): Set<string> {
  const out = new Set<string>();
  for (const o of orders) {
    const mark = claimMark(o);
    if (mark) out.add(mark);
  }
  return out;
}

/**
 * Pedidos sin pagar que seguro se descartan de un punto: en caja, o por
 * transferencia sin "Ya pagué". El servidor también descarta los "Ya pagué"
 * de más de 30 minutos (contracts.md §6.4), pero el tablero no trae esa hora:
 * esta cuenta es el mínimo.
 */
export function isDiscardable(order: BoardOrder): boolean {
  if (order.status !== "awaiting_payment" || order.paid) return false;
  return order.paymentMethod === "counter" || (order.paymentMethod === "transfer" && !order.paymentClaimed);
}

/** Texto de confirmación de "Descartar pendientes" (contracts.md §6.4 punto 3). */
export const DISCARD_CONFIRM_TEXT =
  "Se cancelan los pedidos sin pagar de este punto, incluidos los que dijeron “Ya pagué” hace más de 30 minutos.";

export type DuplicateWarning = {
  kind: DuplicateKind;
  /** Número del otro pedido con la misma captura. */
  number: number;
  /** exact: aviso fuerte; similar: aviso suave. */
  text: string;
};

/** Texto del aviso de una captura repetida (contracts.md §6.4 punto 5). */
export function duplicateText(kind: DuplicateKind, number: number): string {
  return kind === "exact"
    ? `Esta captura es igual a la del Pedido ${number}`
    : `Se parece a la del Pedido ${number}. Revisa el monto y la hora.`;
}

/**
 * El aviso más fuerte entre las capturas del pedido: una `exact` gana sobre
 * una `similar`; entre iguales, la más nueva (la lista viene más nueva primero).
 * null si ninguna se repite.
 */
export function duplicateWarning(proofs: Proof[]): DuplicateWarning | null {
  let best: DuplicateWarning | null = null;
  for (const raw of proofs) {
    const p = normalizeProof(raw);
    if (p.duplicateKind === null || p.duplicateOfNumber === null) continue;
    if (best === null || (best.kind === "similar" && p.duplicateKind === "exact")) {
      best = { kind: p.duplicateKind, number: p.duplicateOfNumber, text: duplicateText(p.duplicateKind, p.duplicateOfNumber) };
    }
  }
  return best;
}

/**
 * La captura más nueva que la caja tiene en pantalla, para "No llegó"
 * (`latestProofId`, contracts.md §6.4 punto 4). null si no hay ninguna.
 */
export function latestProofId(proofs: readonly Proof[]): string | null {
  let latest: Proof | null = null;
  let latestAt = -Infinity;
  for (const p of proofs) {
    const t = Date.parse(p.createdAt);
    const at = Number.isNaN(t) ? -Infinity : t;
    // Empate o sin fecha: gana la primera (la API las manda más nueva primero).
    if (latest === null || at > latestAt) {
      latest = p;
      latestAt = at;
    }
  }
  return latest?.id ?? null;
}

/**
 * Completa `duplicateKind` si no llega: con número y sin tipo, `similar` (el
 * aviso suave, sin afirmar que es la misma imagen). Sin número no hay aviso.
 */
export function normalizeProof(p: Proof): Proof {
  const number = typeof p.duplicateOfNumber === "number" ? p.duplicateOfNumber : null;
  let kind: DuplicateKind | null = p.duplicateKind === "exact" || p.duplicateKind === "similar" ? p.duplicateKind : null;
  if (number === null) kind = null;
  else if (kind === null) kind = "similar";
  return { ...p, duplicateOfNumber: number, duplicateKind: kind };
}

/** Completa los campos de un pedido que una API anterior podría no mandar. */
export function normalizeBoardOrder(o: BoardOrder): BoardOrder {
  return {
    ...o,
    paymentClaimed: o.paymentClaimed ?? false,
    proofs: (o.proofs ?? []).map(normalizeProof),
  };
}

/** Completa los campos que una API anterior podría no mandar. */
export function normalizeBoard(b: Board): Board {
  return {
    ...b,
    prepareBeforePayment: b.prepareBeforePayment ?? false,
    orders: (b.orders ?? []).map(normalizeBoardOrder),
  };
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

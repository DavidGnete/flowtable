// El seguimiento tal como lo manda la API, con valores seguros si falta algún
// campo de pagos (contracts.md §6.2). Sirve también mientras una API anterior
// no los mande: antes de la fase de pagos, todo pedido recibido ya estaba pagado.

import type { OrderStatus, Tracking, TransferInfo } from "./types";

const PAID_BEFORE_PAYMENTS: ReadonlySet<OrderStatus> = new Set(["received", "preparing", "ready", "delivered"]);

function transferInfo(v: unknown): TransferInfo | null {
  if (!v || typeof v !== "object") return null;
  const t = v as Partial<TransferInfo>;
  if (typeof t.reference !== "string" || !Array.isArray(t.methods)) return null;
  return {
    reference: t.reference,
    methods: t.methods.filter(
      (m) => m && typeof m.accountNumber === "string" && typeof m.provider === "string",
    ),
  };
}

/** Máximo de "Ya pagué" por pedido (contracts.md §6.4). */
export const MAX_CLAIMS = 3;

/** Si la API no manda claimsLeft (versión anterior), no se bloquea nada. */
function claimsLeft(v: unknown): number {
  if (typeof v !== "number" || !Number.isFinite(v)) return MAX_CLAIMS;
  return Math.min(MAX_CLAIMS, Math.max(0, Math.floor(v)));
}

export function normalizeTracking(raw: unknown): Tracking {
  const t = raw as Tracking & Partial<Record<keyof Tracking, unknown>>;
  const rejection = t.paymentRejection as Tracking["paymentRejection"] | undefined;
  return {
    ...t,
    paid: typeof t.paid === "boolean" ? t.paid : PAID_BEFORE_PAYMENTS.has(t.status),
    paymentClaimed: t.paymentClaimed === true,
    paymentRejection:
      rejection && typeof rejection.reason === "string"
        ? { reason: rejection.reason, at: typeof rejection.at === "string" ? rejection.at : "" }
        : null,
    proofsLeft: typeof t.proofsLeft === "number" ? Math.max(0, t.proofsLeft) : 0,
    claimsLeft: claimsLeft(t.claimsLeft),
    transfer: transferInfo(t.transfer),
  };
}

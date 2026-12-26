// Checkout del cliente: propina estimada, validación y cuerpo de POST /public/orders.
// El navegador solo estima: el total que vale es el que devuelve el servidor (regla 2).

import type { CartLine } from "@/lib/cart/cart";

import type { CheckoutPaymentMethod, CreateOrderRequest, TipRequest } from "./types";

export const MAX_NAME = 40;
export const MAX_ORDER_NOTES = 140;
/** Porcentajes que se ofrecen en pantalla (el servidor acepta 5, 10 y 15). */
export const TIP_PERCENTS = [5, 10] as const;

/** Lo que eligió la persona en pantalla. `pesos` es el texto del campo "Otro valor". */
export type TipChoice =
  | { kind: "none" }
  | { kind: "percent"; percent: number }
  | { kind: "amount"; pesos: string };

/** Múltiplo de 100 centavos más cercano a n/d, mitades hacia arriba (igual que el servidor). */
export function roundPeso(n: number, d: number): number {
  return Math.floor((n + 50 * d) / (100 * d)) * 100;
}

/** "12.000" o "$12000" → 1_200_000 centavos. null si está vacío o no es un número. */
export function pesosToCents(text: string): number | null {
  const digits = text.replace(/[^\d]/g, "");
  if (digits === "" || digits.length > 9) return null;
  return Number(digits) * 100;
}

export type TipEstimate = { ok: true; tipCents: number } | { ok: false; message: string };

/** Propina estimada en centavos, o por qué no es válida. */
export function estimateTip(subtotalCents: number, tip: TipChoice): TipEstimate {
  switch (tip.kind) {
    case "none":
      return { ok: true, tipCents: 0 };
    case "percent":
      return { ok: true, tipCents: roundPeso(subtotalCents * tip.percent, 100) };
    case "amount": {
      const cents = pesosToCents(tip.pesos);
      if (cents === null) return { ok: false, message: "Escribe el valor de la propina en pesos." };
      if (cents > subtotalCents) {
        return { ok: false, message: "La propina no puede ser mayor que el valor de tus productos." };
      }
      return { ok: true, tipCents: cents };
    }
  }
}

/** Mensaje si el nombre no sirve; null si está bien. */
export function nameError(name: string): string | null {
  const n = name.trim();
  if (n.length === 0) return "Escribe tu nombre para que te llamen cuando esté listo.";
  if ([...n].length > MAX_NAME) return `Tu nombre puede tener hasta ${MAX_NAME} caracteres.`;
  return null;
}

function tipRequest(tip: TipChoice, tipCents: number): TipRequest {
  if (tip.kind === "percent") return { kind: "percent", percent: tip.percent };
  if (tip.kind === "amount" && tipCents > 0) return { kind: "amount", amountCents: tipCents };
  return { kind: "none" };
}

/** Cuerpo del pedido: solo IDs, cantidades y notas; nunca precios. */
export function buildOrderRequest(input: {
  qrToken: string;
  customerName: string;
  tip: TipChoice;
  tipCents: number;
  notes: string;
  lines: CartLine[];
  /** Pago en caja si no se indica. */
  paymentMethod?: CheckoutPaymentMethod;
}): CreateOrderRequest {
  return {
    qrToken: input.qrToken,
    customerName: input.customerName.trim(),
    paymentMethod: input.paymentMethod ?? "counter",
    tip: tipRequest(input.tip, input.tipCents),
    notes: input.notes.trim().slice(0, MAX_ORDER_NOTES),
    items: input.lines.map((l) => ({
      productId: l.productId,
      modifierIds: [...l.modifierIds],
      quantity: l.quantity,
      notes: l.notes,
    })),
  };
}

/**
 * Llave de idempotencia (UUID v4). crypto.randomUUID solo existe en
 * contextos seguros (HTTPS o localhost); un celular en la red local entra por
 * http://192.168…, así que se arma con getRandomValues si hace falta.
 */
export function newIdempotencyKey(c: Pick<Crypto, "getRandomValues"> & Partial<Crypto> = crypto): string {
  if (typeof c.randomUUID === "function") return c.randomUUID();
  const b = c.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

// Pago por transferencia en el lado del cliente (contracts.md §6.3): qué
// bloque de pago mostrar, cómo elegir el medio en el checkout y textos de las
// cuentas. Solo decide qué se ve: el pago lo confirma una persona del local
// (regla 3), nunca la captura ni el navegador.

import type { PublicStore } from "@/lib/catalog/types";

import type {
  CheckoutPaymentMethod,
  OrderStatus,
  TransferAccountType,
  TransferProvider,
  Tracking,
} from "./types";

// ---------- Checkout ----------

/** Medios que el cliente puede elegir al pedir, en el orden en que se muestran. */
export function checkoutMethods(
  store: Pick<PublicStore, "acceptsCounter" | "acceptsTransfer">,
): CheckoutPaymentMethod[] {
  const out: CheckoutPaymentMethod[] = [];
  if (store.acceptsCounter) out.push("counter");
  if (store.acceptsTransfer) out.push("transfer");
  return out;
}

/**
 * El medio que vale: lo que eligió la persona si sigue disponible; si no, el
 * primero que acepte el local. null si el local no acepta ninguno.
 */
export function resolveCheckoutMethod(
  available: CheckoutPaymentMethod[],
  chosen: CheckoutPaymentMethod | null,
): CheckoutPaymentMethod | null {
  if (chosen && available.includes(chosen)) return chosen;
  return available[0] ?? null;
}

export const CHECKOUT_METHOD_LABEL: Record<CheckoutPaymentMethod, string> = {
  counter: "Pagar en caja",
  transfer: "Transferencia",
};

export const CHECKOUT_METHOD_HINT: Record<CheckoutPaymentMethod, string> = {
  counter: "Muestra tu número en la caja",
  transfer: "Bancolombia, Nequi, Nu",
};

/** Texto del botón de pedir: "Pedir y pagar por transferencia · $45.000". */
export function submitLabel(method: CheckoutPaymentMethod, total: string): string {
  return method === "transfer"
    ? `Pedir y pagar por transferencia · ${total}`
    : `Pedir y pagar en caja · ${total}`;
}

/** Frase bajo el total del checkout. */
export function checkoutPayHint(method: CheckoutPaymentMethod): string {
  return method === "transfer"
    ? "Al pedir te mostramos a qué cuenta transferir."
    : "Pagas en la caja. Allí te confirman el total.";
}

// ---------- Seguimiento ----------

type PaymentInput = Pick<
  Tracking,
  "status" | "paymentMethod" | "paid" | "paymentClaimed" | "paymentRejection" | "proofsLeft" | "claimsLeft"
>;

const IN_PROGRESS: ReadonlySet<OrderStatus> = new Set(["received", "preparing", "ready", "delivered"]);

/**
 * Qué bloque de pago se ve en el seguimiento.
 * - `none`: nada (ya pagó, cancelado, en línea, o caja esperando pago: eso ya lo dice el estado).
 * - `counter-later`: el local prepara sin pago y se paga en la caja al final.
 * - `transfer`: datos para transferir y "Ya pagué". `later` = el pedido ya
 *   avanza sin pago (bloque "Pendiente de pago").
 * - `verifying`: dijo "Ya pagué"; el local está revisando.
 * - `late-claim`: venció sin "Ya pagué"; si ya transfirió puede avisar.
 *
 * `atCounter`: ya no le quedan "Ya pagué" (`claimsLeft = 0`, contracts.md
 * §6.4). Se ocultan "Ya pagué" y "Subir otra captura" y se muestra
 * {@link AT_COUNTER_TEXT}.
 */
export type PaymentPanel =
  | { kind: "none" }
  | { kind: "counter-later" }
  | { kind: "transfer"; later: boolean; rejection: { reason: string } | null; atCounter: boolean }
  | { kind: "verifying"; later: boolean; canUploadMore: boolean; atCounter: boolean }
  | { kind: "late-claim"; atCounter: boolean };

/** Lo que se ve en vez de "Ya pagué" cuando ya no le quedan avisos. */
export const AT_COUNTER_TEXT = "Acércate a la caja para resolver tu pago";

export function paymentPanel(t: PaymentInput): PaymentPanel {
  if (t.paid || t.status === "cancelled") return { kind: "none" };
  const later = IN_PROGRESS.has(t.status);

  if (t.paymentMethod === "counter") return later ? { kind: "counter-later" } : { kind: "none" };
  if (t.paymentMethod !== "transfer") return { kind: "none" };

  // Subir otra captura también cuenta como un "Ya pagué".
  const atCounter = t.claimsLeft <= 0;
  if (t.paymentClaimed) {
    return { kind: "verifying", later, canUploadMore: !atCounter && t.proofsLeft > 0, atCounter };
  }
  if (t.status === "expired") return { kind: "late-claim", atCounter };
  return {
    kind: "transfer",
    later,
    rejection: t.paymentRejection ? { reason: t.paymentRejection.reason } : null,
    atCounter,
  };
}

/** Muestra la cuenta regresiva para pagar: solo esperando pago y sin "Ya pagué". */
export function showsCountdown(t: Pick<Tracking, "status" | "paymentClaimed">): boolean {
  return t.status === "awaiting_payment" && !t.paymentClaimed;
}

/**
 * El seguimiento todavía puede cambiar y vale la pena seguirlo en vivo. El
 * servidor responde 404 al stream en los demás casos (contracts.md §5 y §6.2).
 */
export function isLive(t: Pick<Tracking, "status" | "paid" | "paymentClaimed">): boolean {
  if (t.status === "cancelled") return false;
  if (t.status === "delivered") return !t.paid;
  if (t.status === "expired") return t.paymentClaimed;
  return true;
}

// ---------- Cuentas ----------

export const PROVIDER_NAME: Record<TransferProvider, string> = {
  bancolombia: "Bancolombia",
  nequi: "Nequi",
  nu: "Nu",
};

export const ACCOUNT_TYPE_TEXT: Record<TransferAccountType, string> = {
  savings: "Cuenta de ahorros",
  checking: "Cuenta corriente",
  phone: "Número de celular",
  key: "Llave Bre-B",
};

export function providerName(p: string): string {
  return PROVIDER_NAME[p as TransferProvider] ?? p;
}

export function accountTypeText(t: string): string {
  return ACCOUNT_TYPE_TEXT[t as TransferAccountType] ?? "Cuenta";
}

/** Valor para pegar en la app del banco: solo dígitos de pesos ("45000"). */
export function amountToCopy(cents: number): string {
  return String(Math.round(cents / 100));
}

/**
 * Número para leer en pantalla: el celular como "300 123 4567"; cuentas y
 * llaves tal cual (cada banco las escribe distinto). Copiar usa el original.
 */
export function displayAccountNumber(type: string, n: string): string {
  if (type === "phone" && /^\d{10}$/.test(n)) return `${n.slice(0, 3)} ${n.slice(3, 6)} ${n.slice(6)}`;
  return n;
}

// ---------- Captura ----------

/** Igual que media.MaxUploadBytes en el servidor. */
export const MAX_PROOF_BYTES = 5 * 1024 * 1024;

/** Mensaje si el archivo no sirve como captura; null si se puede enviar. */
export function proofFileProblem(file: { type: string; size: number }): string | null {
  if (!file.type.startsWith("image/")) return "Elige una imagen (la captura de tu pago).";
  if (file.size > MAX_PROOF_BYTES) {
    return "Esa imagen pesa más de 5 MB. Toma una captura de pantalla y súbela.";
  }
  if (file.size === 0) return "Esa imagen está vacía. Elige otra.";
  return null;
}

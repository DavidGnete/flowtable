// Respuestas de la API de pedidos traducidas a algo que el cliente entienda.

import type { ApiError, CreateOrderResponse } from "./types";

/** Resultado de una llamada: ok, error con código, o sin conexión. */
export type ApiResult<T> =
  | { kind: "ok"; value: T }
  | { kind: "error"; status: number; error: ApiError }
  | { kind: "network" };

export type CreateOrderResult =
  | { kind: "ok"; order: CreateOrderResponse }
  | { kind: "error"; status: number; error: ApiError }
  | { kind: "network" };

export type CheckoutProblem = {
  message: string;
  /** Productos que ya no se pueden pedir (PRODUCT_UNAVAILABLE). */
  unavailableProductIds: string[];
  /** El catálogo cambió (local cerrado, opciones): conviene volver a pedirlo. */
  refreshCatalog: boolean;
};

const messages: Record<string, string> = {
  QR_NOT_FOUND: "Este código QR ya no funciona. Pide ayuda a alguien del local.",
  STORE_CLOSED: "El local está cerrado y no está recibiendo pedidos en este momento.",
  PAYMENT_METHOD_UNAVAILABLE:
    "Este local no está recibiendo esa forma de pago por ahora. Elige otra o pide ayuda a alguien del local.",
  PRODUCT_UNAVAILABLE:
    "Algunos productos de tu pedido ya no están disponibles. Quítalos para poder pedir.",
  INVALID_ITEMS:
    "Algunas opciones de tu pedido ya no están disponibles. Revisa tu pedido e intenta de nuevo.",
  TIPS_DISABLED: "Este local no recibe propina. Elige “Sin propina” e intenta de nuevo.",
  RATE_LIMITED: "Se hicieron muchos pedidos seguidos. Espera un minuto e intenta de nuevo.",
  TOO_MANY_PENDING: "Hay demasiados pedidos sin pagar en esta mesa. Pide ayuda en la caja.",
};

const NETWORK =
  "No pudimos enviar tu pedido. Revisa tu conexión a internet e intenta de nuevo.";
const GENERIC = "No pudimos enviar tu pedido. Intenta de nuevo en unos segundos.";

function productIds(details: Record<string, unknown> | undefined): string[] {
  const ids = details?.productIds;
  return Array.isArray(ids) ? ids.filter((x): x is string => typeof x === "string") : [];
}

export function describeProblem(result: Exclude<CreateOrderResult, { kind: "ok" }>): CheckoutProblem {
  if (result.kind === "network") {
    return { message: NETWORK, unavailableProductIds: [], refreshCatalog: false };
  }
  const { code, details } = result.error;
  const status = result.status;
  return {
    message:
      messages[code] ?? (status === 429 ? messages.RATE_LIMITED : GENERIC),
    unavailableProductIds: code === "PRODUCT_UNAVAILABLE" ? productIds(details) : [],
    refreshCatalog: code === "STORE_CLOSED" || code === "INVALID_ITEMS" || code === "PAYMENT_METHOD_UNAVAILABLE",
  };
}

// "Ya pagué" (POST /public/orders/{trackingToken}/payment-claim, contracts.md §6.2).
const claimMessages: Record<string, string> = {
  NOT_TRANSFER: "Este pedido se paga en la caja. Muestra tu número allí.",
  ALREADY_PAID: "El local ya confirmó tu pago. No tienes que hacer nada más.",
  ORDER_CLOSED: "Este pedido ya está cerrado. Si pagaste, pregunta en la caja.",
  ORDER_NOT_FOUND: "No encontramos este pedido. Pregunta en la caja.",
  CLAIM_LIMIT: "Ya avisaste tu pago varias veces. Acércate a la caja.",
  PROOF_LIMIT: "Ya subiste 3 capturas, el máximo. Si el local no encuentra tu pago, pregunta en la caja.",
  INVALID_IMAGE: "No pudimos leer esa imagen. Sube la captura en JPG o PNG.",
  IMAGE_TOO_LARGE: "Esa imagen pesa más de 5 MB. Toma una captura de pantalla y súbela.",
  IMAGE_TOO_MANY_PIXELS: "Esa imagen es demasiado grande. Usa una captura de pantalla.",
  BUSY: "Estamos recibiendo muchas capturas. Intenta de nuevo en unos segundos.",
  RATE_LIMITED: "Lo intentaste muchas veces seguidas. Espera un minuto e intenta de nuevo.",
};

const CLAIM_NETWORK = "No pudimos avisarle al local. Revisa tu conexión e intenta de nuevo.";
const CLAIM_GENERIC = "No pudimos avisarle al local. Intenta de nuevo en unos segundos.";

/** Mensaje para un "Ya pagué" que falló. `refresh`: el pedido cambió; conviene volver a pedirlo. */
export function describeClaimProblem(result: { kind: "network" } | { kind: "error"; status: number; error: ApiError }): {
  message: string;
  refresh: boolean;
} {
  if (result.kind === "network") return { message: CLAIM_NETWORK, refresh: false };
  const { code } = result.error;
  const message =
    claimMessages[code] ??
    (result.status === 429
      ? claimMessages.RATE_LIMITED
      : result.status === 413
        ? claimMessages.IMAGE_TOO_LARGE
        : result.status === 503
          ? claimMessages.BUSY
          : CLAIM_GENERIC);
  return {
    message,
    refresh: ["ALREADY_PAID", "ORDER_CLOSED", "NOT_TRANSFER", "PROOF_LIMIT", "CLAIM_LIMIT"].includes(code),
  };
}

/** Lee {"error": {...}} de una respuesta; si no viene, arma uno genérico. */
export function parseApiError(body: unknown, status: number): ApiError {
  if (body && typeof body === "object" && "error" in body) {
    const e = (body as { error: unknown }).error;
    if (e && typeof e === "object" && typeof (e as ApiError).code === "string") {
      const { code, message, details } = e as ApiError;
      return {
        code,
        message: typeof message === "string" ? message : "",
        details: details && typeof details === "object" ? details : undefined,
      };
    }
  }
  return { code: status === 429 ? "RATE_LIMITED" : `HTTP_${status}`, message: "" };
}

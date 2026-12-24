// Respuestas de POST /public/orders traducidas a algo que el cliente entienda.

import type { ApiError, CreateOrderResponse } from "./types";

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
    "Este local no está recibiendo pagos en caja por ahora. Pide ayuda a alguien del local.",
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

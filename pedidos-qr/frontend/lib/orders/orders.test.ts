import { describe, expect, it } from "vitest";

import { addLine, EMPTY_CART } from "@/lib/cart/cart";

import {
  buildOrderRequest,
  estimateTip,
  nameError,
  newIdempotencyKey,
  pesosToCents,
  roundPeso,
} from "./checkout";
import { trackingStreamURL } from "./api";
import { describeProblem, parseApiError } from "./errors";
import {
  addSavedOrder,
  MAX_SAVED_ORDERS,
  ordersStorageKey,
  parseSavedOrders,
  type SavedOrder,
} from "./saved";
import { minutesLeft, minutesLeftText, statusText } from "./status";
import type { Tracking } from "./types";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe("propina estimada", () => {
  it("redondea al peso como el servidor (mitades hacia arriba)", () => {
    expect(roundPeso(150, 1)).toBe(200);
    expect(roundPeso(149, 1)).toBe(100);
    expect(roundPeso(5_400_000 * 10, 100)).toBe(540_000);
  });

  it("calcula el porcentaje sobre el subtotal", () => {
    expect(estimateTip(6_200_000, { kind: "percent", percent: 10 })).toEqual({
      ok: true,
      tipCents: 620_000,
    });
    // 5 % de $12.345 = $617,25 → $617
    expect(estimateTip(1_234_500, { kind: "percent", percent: 5 })).toEqual({
      ok: true,
      tipCents: 61_700,
    });
    expect(estimateTip(1_234_500, { kind: "none" })).toEqual({ ok: true, tipCents: 0 });
  });

  it("convierte otro valor de pesos a centavos múltiplos de 100", () => {
    expect(pesosToCents("3000")).toBe(300_000);
    expect(pesosToCents("$3.000")).toBe(300_000);
    expect(pesosToCents("")).toBeNull();
    expect(pesosToCents("abc")).toBeNull();
    expect(estimateTip(1_000_000, { kind: "amount", pesos: "2.500" })).toEqual({
      ok: true,
      tipCents: 250_000,
    });
  });

  it("no deja una propina mayor que el subtotal ni vacía", () => {
    expect(estimateTip(1_000_000, { kind: "amount", pesos: "10001" }).ok).toBe(false);
    expect(estimateTip(1_000_000, { kind: "amount", pesos: "10000" }).ok).toBe(true);
    expect(estimateTip(1_000_000, { kind: "amount", pesos: "" }).ok).toBe(false);
  });
});

describe("checkout", () => {
  it("exige nombre de 1 a 40 caracteres", () => {
    expect(nameError("  ")).not.toBeNull();
    expect(nameError("Ana")).toBeNull();
    expect(nameError("x".repeat(40))).toBeNull();
    expect(nameError("x".repeat(41))).not.toBeNull();
  });

  it("arma el cuerpo solo con IDs, cantidades y notas", () => {
    const cart = addLine(EMPTY_CART, {
      productId: "p1",
      modifierIds: ["m1"],
      quantity: 2,
      notes: "sin cebolla",
    });
    const body = buildOrderRequest({
      qrToken: "q".repeat(22),
      customerName: "  Ana ",
      tip: { kind: "percent", percent: 10 },
      tipCents: 999,
      notes: " ",
      lines: cart.lines,
    });
    expect(body).toEqual({
      qrToken: "q".repeat(22),
      customerName: "Ana",
      paymentMethod: "counter",
      tip: { kind: "percent", percent: 10 },
      notes: "",
      items: [{ productId: "p1", modifierIds: ["m1"], quantity: 2, notes: "sin cebolla" }],
    });
    expect(JSON.stringify(body)).not.toContain("Cents");
  });

  it("manda otro valor en centavos y 'none' si es cero", () => {
    const base = { qrToken: "t", customerName: "A", notes: "", lines: [] };
    expect(
      buildOrderRequest({ ...base, tip: { kind: "amount", pesos: "3000" }, tipCents: 300_000 }).tip,
    ).toEqual({ kind: "amount", amountCents: 300_000 });
    expect(buildOrderRequest({ ...base, tip: { kind: "amount", pesos: "0" }, tipCents: 0 }).tip).toEqual({
      kind: "none",
    });
  });

  it("genera llaves UUID v4, también sin randomUUID (http en la red local)", () => {
    expect(newIdempotencyKey()).toMatch(UUID);
    const insecure = { getRandomValues: <T extends ArrayBufferView>(a: T) => crypto.getRandomValues(a) };
    const k = newIdempotencyKey(insecure as Pick<Crypto, "getRandomValues">);
    expect(k).toMatch(UUID);
    expect(k).not.toBe(newIdempotencyKey(insecure as Pick<Crypto, "getRandomValues">));
  });
});

describe("pedidos guardados", () => {
  const o = (n: number): SavedOrder => ({
    trackingToken: `tracking-token-${n}`,
    number: n,
    createdAt: new Date(2026, 0, 1, 12, n).toISOString(),
  });

  it("usa la clave del contrato", () => {
    expect(ordersStorageKey("abc")).toBe("pqr:orders:v1:abc");
  });

  it("pone el más reciente primero, sin repetir y con tope", () => {
    let list = addSavedOrder([], o(1));
    list = addSavedOrder(list, o(2));
    list = addSavedOrder(list, o(1));
    expect(list.map((x) => x.number)).toEqual([1, 2]);
    for (let i = 3; i < 40; i++) list = addSavedOrder(list, o(i));
    expect(list).toHaveLength(MAX_SAVED_ORDERS);
    expect(list[0].number).toBe(39);
  });

  it("descarta datos dañados y vuelve a leer lo que guarda", () => {
    expect(parseSavedOrders(null)).toEqual([]);
    expect(parseSavedOrders("{no")).toEqual([]);
    expect(parseSavedOrders('{"a":1}')).toEqual([]);
    const raw = JSON.stringify([
      o(1),
      { trackingToken: "../../x", number: 2, createdAt: o(2).createdAt },
      { trackingToken: "tracking-token-3", number: "3", createdAt: o(3).createdAt },
      { trackingToken: "tracking-token-4", number: 4, createdAt: "ayer" },
      o(1),
    ]);
    expect(parseSavedOrders(raw)).toEqual([o(1)]);
    const list = [o(2), o(1)];
    expect(parseSavedOrders(JSON.stringify(list))).toEqual(list);
  });
});

describe("textos de estado", () => {
  const t = (
    status: Tracking["status"],
    fulfillment: "serve" | "pickup" = "serve",
  ): Pick<Tracking, "status" | "number" | "point"> => ({
    status,
    number: 12,
    point: { label: "Mesa 7", kind: "table", fulfillment, showLabel: true },
  });

  it("dice exactamente lo del contrato", () => {
    expect(statusText(t("awaiting_payment"))).toBe("Paga en la caja. Muestra este número: 12");
    expect(statusText(t("received"))).toBe("Recibimos tu pedido");
    expect(statusText(t("preparing"))).toBe("Estamos preparando tu pedido");
    expect(statusText(t("ready", "serve"))).toBe("Tu pedido está listo. Te lo llevamos a Mesa 7");
    expect(statusText(t("ready", "pickup"))).toBe("Tu pedido está listo. Pasa a recogerlo en Mesa 7");
    expect(statusText(t("delivered"))).toBe("Pedido entregado. ¡Gracias!");
    expect(statusText(t("expired"))).toBe("Tu pedido venció porque no se pagó a tiempo");
    expect(statusText(t("cancelled"))).toBe("El local canceló tu pedido");
  });

  it("cuenta los minutos para vencer", () => {
    const now = Date.parse("2026-01-01T12:00:00Z");
    expect(minutesLeft("2026-01-01T12:20:00Z", now)).toBe(20);
    expect(minutesLeft("2026-01-01T12:00:30Z", now)).toBe(1);
    expect(minutesLeft("2026-01-01T11:59:00Z", now)).toBe(0);
    expect(minutesLeft("no es fecha", now)).toBe(0);
    expect(minutesLeftText(1)).toBe("Tienes 1 minuto para pagar.");
    expect(minutesLeftText(20)).toBe("Tienes 20 minutos para pagar.");
  });
});

describe("errores del pedido", () => {
  it("marca los productos agotados sin pedir recargar", () => {
    const p = describeProblem({
      kind: "error",
      status: 409,
      error: parseApiError(
        { error: { code: "PRODUCT_UNAVAILABLE", message: "x", details: { productIds: ["p1", 3] } } },
        409,
      ),
    });
    expect(p.unavailableProductIds).toEqual(["p1"]);
    expect(p.refreshCatalog).toBe(false);
    expect(p.message).toContain("ya no están disponibles");
  });

  it("local cerrado, límite y sin conexión dicen qué hacer", () => {
    const closed = describeProblem({
      kind: "error",
      status: 409,
      error: { code: "STORE_CLOSED", message: "" },
    });
    expect(closed.message).toContain("cerrado");
    expect(closed.refreshCatalog).toBe(true);

    const limited = describeProblem({
      kind: "error",
      status: 429,
      error: parseApiError("no json", 429),
    });
    expect(limited.message).toContain("Espera un minuto");

    expect(describeProblem({ kind: "network" }).message).toContain("conexión");
  });

  it("demasiados pedidos sin pagar manda a la caja", () => {
    const p = describeProblem({
      kind: "error",
      status: 429,
      error: parseApiError({ error: { code: "TOO_MANY_PENDING", message: "x" } }, 429),
    });
    expect(p.message).toBe("Hay demasiados pedidos sin pagar en esta mesa. Pide ayuda en la caja.");
    expect(p.refreshCatalog).toBe(false);
  });

  it("un error desconocido no muestra jerga técnica", () => {
    const p = describeProblem({
      kind: "error",
      status: 500,
      error: parseApiError(null, 500),
    });
    expect(p.message).toBe("No pudimos enviar tu pedido. Intenta de nuevo en unos segundos.");
  });
});

describe("trackingStreamURL", () => {
  it("se conecta mientras el pedido puede cambiar", () => {
    for (const st of ["awaiting_payment", "received", "preparing", "ready"] as const) {
      expect(trackingStreamURL("abc_-1", { status: st, paid: st !== "awaiting_payment", paymentClaimed: false })).toBe("/api/public/orders/abc_-1/stream");
    }
  });
  it("no se conecta con el pedido terminado (el servidor responde 404)", () => {
    expect(trackingStreamURL("abc", { status: "delivered", paid: true, paymentClaimed: false })).toBeNull();
    expect(trackingStreamURL("abc", { status: "cancelled", paid: false, paymentClaimed: false })).toBeNull();
    expect(trackingStreamURL("abc", { status: "cancelled", paid: true, paymentClaimed: false })).toBeNull();
    expect(trackingStreamURL("abc", { status: "expired", paid: false, paymentClaimed: false })).toBeNull();
  });
  it("sigue en vivo un entregado sin pagar y un vencido con \"Ya pagué\"", () => {
    expect(trackingStreamURL("abc", { status: "delivered", paid: false, paymentClaimed: false })).toBe(
      "/api/public/orders/abc/stream",
    );
    expect(trackingStreamURL("abc", { status: "expired", paid: false, paymentClaimed: true })).toBe(
      "/api/public/orders/abc/stream",
    );
  });
});

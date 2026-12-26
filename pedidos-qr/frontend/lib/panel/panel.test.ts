import { describe, expect, it } from "vitest";

import {
  boardColumns,
  canCancel,
  cancelNeedsReason,
  cardHeadline,
  clockOffset,
  deliveredOutsideColumns,
  elapsedLabel,
  groupByColumn,
  minutesSince,
  minutesUntil,
  newOrderIds,
  primaryAction,
} from "./board";
import { brandWarning, contrast, contrastMessage, describePair, onBrand } from "./contrast";
import { ApiError, errorText, parseApiError } from "./errors";
import { isValidSlug } from "./labels";
import { bpsToPercentInput, centsToPesosInput, pesosToCents, percentToBps } from "./numbers";
import { draftFromProduct, emptyDraft, emptyGroup, moveItem, validateDraft } from "./product-form";
import type { AdminProduct, BoardOrder } from "./types";

function order(over: Partial<BoardOrder> = {}): BoardOrder {
  return {
    id: "o1",
    number: 12,
    status: "awaiting_payment",
    servicePointId: "p7",
    pointLabel: "Mesa 7",
    pointKind: "table",
    fulfillment: "serve",
    customerName: "Ana",
    paymentMethod: "counter",
    paid: false,
    paymentClaimed: false,
    proofs: [],
    latePayment: false,
    verifyAge: false,
    items: [],
    notes: "",
    totalCents: 6_200_000,
    createdAt: "2026-12-24T12:00:00Z",
    expiresAt: "2026-12-24T12:20:00Z",
    ...over,
  };
}

describe("pesos y centavos", () => {
  it.each([
    ["28000", 2_800_000],
    ["28.000", 2_800_000],
    ["$28.000", 2_800_000],
    [" 1.250.000 ", 125_000_000],
    ["0", 0],
  ])("%s → %d", (input, cents) => {
    expect(pesosToCents(input)).toBe(cents);
  });

  it.each(["", "abc", "28,5", "-100", "28.00", "2.8000", "1e5"])("rechaza %s", (input) => {
    expect(pesosToCents(input)).toBeNull();
  });

  it("da el valor inicial del campo en pesos", () => {
    expect(centsToPesosInput(2_800_000)).toBe("28000");
    expect(centsToPesosInput(0)).toBe("0");
  });
});

describe("porcentaje y bps", () => {
  it.each([
    ["8", 800],
    ["19", 1900],
    ["8,5", 850],
    ["8.5", 850],
    ["0", 0],
    ["100", 10000],
    ["19 %", 1900],
  ])("%s → %d", (input, bps) => {
    expect(percentToBps(input)).toBe(bps);
  });

  it.each(["", "-1", "101", "abc", "8,555"])("rechaza %s", (input) => {
    expect(percentToBps(input)).toBeNull();
  });

  it.each([
    [800, "8"],
    [1900, "19"],
    [850, "8,5"],
    [825, "8,25"],
    [0, "0"],
  ])("%d → %s", (bps, text) => {
    expect(bpsToPercentInput(bps)).toBe(text);
  });
});

describe("columnas del tablero", () => {
  it("con preparación: Por cobrar, Nuevos, Preparando, Listos", () => {
    expect(boardColumns(true).map((c) => c.title)).toEqual([
      "Por cobrar",
      "Nuevos",
      "Preparando",
      "Listos",
    ]);
  });

  it("sin preparación: Por cobrar, Por entregar, Entregados", () => {
    expect(boardColumns(false).map((c) => c.title)).toEqual([
      "Por cobrar",
      "Por entregar",
      "Entregados",
    ]);
  });

  it("reparte los pedidos por estado", () => {
    const orders = [
      order({ id: "a", status: "awaiting_payment" }),
      order({ id: "b", status: "received", paid: true }),
      order({ id: "c", status: "delivered", paid: true }),
    ];
    const withPrep = groupByColumn(orders, true);
    expect(withPrep[0].orders.map((o) => o.id)).toEqual(["a"]);
    expect(withPrep[1].orders.map((o) => o.id)).toEqual(["b"]);
    expect(deliveredOutsideColumns(orders, true).map((o) => o.id)).toEqual(["c"]);

    const noPrep = groupByColumn(orders, false);
    expect(noPrep[1].orders.map((o) => o.id)).toEqual(["b"]);
    expect(noPrep[2].orders.map((o) => o.id)).toEqual(["c"]);
    expect(deliveredOutsideColumns(orders, false)).toEqual([]);
  });
});

describe("botón principal", () => {
  it("por cobrar en caja: confirmar pago con el total", () => {
    expect(primaryAction(order(), true)).toEqual({
      kind: "confirm-payment",
      label: "Confirmar pago · $62.000",
    });
  });

  it("pedido en línea sin pagar: nada", () => {
    expect(primaryAction(order({ paymentMethod: "online" }), true)).toBeNull();
  });

  it("con preparación avanza paso a paso", () => {
    expect(primaryAction(order({ status: "received", paid: true }), true)).toMatchObject({
      to: "preparing",
      label: "Empezar a preparar",
    });
    expect(primaryAction(order({ status: "preparing" }), true)).toMatchObject({
      to: "ready",
      label: "Marcar listo",
    });
    expect(primaryAction(order({ status: "ready" }), true)).toMatchObject({
      to: "delivered",
      label: "Entregar",
    });
    expect(primaryAction(order({ status: "delivered", paid: true }), true)).toBeNull();
    expect(primaryAction(order({ status: "cancelled" }), true)).toBeNull();
  });

  it("sin preparación, de nuevo a entregado", () => {
    expect(primaryAction(order({ status: "received", paid: true }), false)).toMatchObject({
      to: "delivered",
      label: "Entregar",
    });
  });

  it("cancelar: con motivo solo si ya estaba en curso", () => {
    expect(canCancel("awaiting_payment")).toBe(true);
    expect(cancelNeedsReason("awaiting_payment")).toBe(false);
    for (const s of ["received", "preparing", "ready"] as const) {
      expect(canCancel(s)).toBe(true);
      expect(cancelNeedsReason(s)).toBe(true);
    }
    expect(canCancel("delivered")).toBe(false);
    expect(canCancel("cancelled")).toBe(false);
  });
});

describe("tiempos", () => {
  const created = "2026-12-24T12:00:00Z";
  it("usa la hora del servidor", () => {
    // El navegador va 2 minutos atrasado respecto al servidor.
    const client = Date.parse("2026-12-24T12:03:00Z");
    const offset = clockOffset("2026-12-24T12:05:30Z", client);
    expect(offset).toBe(150_000);
    expect(minutesSince(created, client, offset)).toBe(5);
    expect(minutesUntil("2026-12-24T12:20:00Z", client, offset)).toBe(15);
  });

  it("nunca da minutos negativos", () => {
    const client = Date.parse("2026-12-24T11:00:00Z");
    expect(minutesSince(created, client, 0)).toBe(0);
    expect(minutesUntil(created, Date.parse("2026-12-24T13:00:00Z"), 0)).toBe(0);
  });

  it("hora inválida: sin desfase", () => {
    expect(clockOffset("nada", 1000)).toBe(0);
  });

  it("texto", () => {
    expect(elapsedLabel(0)).toBe("Ahora");
    expect(elapsedLabel(7)).toBe("Hace 7 min");
  });
});

describe("tarjeta", () => {
  it("el punto es lo más grande", () => {
    expect(cardHeadline(order())).toEqual({ title: "Mesa 7", subtitle: "Pedido #12" });
  });
  it("local completo: el número", () => {
    expect(cardHeadline(order({ pointKind: "storefront", pointLabel: "Local" }))).toEqual({
      title: "#12",
      subtitle: "Local",
    });
  });
  it("detecta pedidos nuevos", () => {
    const known = new Set(["a"]);
    expect(newOrderIds(known, [order({ id: "a" }), order({ id: "b" })])).toEqual(["b"]);
  });
});

describe("errores", () => {
  it("traduce códigos conocidos", () => {
    const err = parseApiError(409, {
      error: { code: "LABEL_TAKEN", message: "label taken", details: {} },
    });
    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe("LABEL_TAKEN");
    expect(err.message).toBe("Ya tienes un punto con ese nombre. Usa otro.");
  });

  it("dice qué etiquetas ya existen", () => {
    const err = parseApiError(409, {
      error: { code: "LABEL_TAKEN", message: "", details: { labels: ["Mesa 1", "Mesa 2"] } },
    });
    expect(err.message).toBe("Ya tienes puntos llamados Mesa 1, Mesa 2. Usa otros nombres.");
  });

  it("usa el mensaje de la API si no conoce el código", () => {
    expect(parseApiError(422, { error: { code: "RARO", message: "Algo puntual." } }).message).toBe(
      "Algo puntual.",
    );
  });

  it("en validaciones usa el mensaje de la API, que dice qué campo falla", () => {
    expect(
      parseApiError(422, { error: { code: "VALIDATION_ERROR", message: "El nombre es obligatorio." } }).message,
    ).toBe("El nombre es obligatorio.");
    expect(parseApiError(409, { error: { code: "CATEGORY_HAS_ORDERS", message: "x" } }).message).toMatch(
      /Ocúltala/,
    );
  });

  it("cuerpo ilegible", () => {
    const err = parseApiError(502, null);
    expect(err.code).toBe("INTERNAL");
    expect(err.message).toMatch(/Intenta de nuevo/);
    expect(parseApiError(404, "x").code).toBe("NOT_FOUND");
  });

  it("guarda los detalles", () => {
    const err = parseApiError(422, {
      error: { code: "THEME_CONTRAST", message: "", details: { pairs: ["onBrand/brand"] } },
    });
    expect(err.details.pairs).toEqual(["onBrand/brand"]);
  });

  it("traduce los errores de fotos y de seguridad sin jerga", () => {
    const msg = (status: number, code: string) =>
      parseApiError(status, { error: { code, message: "raw api text" } }).message;
    expect(msg(422, "IMAGE_TOO_MANY_PIXELS")).toMatch(/24 megapíxeles/);
    expect(msg(503, "BUSY")).toMatch(/unos segundos/);
    expect(msg(429, "RATE_LIMITED")).toMatch(/muchas fotos seguidas/);
    expect(msg(403, "FORBIDDEN_ORIGIN")).toMatch(/desde el panel/);
    expect(msg(415, "UNSUPPORTED_MEDIA_TYPE")).toMatch(/Recarga la página/);
    expect(msg(422, "INVALID_IMAGE_KEY")).toMatch(/Súbelo de nuevo/);
    expect(msg(404, "POINT_NOT_FOUND")).toMatch(/Recarga la página/);
  });

  it("errores de red", () => {
    expect(errorText(new TypeError("fetch failed"))).toMatch(/conexión/);
  });
});

describe("contraste", () => {
  it("calcula como WCAG", () => {
    expect(contrast("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrast("#ffffff", "#ffffff")).toBeCloseTo(1, 5);
    expect(contrast("nada", "#ffffff")).toBe(1);
  });

  it("elige el texto sobre la marca", () => {
    expect(onBrand("#b3261e")).toBe("#ffffff");
    expect(onBrand("#c6e04a")).toBe("#14181c");
  });

  it("avisa cuando el color no deja leer los botones", () => {
    expect(brandWarning("#b3261e")).toBeNull();
    expect(brandWarning("#zzzzzz")).toMatch(/válido/);
    // Un gris medio no llega a 4,5:1 ni con blanco ni con casi negro.
    expect(brandWarning("#7a7a7a")).toMatch(/no se lee bien/);
    expect(brandWarning("#6e6e6e")).toBeNull();
  });

  it("describe los pares en palabras", () => {
    expect(describePair("onBrand/brand")).toMatch(/botones/);
    expect(describePair(["text", "background"])).toBe("el texto sobre el fondo");
    expect(describePair({ a: "muted", b: "surface" })).toMatch(/secundario/);
    expect(describePair(42)).toMatch(/algunos/);
    // Forma real de la API: {foreground, background, ratio, min}.
    expect(describePair({ foreground: "onBrand", background: "brand", ratio: 4.29, min: 4.5 })).toMatch(
      /botones/,
    );
    expect(contrastMessage(["onBrand/brand", "brand/onBrand"])).toBe(
      "No se lee bien el texto de los botones sobre tu color de marca. Prueba un color de marca más oscuro o más claro.",
    );
    expect(contrastMessage(undefined)).toMatch(/no se leen bien/);
  });
});

describe("slug", () => {
  it.each(["pizzeria-don-luigi", "a", "cafe-2"])("acepta %s", (s) => {
    expect(isValidSlug(s)).toBe(true);
  });
  it.each(["", "-a", "a-", "A", "a b", "a/b", "ñandu", "a\nb"])("rechaza %j", (s) => {
    expect(isValidSlug(s)).toBe(false);
  });
});

describe("formulario de producto", () => {
  it("convierte pesos a centavos y valida grupos", () => {
    const d = emptyDraft("cat1");
    d.name = " Pizza ";
    d.price = "28.000";
    const g = emptyGroup();
    g.name = "Tamaño";
    g.min = "1";
    g.max = "1";
    g.modifiers = [
      { key: "m1", name: "Personal", price: "0", isAvailable: true },
      { key: "m2", name: "Familiar", price: "12000", isAvailable: true },
      { key: "m3", name: "", price: "", isAvailable: true },
    ];
    d.groups = [g];
    const r = validateDraft(d);
    expect(r.ok).toBe(true);
    if (!r.ok) return;
    expect(r.input).toMatchObject({ categoryId: "cat1", name: "Pizza", priceCents: 2_800_000, taxRateBps: null });
    expect(r.groups).toEqual([
      {
        name: "Tamaño",
        minSelect: 1,
        maxSelect: 1,
        modifiers: [
          { name: "Personal", priceCents: 0, isAvailable: true },
          { name: "Familiar", priceCents: 1_200_000, isAvailable: true },
        ],
      },
    ]);
  });

  it("impuesto propio en %", () => {
    const d = { ...emptyDraft("c"), name: "Camiseta", price: "50000", ownTax: true, tax: "19" };
    const r = validateDraft(d);
    expect(r.ok && r.input.taxRateBps).toBe(1900);
  });

  it("explica qué falta", () => {
    const d = emptyDraft("");
    const g = emptyGroup();
    g.min = "3";
    g.max = "1";
    d.groups = [g];
    const r = validateDraft(d);
    expect(r.ok).toBe(false);
    if (r.ok) return;
    expect(r.errors).toContain("Escribe el nombre del producto.");
    expect(r.errors).toContain("Elige una categoría.");
    expect(r.errors.some((e) => e.includes("precio"))).toBe(true);
    expect(r.errors.some((e) => e.includes("mínimo"))).toBe(true);
  });

  it("el máximo no puede pasar del número de opciones", () => {
    const d = { ...emptyDraft("c"), name: "Pizza", price: "28000" };
    const g = emptyGroup();
    g.name = "Adiciones";
    g.max = "3";
    g.modifiers = [{ key: "m1", name: "Queso", price: "4000", isAvailable: true }];
    d.groups = [g];
    const r = validateDraft(d);
    expect(r.ok).toBe(false);
    if (!r.ok) expect(r.errors[0]).toMatch(/máximo es 3, pero solo hay 1 opción/);
  });

  it("vuelve del producto guardado al borrador", () => {
    const p: AdminProduct = {
      id: "p1",
      categoryId: "c1",
      name: "Pizza",
      priceCents: 2_800_000,
      position: 0,
      imageKey: null,
      taxRateBps: 850,
      isAvailable: true,
      isAgeRestricted: true,
      modifierGroups: [
        {
          id: "g1",
          name: "Extra",
          minSelect: 0,
          maxSelect: 3,
          modifiers: [{ id: "m1", name: "Queso", priceCents: 400_000, isAvailable: true }],
        },
      ],
    };
    const d = draftFromProduct(p);
    expect(d).toMatchObject({ price: "28000", ownTax: true, tax: "8,5", isAgeRestricted: true });
    expect(d.groups[0]).toMatchObject({ name: "Extra", min: "0", max: "3" });
    expect(d.groups[0].modifiers[0]).toMatchObject({ name: "Queso", price: "4000" });
  });

  it("mueve arriba y abajo", () => {
    expect(moveItem(["a", "b", "c"], 1, -1)).toEqual(["b", "a", "c"]);
    expect(moveItem(["a", "b", "c"], 1, 1)).toEqual(["a", "c", "b"]);
    expect(moveItem(["a", "b"], 0, -1)).toEqual(["a", "b"]);
    expect(moveItem(["a", "b"], 1, 1)).toEqual(["a", "b"]);
  });
});

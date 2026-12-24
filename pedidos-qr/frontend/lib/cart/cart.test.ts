import { describe, expect, it } from "vitest";

import { catalogWith, pizza, soda, soldOut } from "@/lib/test-fixtures";

import {
  addLine,
  cleaned,
  EMPTY_CART,
  MAX_QUANTITY,
  parseCart,
  reconcile,
  removeLine,
  setQuantity,
  storageKey,
} from "./cart";

const margarita = { productId: pizza.id, modifierIds: ["m-personal"], quantity: 1, notes: "" };

describe("carrito", () => {
  it("guarda un carrito distinto por token de QR", () => {
    expect(storageKey("tokenMesa1")).not.toBe(storageKey("tokenMesa2"));
    expect(storageKey("abc")).toContain("abc");
  });

  it("suma líneas iguales aunque las opciones vengan en otro orden", () => {
    let c = addLine(EMPTY_CART, { ...margarita, modifierIds: ["m-personal", "m-hongos"] });
    c = addLine(c, { ...margarita, modifierIds: ["m-hongos", "m-personal"], quantity: 2 });
    expect(c.lines).toHaveLength(1);
    expect(c.lines[0].quantity).toBe(3);
  });

  it("separa líneas con distinta nota", () => {
    let c = addLine(EMPTY_CART, margarita);
    c = addLine(c, { ...margarita, notes: "sin albahaca" });
    expect(c.lines).toHaveLength(2);
  });

  it("limita la cantidad y quita la línea al llegar a 0", () => {
    let c = addLine(EMPTY_CART, { ...margarita, quantity: 99 });
    expect(c.lines[0].quantity).toBe(MAX_QUANTITY);
    c = setQuantity(c, c.lines[0].id, 0);
    expect(c.lines).toHaveLength(0);
  });

  it("removeLine quita solo esa línea", () => {
    let c = addLine(EMPTY_CART, margarita);
    c = addLine(c, { productId: soda.id, modifierIds: [], quantity: 1, notes: "" });
    expect(removeLine(c, c.lines[0].id).lines.map((l) => l.productId)).toEqual([soda.id]);
  });

  it("no guarda precios: solo IDs, cantidades y notas", () => {
    const c = addLine(EMPTY_CART, margarita);
    expect(Object.keys(c.lines[0]).sort()).toEqual(
      ["id", "modifierIds", "notes", "productId", "quantity"].sort(),
    );
  });
});

describe("reconcile", () => {
  it("pone precios del catálogo actual y calcula el total", () => {
    let c = addLine(EMPTY_CART, { ...margarita, modifierIds: ["m-mediana"], quantity: 2 });
    c = addLine(c, { productId: soda.id, modifierIds: [], quantity: 1, notes: "" });
    const v = reconcile(c, catalogWith(pizza, soda));
    expect(v.count).toBe(3);
    expect(v.lines[0].unitPriceCents).toBe(3_600_000);
    expect(v.totalCents).toBe(3_600_000 * 2 + 500_000);
    expect(v.removed).toEqual([]);
  });

  it("si el precio cambió en el catálogo, usa el nuevo", () => {
    const c = addLine(EMPTY_CART, margarita);
    const v = reconcile(c, catalogWith({ ...pizza, priceCents: 3_000_000 }, soda));
    expect(v.totalCents).toBe(3_000_000);
  });

  it("quita lo agotado, lo que ya no existe y lo que tiene opciones inválidas", () => {
    let c = addLine(EMPTY_CART, { productId: soldOut.id, modifierIds: [], quantity: 1, notes: "" });
    c = addLine(c, { productId: "borrado", modifierIds: [], quantity: 1, notes: "" });
    c = addLine(c, { ...margarita, modifierIds: ["m-familiar"] }); // opción agotada
    c = addLine(c, { productId: soda.id, modifierIds: [], quantity: 1, notes: "" });
    const v = reconcile(c, catalogWith(pizza, soda, soldOut));
    expect(v.lines.map((l) => l.productId)).toEqual([soda.id]);
    expect(v.removed).toEqual(["Cuatro quesos", "Un producto", "Margarita"]);
    expect(cleaned(v).lines).toHaveLength(1);
  });
});

describe("parseCart", () => {
  it("devuelve un carrito vacío ante datos dañados", () => {
    expect(parseCart(null)).toEqual(EMPTY_CART);
    expect(parseCart("{no es json")).toEqual(EMPTY_CART);
    expect(parseCart('{"lines": "x"}')).toEqual(EMPTY_CART);
  });

  it("descarta líneas inválidas y recorta las notas", () => {
    const raw = JSON.stringify({
      lines: [
        { productId: pizza.id, modifierIds: ["m-personal"], quantity: 2, notes: "x".repeat(500) },
        { productId: 5, modifierIds: [], quantity: 1 },
        { productId: soda.id, modifierIds: [], quantity: -3 },
        { productId: soda.id, modifierIds: [1], quantity: 1 },
        { productId: soda.id, modifierIds: [], quantity: 1, priceCents: 1 },
      ],
    });
    const c = parseCart(raw);
    expect(c.lines).toHaveLength(2);
    expect(c.lines[0].notes).toHaveLength(140);
    expect(c.lines[1]).not.toHaveProperty("priceCents");
  });

  it("vuelve a leer lo que guarda", () => {
    const c = addLine(addLine(EMPTY_CART, margarita), { ...margarita, notes: "bien asada" });
    expect(parseCart(JSON.stringify(c))).toEqual(c);
  });
});

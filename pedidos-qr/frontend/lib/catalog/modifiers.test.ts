import { describe, expect, it } from "vitest";

import { pizza } from "@/lib/test-fixtures";

import {
  groupHint,
  initialSelection,
  isValidSelection,
  missingGroups,
  modifierNames,
  selectedIds,
  toggle,
  unitPriceCents,
} from "./modifiers";

const [size, extras] = pizza.modifierGroups;

describe("groupHint", () => {
  it("usa los textos de DISENO.md", () => {
    expect(groupHint(size)).toBe("Elige 1");
    expect(groupHint(extras)).toBe("Hasta 2");
    expect(groupHint({ ...extras, minSelect: 1, maxSelect: 3 })).toBe("Elige de 1 a 3");
    expect(groupHint({ ...extras, minSelect: 2, maxSelect: 2 })).toBe("Elige 2");
  });
});

describe("selección", () => {
  it("marca de entrada la primera opción disponible en grupos obligatorios de una", () => {
    expect(initialSelection(pizza)).toEqual({ "g-size": ["m-personal"], "g-extras": [] });
  });

  it("en un grupo de una opción reemplaza la anterior", () => {
    const s = toggle(size, initialSelection(pizza), "m-mediana");
    expect(s["g-size"]).toEqual(["m-mediana"]);
  });

  it("no deja desmarcar un grupo obligatorio de una opción", () => {
    const s = initialSelection(pizza);
    expect(toggle(size, s, "m-personal")).toBe(s);
  });

  it("no deja elegir una opción agotada", () => {
    const s = initialSelection(pizza);
    expect(toggle(size, s, "m-familiar")).toBe(s);
  });

  it("no pasa del máximo y permite desmarcar", () => {
    let s = initialSelection(pizza);
    s = toggle(extras, s, "m-hongos");
    s = toggle(extras, s, "m-tocineta");
    expect(toggle(extras, s, "m-queso")).toBe(s);
    expect(toggle(extras, s, "m-hongos")["g-extras"]).toEqual(["m-tocineta"]);
  });

  it("detecta grupos sin completar", () => {
    expect(missingGroups(pizza, { "g-size": [], "g-extras": [] })).toEqual([size]);
    expect(missingGroups(pizza, initialSelection(pizza))).toEqual([]);
  });
});

describe("precio y validez", () => {
  it("suma el producto y sus opciones", () => {
    const s = toggle(extras, toggle(size, initialSelection(pizza), "m-mediana"), "m-hongos");
    const ids = selectedIds(pizza, s);
    expect(ids).toEqual(["m-mediana", "m-hongos"]);
    expect(unitPriceCents(pizza, ids)).toBe(2_800_000 + 800_000 + 400_000);
    expect(modifierNames(pizza, ids)).toEqual(["Mediana", "Champiñones"]);
  });

  it.each([
    [["m-personal"], true],
    [["m-personal", "m-hongos", "m-queso"], true],
    [[], false], // falta el tamaño
    [["m-personal", "m-mediana"], false], // dos tamaños
    [["m-familiar"], false], // agotada
    [["m-personal", "m-hongos", "m-tocineta", "m-queso"], false], // pasa el máximo
    [["m-personal", "m-personal"], false], // repetida
    [["m-personal", "otra-cosa"], false], // no es de este producto
  ])("isValidSelection(%j) = %s", (ids, want) => {
    expect(isValidSelection(pizza, ids)).toBe(want);
  });
});

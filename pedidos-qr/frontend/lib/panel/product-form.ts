// Formulario de producto: del borrador que edita el dueño (pesos y textos) a
// lo que recibe la API (centavos y números). Sin React, para probarlo.

import { bpsToPercentInput, centsToPesosInput, pesosToCents, percentToBps } from "./numbers";
import type { AdminProduct, GroupInput, ProductInput } from "./types";

export type ModifierDraft = { key: string; name: string; price: string; isAvailable: boolean };
export type GroupDraft = {
  key: string;
  name: string;
  min: string;
  max: string;
  modifiers: ModifierDraft[];
};

export type ProductDraft = {
  categoryId: string;
  name: string;
  description: string;
  price: string;
  imageKey: string | null;
  ownTax: boolean;
  tax: string;
  isAgeRestricted: boolean;
  isAvailable: boolean;
  groups: GroupDraft[];
};

let seq = 0;
/** Llave local para las listas de React (no se envía). */
export function draftKey(): string {
  seq += 1;
  return `d${seq}`;
}

export function emptyDraft(categoryId: string): ProductDraft {
  return {
    categoryId,
    name: "",
    description: "",
    price: "",
    imageKey: null,
    ownTax: false,
    tax: "",
    isAgeRestricted: false,
    isAvailable: true,
    groups: [],
  };
}

export function draftFromProduct(p: AdminProduct): ProductDraft {
  return {
    categoryId: p.categoryId,
    name: p.name,
    description: p.description ?? "",
    price: centsToPesosInput(p.priceCents),
    imageKey: p.imageKey,
    ownTax: p.taxRateBps !== null && p.taxRateBps !== undefined,
    tax: p.taxRateBps !== null && p.taxRateBps !== undefined ? bpsToPercentInput(p.taxRateBps) : "",
    isAgeRestricted: p.isAgeRestricted,
    isAvailable: p.isAvailable,
    groups: (p.modifierGroups ?? []).map((g) => ({
      key: draftKey(),
      name: g.name,
      min: String(g.minSelect),
      max: String(g.maxSelect),
      modifiers: g.modifiers.map((m) => ({
        key: draftKey(),
        name: m.name,
        price: centsToPesosInput(m.priceCents),
        isAvailable: m.isAvailable,
      })),
    })),
  };
}

export function emptyGroup(): GroupDraft {
  return {
    key: draftKey(),
    name: "",
    min: "0",
    max: "1",
    modifiers: [{ key: draftKey(), name: "", price: "0", isAvailable: true }],
  };
}

export type ValidDraft = { ok: true; input: ProductInput; groups: GroupInput[] };
export type InvalidDraft = { ok: false; errors: string[] };

function wholeNumber(s: string): number | null {
  const t = s.trim();
  return /^\d{1,3}$/.test(t) ? Number(t) : null;
}

/** Valida el borrador. Los errores ya vienen en palabras para el dueño. */
export function validateDraft(d: ProductDraft): ValidDraft | InvalidDraft {
  const errors: string[] = [];
  const name = d.name.trim();
  if (!name) errors.push("Escribe el nombre del producto.");
  if (!d.categoryId) errors.push("Elige una categoría.");
  const price = pesosToCents(d.price);
  if (price === null) errors.push("Escribe el precio en pesos, solo números. Ejemplo: 28000.");

  let taxRateBps: number | null = null;
  if (d.ownTax) {
    taxRateBps = percentToBps(d.tax);
    if (taxRateBps === null) errors.push("Escribe el impuesto como un porcentaje entre 0 y 100. Ejemplo: 19.");
  }

  const groups: GroupInput[] = [];
  if (d.groups.length > 20) errors.push("Un producto puede tener hasta 20 grupos de opciones.");
  d.groups.forEach((g, gi) => {
    const label = g.name.trim() || `el grupo ${gi + 1}`;
    if (!g.name.trim()) errors.push(`Escribe el nombre del grupo de opciones ${gi + 1}. Ejemplo: Tamaño.`);
    // Las filas vacías (sin nombre y sin precio) se ignoran.
    const mods = g.modifiers.filter(
      (m) => m.name.trim() !== "" || !["", "0"].includes(m.price.trim()),
    );
    if (mods.length === 0) errors.push(`Agrega al menos una opción en ${label}.`);
    const modifiers: GroupInput["modifiers"] = [];
    mods.forEach((m) => {
      const mp = pesosToCents(m.price.trim() === "" ? "0" : m.price);
      if (!m.name.trim()) errors.push(`Hay una opción sin nombre en ${label}.`);
      else if (mp === null) errors.push(`Revisa el precio de "${m.name.trim()}" en ${label}.`);
      else modifiers.push({ name: m.name.trim(), priceCents: mp, isAvailable: m.isAvailable });
    });
    const min = wholeNumber(g.min);
    const max = wholeNumber(g.max);
    if (min === null || max === null || max < 1 || min > max) {
      errors.push(`En ${label}, el mínimo debe ser 0 o más y el máximo al menos 1 y no menor que el mínimo.`);
    } else if (mods.length > 0 && max > mods.length) {
      errors.push(
        `En ${label} el máximo es ${max}, pero solo hay ${mods.length} ${mods.length === 1 ? "opción" : "opciones"}. Baja el máximo o agrega opciones.`,
      );
    } else if (mods.length > 50) {
      errors.push(`${label} tiene más de 50 opciones.`);
    } else {
      groups.push({ name: g.name.trim(), minSelect: min, maxSelect: max, modifiers });
    }
  });

  if (errors.length > 0) return { ok: false, errors: [...new Set(errors)] };
  return {
    ok: true,
    input: {
      categoryId: d.categoryId,
      name,
      description: d.description.trim(),
      priceCents: price as number,
      imageKey: d.imageKey,
      taxRateBps,
      isAgeRestricted: d.isAgeRestricted,
      isAvailable: d.isAvailable,
    },
    groups,
  };
}

/** Mueve el elemento `index` una posición arriba (-1) o abajo (+1). Devuelve una copia. */
export function moveItem<T>(list: readonly T[], index: number, dir: -1 | 1): T[] {
  const to = index + dir;
  const copy = [...list];
  if (index < 0 || index >= list.length || to < 0 || to >= list.length) return copy;
  [copy[index], copy[to]] = [copy[to], copy[index]];
  return copy;
}

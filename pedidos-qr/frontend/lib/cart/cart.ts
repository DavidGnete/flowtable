// Carrito del cliente. Vive en el navegador, separado por token de QR, y
// guarda solo IDs, cantidades y notas: nunca precios (regla 2). Los precios
// se toman siempre del catálogo actual al mostrarlo.

import { isValidSelection, modifierNames, unitPriceCents } from "@/lib/catalog/modifiers";
import type { Product, PublicCatalog } from "@/lib/catalog/types";

export const MAX_QUANTITY = 50; // igual que el CHECK de order_items.quantity
export const MAX_NOTES = 140;
export const MAX_LINES = 50;

export type CartLine = {
  id: string;
  productId: string;
  modifierIds: string[];
  quantity: number;
  notes: string;
};

export type Cart = { lines: CartLine[] };

export type PricedLine = CartLine & {
  name: string;
  modifierNames: string[];
  unitPriceCents: number;
  totalCents: number;
};

export type CartView = {
  lines: PricedLine[];
  /** Productos que estaban en el carrito y ya no se pueden pedir. */
  removed: string[];
  count: number;
  totalCents: number;
};

export const EMPTY_CART: Cart = { lines: [] };

export function storageKey(qrToken: string): string {
  return `pqr:cart:v1:${qrToken}`;
}

/** Dos líneas con el mismo producto, opciones y nota se suman. */
export function lineId(productId: string, modifierIds: string[], notes: string): string {
  return JSON.stringify([productId, [...modifierIds].sort(), notes]);
}

function clampQuantity(q: number): number {
  return Math.min(MAX_QUANTITY, Math.max(1, Math.trunc(q)));
}

export function addLine(
  cart: Cart,
  item: { productId: string; modifierIds: string[]; quantity: number; notes: string },
): Cart {
  const notes = item.notes.trim().slice(0, MAX_NOTES);
  const id = lineId(item.productId, item.modifierIds, notes);
  const existing = cart.lines.find((l) => l.id === id);
  if (existing) {
    return {
      lines: cart.lines.map((l) =>
        l.id === id ? { ...l, quantity: clampQuantity(l.quantity + item.quantity) } : l,
      ),
    };
  }
  if (cart.lines.length >= MAX_LINES) return cart;
  return {
    lines: [
      ...cart.lines,
      {
        id,
        productId: item.productId,
        modifierIds: [...item.modifierIds],
        quantity: clampQuantity(item.quantity),
        notes,
      },
    ],
  };
}

/** Cambia la cantidad; 0 o menos quita la línea. */
export function setQuantity(cart: Cart, id: string, quantity: number): Cart {
  if (quantity < 1) return removeLine(cart, id);
  return {
    lines: cart.lines.map((l) => (l.id === id ? { ...l, quantity: clampQuantity(quantity) } : l)),
  };
}

export function removeLine(cart: Cart, id: string): Cart {
  return { lines: cart.lines.filter((l) => l.id !== id) };
}

/**
 * Cruza el carrito con el catálogo actual: quita lo que ya no existe, se
 * agotó o cambió de opciones, y pone precios actuales.
 */
export function reconcile(cart: Cart, catalog: PublicCatalog): CartView {
  const products = new Map<string, Product>();
  for (const c of catalog.categories) for (const p of c.products) products.set(p.id, p);

  const lines: PricedLine[] = [];
  const removed: string[] = [];
  for (const line of cart.lines) {
    const p = products.get(line.productId);
    if (!p) {
      removed.push("Un producto");
      continue;
    }
    if (!p.isAvailable || !isValidSelection(p, line.modifierIds)) {
      removed.push(p.name);
      continue;
    }
    const unit = unitPriceCents(p, line.modifierIds);
    lines.push({
      ...line,
      name: p.name,
      modifierNames: modifierNames(p, line.modifierIds),
      unitPriceCents: unit,
      totalCents: unit * line.quantity,
    });
  }
  return {
    lines,
    removed,
    count: lines.reduce((n, l) => n + l.quantity, 0),
    totalCents: lines.reduce((n, l) => n + l.totalCents, 0),
  };
}

/** Solo las líneas válidas, para guardar tras un cambio. */
export function cleaned(view: CartView): Cart {
  return {
    lines: view.lines.map(({ id, productId, modifierIds, quantity, notes }) => ({
      id,
      productId,
      modifierIds,
      quantity,
      notes,
    })),
  };
}

/** Lee el carrito guardado. Cualquier dato raro se descarta, nunca rompe la página. */
export function parseCart(raw: string | null): Cart {
  if (!raw) return EMPTY_CART;
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return EMPTY_CART;
  }
  if (!data || typeof data !== "object" || !Array.isArray((data as Cart).lines)) {
    return EMPTY_CART;
  }
  let cart = EMPTY_CART;
  for (const l of (data as { lines: unknown[] }).lines) {
    if (!l || typeof l !== "object") continue;
    const { productId, modifierIds, quantity, notes } = l as Record<string, unknown>;
    if (
      typeof productId !== "string" ||
      !Array.isArray(modifierIds) ||
      !modifierIds.every((m) => typeof m === "string") ||
      typeof quantity !== "number" ||
      !Number.isFinite(quantity) ||
      quantity < 1
    ) {
      continue;
    }
    cart = addLine(cart, {
      productId,
      modifierIds: modifierIds as string[],
      quantity,
      notes: typeof notes === "string" ? notes : "",
    });
  }
  return cart;
}

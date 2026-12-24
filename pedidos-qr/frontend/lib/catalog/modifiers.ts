import type { ModifierGroup, Product } from "./types";

/** Opciones elegidas por grupo: { groupId: [modifierId, ...] }. */
export type Selection = Record<string, string[]>;

/** "Elige 1", "Hasta 3", "Elige 2" o "Elige de 1 a 3". */
export function groupHint(g: ModifierGroup): string {
  if (g.minSelect === 0) return `Hasta ${g.maxSelect}`;
  if (g.minSelect === g.maxSelect) return `Elige ${g.minSelect}`;
  return `Elige de ${g.minSelect} a ${g.maxSelect}`;
}

/**
 * Selección inicial: en los grupos obligatorios de una sola opción se marca
 * la primera disponible ("Personal" en el tamaño), para pedir con menos toques.
 */
export function initialSelection(product: Product): Selection {
  const sel: Selection = {};
  for (const g of product.modifierGroups) {
    const first = g.modifiers.find((m) => m.isAvailable);
    sel[g.id] = g.minSelect >= 1 && g.maxSelect === 1 && first ? [first.id] : [];
  }
  return sel;
}

/**
 * Marca o desmarca una opción. Con máximo 1 se comporta como radio; con más,
 * no deja pasar del máximo.
 */
export function toggle(g: ModifierGroup, sel: Selection, modifierId: string): Selection {
  const mod = g.modifiers.find((m) => m.id === modifierId);
  if (!mod || !mod.isAvailable) return sel;
  const current = sel[g.id] ?? [];

  if (g.maxSelect === 1) {
    if (current[0] === modifierId) {
      return g.minSelect === 0 ? { ...sel, [g.id]: [] } : sel;
    }
    return { ...sel, [g.id]: [modifierId] };
  }
  if (current.includes(modifierId)) {
    return { ...sel, [g.id]: current.filter((id) => id !== modifierId) };
  }
  if (current.length >= g.maxSelect) return sel;
  return { ...sel, [g.id]: [...current, modifierId] };
}

/** Grupos que todavía no llegan a su mínimo. */
export function missingGroups(product: Product, sel: Selection): ModifierGroup[] {
  return product.modifierGroups.filter((g) => (sel[g.id] ?? []).length < g.minSelect);
}

/** IDs elegidos, en el orden de los grupos. */
export function selectedIds(product: Product, sel: Selection): string[] {
  return product.modifierGroups.flatMap((g) => sel[g.id] ?? []);
}

/**
 * ¿Una lista de opciones es válida para el producto? Todas deben existir y
 * estar disponibles, sin repetirse, y cada grupo debe cumplir mínimo y máximo.
 */
export function isValidSelection(product: Product, modifierIds: string[]): boolean {
  if (new Set(modifierIds).size !== modifierIds.length) return false;
  const counts = new Map<string, number>();
  for (const id of modifierIds) {
    const g = product.modifierGroups.find((gr) => gr.modifiers.some((m) => m.id === id));
    const m = g?.modifiers.find((mm) => mm.id === id);
    if (!g || !m || !m.isAvailable) return false;
    counts.set(g.id, (counts.get(g.id) ?? 0) + 1);
  }
  return product.modifierGroups.every((g) => {
    const n = counts.get(g.id) ?? 0;
    return n >= g.minSelect && n <= g.maxSelect;
  });
}

/** Precio unitario mostrado: producto + opciones. El total real lo calcula el servidor. */
export function unitPriceCents(product: Product, modifierIds: string[]): number {
  let total = product.priceCents;
  for (const g of product.modifierGroups) {
    for (const m of g.modifiers) {
      if (modifierIds.includes(m.id)) total += m.priceCents;
    }
  }
  return total;
}

/** Nombres de las opciones elegidas, para mostrarlas en el carrito. */
export function modifierNames(product: Product, modifierIds: string[]): string[] {
  return product.modifierGroups.flatMap((g) =>
    g.modifiers.filter((m) => modifierIds.includes(m.id)).map((m) => m.name),
  );
}

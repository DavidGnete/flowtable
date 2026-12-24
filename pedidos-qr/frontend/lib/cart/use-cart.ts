"use client";

import { useCallback, useMemo, useSyncExternalStore } from "react";

import type { PublicCatalog } from "@/lib/catalog/types";

import {
  addLine,
  cleaned,
  EMPTY_CART,
  parseCart,
  reconcile,
  removeLine,
  setQuantity,
  storageKey,
  type Cart,
} from "./cart";

// Almacén externo sobre localStorage, uno por token de QR. Si localStorage no
// está disponible (navegación privada en algunos navegadores), se usa memoria.

const memory = new Map<string, string>();
const cache = new Map<string, { raw: string | null; cart: Cart }>();
const listeners = new Set<() => void>();

function readRaw(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return memory.get(key) ?? null;
  }
}

function writeRaw(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    memory.set(key, value);
  }
}

function snapshot(key: string): Cart {
  const raw = readRaw(key);
  const hit = cache.get(key);
  if (hit && hit.raw === raw) return hit.cart; // misma referencia: no re-renderiza
  const cart = parseCart(raw);
  cache.set(key, { raw, cart });
  return cart;
}

function subscribe(onChange: () => void): () => void {
  listeners.add(onChange);
  window.addEventListener("storage", onChange); // cambios en otra pestaña
  return () => {
    listeners.delete(onChange);
    window.removeEventListener("storage", onChange);
  };
}

function save(key: string, cart: Cart): void {
  writeRaw(key, JSON.stringify(cart));
  listeners.forEach((l) => l());
}

export function useCart(qrToken: string, catalog: PublicCatalog) {
  const key = storageKey(qrToken);
  const cart = useSyncExternalStore(
    subscribe,
    () => snapshot(key),
    () => EMPTY_CART, // en el servidor el carrito siempre está vacío
  );
  const view = useMemo(() => reconcile(cart, catalog), [cart, catalog]);

  // Cada cambio parte del carrito ya reconciliado: así se limpian solas las
  // líneas que dejaron de ser válidas.
  const add = useCallback(
    (item: Parameters<typeof addLine>[1]) => save(key, addLine(cleaned(view), item)),
    [key, view],
  );
  const changeQuantity = useCallback(
    (id: string, q: number) => save(key, setQuantity(cleaned(view), id, q)),
    [key, view],
  );
  const remove = useCallback((id: string) => save(key, removeLine(cleaned(view), id)), [key, view]);
  const dismissRemoved = useCallback(() => save(key, cleaned(view)), [key, view]);
  /** Vacía el carrito (tras crear el pedido). */
  const clear = useCallback(() => save(key, EMPTY_CART), [key]);

  return { view, add, changeQuantity, remove, dismissRemoved, clear };
}

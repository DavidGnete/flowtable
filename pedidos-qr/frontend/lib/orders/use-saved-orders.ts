"use client";

import { useSyncExternalStore } from "react";

import { addSavedOrder, ordersStorageKey, parseSavedOrders, type SavedOrder } from "./saved";

// Almacén externo sobre localStorage (igual que el carrito). Si no hay
// localStorage (navegación privada en algunos navegadores), se usa memoria.

const memory = new Map<string, string>();
const cache = new Map<string, { raw: string | null; list: SavedOrder[] }>();
const listeners = new Set<() => void>();
const EMPTY: SavedOrder[] = [];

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

function snapshot(key: string): SavedOrder[] {
  const raw = readRaw(key);
  const hit = cache.get(key);
  if (hit && hit.raw === raw) return hit.list;
  const list = parseSavedOrders(raw);
  cache.set(key, { raw, list });
  return list;
}

function subscribe(onChange: () => void): () => void {
  listeners.add(onChange);
  window.addEventListener("storage", onChange);
  return () => {
    listeners.delete(onChange);
    window.removeEventListener("storage", onChange);
  };
}

/** Guarda un pedido recién creado al inicio de la lista de ese QR. */
export function saveOrder(qrToken: string, order: SavedOrder): void {
  const key = ordersStorageKey(qrToken);
  writeRaw(key, JSON.stringify(addSavedOrder(snapshot(key), order)));
  listeners.forEach((l) => l());
}

export function useSavedOrders(qrToken: string): SavedOrder[] {
  const key = ordersStorageKey(qrToken);
  return useSyncExternalStore(
    subscribe,
    () => snapshot(key),
    () => EMPTY,
  );
}

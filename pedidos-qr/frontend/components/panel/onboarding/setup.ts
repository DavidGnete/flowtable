"use client";

import { useCallback, useMemo, useSyncExternalStore } from "react";

import { getCatalog, getStore, getTheme, listPoints } from "@/lib/panel/api";
import {
  emptyMarks,
  isThemeCustomized,
  marksStorageKey,
  parseMarks,
  type Marks,
  type SetupFacts,
} from "@/lib/panel/onboarding";
import type { AdminCategory, Point, Store, Theme } from "@/lib/panel/types";
import presets from "@/lib/theme/presets.json";

/** Todo lo que la guía necesita del local, en una sola carga. */
export type Setup = { store: Store; categories: AdminCategory[]; points: Point[]; theme: Theme };

export async function loadSetup(slug: string): Promise<Setup> {
  const [store, categories, points, theme] = await Promise.all([
    getStore(slug),
    getCatalog(slug),
    listPoints(slug),
    getTheme(slug),
  ]);
  return { store, categories, points, theme };
}

export function setupFacts(s: Setup): SetupFacts {
  return {
    productCount: s.categories.reduce((n, c) => n + c.products.length, 0),
    extraPointCount: s.points.filter((p) => p.isActive && p.kind !== "storefront").length,
    themeCustomized: isThemeCustomized(s.theme, s.store.businessType, presets),
    isOpen: s.store.isOpen,
  };
}

const CHANGED = "pqr:empezar-marks";

function subscribe(cb: () => void) {
  window.addEventListener("storage", cb);
  window.addEventListener(CHANGED, cb);
  return () => {
    window.removeEventListener("storage", cb);
    window.removeEventListener(CHANGED, cb);
  };
}

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

/** Pasos confirmados o saltados en este navegador (localStorage, por local). */
export function useMarks(slug: string): [Marks, (fn: (m: Marks) => Marks) => void] {
  const key = marksStorageKey(slug);
  const raw = useSyncExternalStore(
    subscribe,
    () => read(key),
    () => null,
  );
  const marks = useMemo(() => (raw ? parseMarks(raw) : emptyMarks), [raw]);
  const update = useCallback(
    (fn: (m: Marks) => Marks) => {
      try {
        window.localStorage.setItem(key, JSON.stringify(fn(parseMarks(read(key)))));
      } catch {
        // Sin localStorage (modo privado estricto): la guía sigue funcionando con los datos reales.
      }
      window.dispatchEvent(new Event(CHANGED));
    },
    [key],
  );
  return [marks, update];
}

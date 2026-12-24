"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { ApiError, errorText } from "./errors";

export type Resource<T> = {
  data: T | undefined;
  error: string | null;
  loading: boolean;
  /** Vuelve a pedir los datos (mantiene los anteriores mientras llega). */
  reload: () => void;
  /** Reemplaza los datos en pantalla tras un cambio exitoso. */
  setData: (update: (prev: T | undefined) => T | undefined) => void;
};

/** true si el error dice que el local no existe (401 NO_STORE): hay que volver a /panel. */
export function isNoStore(err: unknown): boolean {
  return err instanceof ApiError && err.code === "NO_STORE";
}

/**
 * Pide datos al montar y cada vez que cambia `key`. `load` debe depender
 * solo de lo que está en `key`. Si el local no existe, vuelve a /panel.
 */
export function useResource<T>(key: string, load: () => Promise<T>): Resource<T> {
  const router = useRouter();
  const [state, setState] = useState<{ key: string; data?: T; error: string | null; done: boolean }>({
    key,
    error: null,
    done: false,
  });
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    let alive = true;
    load().then(
      (data) => alive && setState({ key, data, error: null, done: true }),
      (err: unknown) => {
        if (!alive) return;
        if (isNoStore(err)) router.replace("/panel");
        setState((s) => ({ ...s, key, error: errorText(err), done: true }));
      },
    );
    return () => {
      alive = false;
    };
    // `load` cambia en cada render; `key` resume de qué depende.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, nonce]);

  const reload = useCallback(() => setNonce((n) => n + 1), []);
  const setData = useCallback(
    (update: (prev: T | undefined) => T | undefined) =>
      setState((s) => ({ ...s, data: update(s.data) })),
    [],
  );

  const current = state.key === key;
  return {
    data: current ? state.data : undefined,
    error: current ? state.error : null,
    loading: !current || !state.done,
    reload,
    setData,
  };
}

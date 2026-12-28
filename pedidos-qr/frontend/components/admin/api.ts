// Acciones de /admin desde el navegador (contracts.md N2.5). Van a /api/admin
// en el mismo sitio: Next las reenvía a la API y el navegador manda solo la
// cookie dev_person. La API exige mismo origen (httpx.SameOrigin). Cada acción
// responde el Item actualizado; aquí no se usa porque después se vuelve a
// pedir la lista (router.refresh), que es la fuente de verdad.

import type { AdminKind } from "./types";
import { actionPath } from "./filters";

const MESSAGES: Record<string, string> = {
  REASON_REQUIRED: "Escribe el motivo. La persona dueña lo verá.",
  NOT_FOUND: "Eso ya no existe o ya fue eliminado. Recarga la página.",
  NOT_HIDDEN: "Ya no está oculto: alguien lo reactivó antes. Recarga la página.",
  INVALID_REQUEST: "Revisa los datos e intenta de nuevo.",
  MENU_NOT_SUPPORTED: "Este tipo de lugar no tiene menú digital.",
  FORBIDDEN: "Esta sección es solo para administradores.",
  NO_PERSON: "Elige una persona de prueba en la barra de arriba.",
  UNAUTHENTICATED: "Inicia sesión para continuar.",
  FORBIDDEN_ORIGIN: "Esta acción solo se puede hacer desde la plataforma. Recarga la página e intenta de nuevo.",
  RATE_LIMITED: "Hiciste muchas acciones seguidas. Espera un minuto e intenta de nuevo.",
  NETWORK: "No hay conexión con el servidor. Revisa tu internet e intenta de nuevo.",
};

/** Mensaje para mostrar a partir del código de error de la API. */
export function adminErrorMessage(status: number, code: string, apiMessage = ""): string {
  if (MESSAGES[code]) return MESSAGES[code];
  if (code === "VALIDATION_ERROR" && apiMessage) return apiMessage;
  if (status === 404) return MESSAGES.NOT_FOUND;
  if (status >= 500) return "Algo falló de nuestro lado. Intenta de nuevo en un momento.";
  return apiMessage || "No pudimos completar la acción. Intenta de nuevo.";
}

export class AdminActionError extends Error {}

async function post(path: string, body?: unknown): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      method: "POST",
      headers: { Accept: "application/json", ...(body !== undefined ? { "Content-Type": "application/json" } : {}) },
      body: body !== undefined ? JSON.stringify(body) : undefined,
      cache: "no-store",
    });
  } catch {
    throw new AdminActionError(MESSAGES.NETWORK);
  }
  if (res.ok) return;
  const data: unknown = await res.json().catch(() => null);
  const err = (data as { error?: { code?: unknown; message?: unknown } } | null)?.error;
  const code = typeof err?.code === "string" ? err.code : "";
  const message = typeof err?.message === "string" ? err.message : "";
  throw new AdminActionError(adminErrorMessage(res.status, code, message));
}

export const hideItem = (kind: AdminKind, id: string, reason: string) =>
  post(actionPath(kind, id, "hide"), { reason: reason.trim() });

export const unhideItem = (kind: AdminKind, id: string) => post(actionPath(kind, id, "unhide"));

export const deleteItem = (kind: AdminKind, id: string, reason: string) =>
  post(actionPath(kind, id, "delete"), { reason: reason.trim() });

export const setMenuEnabled = (id: string, enabled: boolean) => post(actionPath("place", id, "menu"), { enabled });

// Mensajes de los errores de /api/me (contracts.md N2.3 y N2.4), en palabras
// del dueño. Lo demás (red, fotos, origen) lo traduce lib/panel/errors.

import { ApiError, errorText } from "@/lib/panel/errors";

const MESSAGES: Record<string, string> = {
  NO_PERSON: "Elige una persona de prueba en la barra de arriba para continuar.",
  UNAUTHENTICATED: "Inicia sesión para continuar.",
  PLACE_NOT_FOUND: "No encontramos ese lugar entre los tuyos.",
  EVENT_NOT_FOUND: "No encontramos ese evento entre los tuyos.",
  CITY_NOT_AVAILABLE: "Todavía no se puede publicar en esa ciudad.",
  PHOTO_LIMIT: "Ya tienes todas las fotos de tu plan. Quita una para subir otra.",
  LAST_PHOTO: "Una página publicada necesita al menos una foto. Sube otra antes de quitar esta.",
  NOT_READY: "Todavía faltan datos para publicar.",
  SUSPENDED: "Esta página está oculta por el equipo de la plataforma. No se puede publicar por ahora.",
  EVENT_ENDED: "Este evento ya terminó. Cambia la fecha para publicarlo.",
  INVALID_TIME: "El final tiene que ser después del inicio, y el evento puede durar hasta 30 días.",
  INVALID_URL: "El enlace del evento debe empezar por https:// y no llevar espacios.",
  PHOTO_NOT_FOUND: "Esa foto ya no existe. Recarga la página.",
  RATE_LIMITED: "Hiciste muchos cambios seguidos. Espera un minuto e intenta de nuevo.",
};

/** Error propio del editor (falta un dato antes de llamar a la API). Su mensaje se muestra tal cual. */
export class EditorError extends Error {}

/** Códigos en los que el mensaje de la API dice mejor qué campo falla. */
const PREFER_API = new Set(["VALIDATION_ERROR"]);

/** Texto para mostrar de cualquier error de /api/me. */
export function editorErrorText(err: unknown): string {
  if (err instanceof EditorError) return err.message;
  if (err instanceof ApiError) {
    if (PREFER_API.has(err.code) && err.message) return err.message;
    return MESSAGES[err.code] ?? err.message;
  }
  return errorText(err);
}

/** `details.missing` de un 422 NOT_READY, si viene. */
export function missingFromError(err: unknown): string[] | null {
  if (!(err instanceof ApiError) || err.code !== "NOT_READY") return null;
  const m = err.details.missing;
  return Array.isArray(m) ? m.filter((x): x is string => typeof x === "string") : [];
}

export function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && err.status === 404;
}

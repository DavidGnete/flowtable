// Errores de la API traducidos a mensajes para el dueño, sin jerga técnica.
// Forma de la API: {"error": {"code", "message", "details"}}.

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: Record<string, unknown>;

  constructor(status: number, code: string, message: string, details: Record<string, unknown> = {}) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

const messages: Record<string, string> = {
  NO_STORE: "No encontramos ese local. Elige uno de la lista.",
  UNAUTHENTICATED: "Inicia sesión para usar el panel.",
  NETWORK: "No hay conexión con el servidor. Revisa tu internet e intenta de nuevo.",
  INTERNAL: "Algo falló de nuestro lado. Intenta de nuevo en un momento.",
  NOT_FOUND: "Eso ya no existe. Recarga la página.",
  INVALID_REQUEST: "Revisa los datos del formulario e intenta de nuevo.",
  VALIDATION: "Revisa los datos del formulario e intenta de nuevo.",
  THEME_CONTRAST: "Algunos colores no se leen bien juntos. Prueba un color de marca más oscuro o más claro.",
  VALIDATION_ERROR: "Revisa los datos del formulario e intenta de nuevo.",
  CATEGORY_NOT_EMPTY: "Esta categoría todavía tiene productos. Archívalos o muévelos antes de borrarla.",
  CATEGORY_HAS_ORDERS: "Esta categoría tiene pedidos. Ocúltala en vez de borrarla.",
  INVALID_CATEGORY: "Esa categoría ya no existe. Recarga la página y elige otra.",
  CATEGORY_NOT_FOUND: "Esa categoría ya no existe. Recarga la página.",
  PRODUCT_NOT_FOUND: "Ese producto ya no existe. Recarga la página.",
  POINT_NOT_FOUND: "Ese punto QR ya no existe. Recarga la página.",
  IMAGE_NOT_FOUND: "No encontramos esa foto. Súbela de nuevo.",
  INVALID_IMAGE_KEY: "Hubo un problema con la foto o el QR. Súbelo de nuevo.",
  INVALID_IDS: "La lista cambió mientras ordenabas. Recarga la página e intenta de nuevo.",
  SKU_TAKEN: "Ya tienes otro producto con ese código.",
  INVALID_IMAGE: "No pudimos leer esa foto. Usa una imagen JPG, PNG o WebP.",
  IMAGE_TOO_LARGE: "La foto pesa más de 5 MB. Usa una más liviana.",
  LABEL_TAKEN: "Ya tienes un punto con ese nombre. Usa otro.",
  ALREADY_PAID: "Este pedido ya estaba pagado.",
  INVALID_TRANSITION: "Ese pedido cambió de estado. Ya actualizamos el tablero.",
  REASON_REQUIRED: "Escribe el motivo. Tu cliente lo verá.",
  // En el panel, solo la subida de fotos responde RATE_LIMITED (contracts.md §5).
  RATE_LIMITED: "Subiste muchas fotos seguidas. Espera un minuto e intenta de nuevo.",
  IMAGE_TOO_MANY_PIXELS: "Esa foto es demasiado grande. Usa una de menos de 24 megapíxeles.",
  BUSY: "Estamos procesando otras fotos. Intenta de nuevo en unos segundos.",
  FORBIDDEN_ORIGIN: "Esta acción solo se puede hacer desde el panel. Abre el panel y vuelve a intentarlo.",
  UNSUPPORTED_MEDIA_TYPE: "No pudimos enviar los datos. Recarga la página e intenta de nuevo.",
  // Pagos por transferencia (contracts.md §6).
  NO_PAYMENT_METHODS: "Para recibir transferencias, agrega al menos una cuenta activa.",
  NO_PAYMENT_OPTION: "Deja al menos una forma de pago activa: en caja o por transferencia.",
  NEW_PROOF: "Llegó una captura nueva. Revísala antes de responder.",
  NOTHING_TO_REJECT: "Ese pedido ya no tiene un pago por revisar. Ya actualizamos el tablero.",
  PREPAY_REQUIRED: "Para preparar sin pago, activa “Preparar antes de confirmar el pago” en Ajustes.",
  PROOF_NOT_FOUND: "No encontramos esa captura. Recarga la página.",
  ORDER_NOT_FOUND: "Ese pedido ya no existe. Recarga la página.",
};

// Para estos códigos el mensaje de la API es más preciso (dice qué campo falla).
const preferApi = new Set(["VALIDATION_ERROR", "INVALID_REQUEST"]);

/** Mensaje para mostrar: el nuestro si conocemos el código; si no, el de la API. */
export function friendlyMessage(code: string, apiMessage: string, status: number): string {
  if (preferApi.has(code) && apiMessage) return apiMessage;
  if (messages[code]) return messages[code];
  if (apiMessage) return apiMessage;
  if (status === 413) return messages.IMAGE_TOO_LARGE;
  if (status >= 500) return messages.INTERNAL;
  return "No pudimos completar la acción. Intenta de nuevo.";
}

/** Construye el ApiError a partir del estado HTTP y el cuerpo (si se pudo leer). */
export function parseApiError(status: number, body: unknown): ApiError {
  let code = status >= 500 ? "INTERNAL" : "UNKNOWN";
  let apiMessage = "";
  let details: Record<string, unknown> = {};
  if (body && typeof body === "object" && "error" in body) {
    const e = (body as { error: unknown }).error;
    if (e && typeof e === "object") {
      const rec = e as Record<string, unknown>;
      if (typeof rec.code === "string") code = rec.code;
      if (typeof rec.message === "string") apiMessage = rec.message;
      if (rec.details && typeof rec.details === "object") {
        details = rec.details as Record<string, unknown>;
      }
    }
  }
  if (code === "UNKNOWN" && status === 404) code = "NOT_FOUND";
  let message = friendlyMessage(code, apiMessage, status);
  const labels = details.labels;
  if (code === "LABEL_TAKEN" && Array.isArray(labels) && labels.length > 0) {
    const names = labels.filter((l): l is string => typeof l === "string").join(", ");
    if (names) message = `Ya tienes ${labels.length === 1 ? "un punto llamado" : "puntos llamados"} ${names}. Usa otros nombres.`;
  }
  return new ApiError(status, code, message, details);
}

/** Texto de cualquier error atrapado, para mostrarlo en pantalla. */
export function errorText(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  return messages.NETWORK;
}

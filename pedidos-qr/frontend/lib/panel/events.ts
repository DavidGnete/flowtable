// Aviso entre pantallas del panel: el local cambió (nombre, abierto/cerrado).
export const STORE_CHANGED = "pqr:panel-store-changed";

export function notifyStoreChanged(): void {
  if (typeof window !== "undefined") window.dispatchEvent(new Event(STORE_CHANGED));
}

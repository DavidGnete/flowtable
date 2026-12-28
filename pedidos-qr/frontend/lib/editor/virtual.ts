// Enlace de un evento virtual (contracts.md N2.4): obligatorio, empieza por
// https://, sin espacios y de 500 caracteres o menos. No se conecta con
// ninguna plataforma: solo se guarda y se muestra.

export const MAX_JOIN_URL = 500;

/** Qué está mal con el enlace, o null si sirve. */
export function joinUrlError(raw: string): string | null {
  const url = raw.trim();
  if (!url) return "Pega el enlace de tu evento virtual. Es obligatorio.";
  if (url.length > MAX_JOIN_URL) return `El enlace es muy largo (máximo ${MAX_JOIN_URL} caracteres).`;
  if (!url.toLowerCase().startsWith("https://")) return "El enlace debe empezar por https://";
  if (/[\s<>"]/.test(url)) return "El enlace no puede tener espacios.";
  if (!joinUrlDomain(url)) return "Revisa el enlace: no parece una dirección web.";
  return null;
}

/** "meet.google.com" de "https://meet.google.com/abc-defg-hij"; null si no es https válido. */
export function joinUrlDomain(raw: string): string | null {
  try {
    const u = new URL(raw.trim());
    if (u.protocol !== "https:" || !u.hostname.includes(".")) return null;
    return u.hostname.replace(/^www\./, "");
  } catch {
    return null;
  }
}

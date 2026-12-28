// Persona de prueba (contracts.md N2.2 y N2.6). Mientras no hay login (N5),
// en desarrollo se elige una persona de la lista de GET /api/dev/persons y su
// id viaja en la cookie `dev_person`:
//   - el navegador la manda sola en cada /api/... (mismo sitio);
//   - el servidor de Next la reenvía como X-Dev-Person (devPersonHeaders).
// Fuera de desarrollo nada de esto existe: la barra no se pinta y no se
// reenvía ninguna cabecera.
//
// Este archivo es lógica pura (sin next/headers) para poder probarla.

export const DEV_PERSON_COOKIE = "dev_person";
export const DEV_PERSON_HEADER = "X-Dev-Person";

/** Un año: la persona elegida se recuerda entre sesiones de desarrollo. */
const COOKIE_MAX_AGE = 60 * 60 * 24 * 365;

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export type DevPerson = { id: string; name: string; isAdmin: boolean };

/** El selector solo existe en desarrollo (APP_ENV=development, leído al pedir). */
export function devPersonsEnabled(env: NodeJS.ProcessEnv = process.env): boolean {
  return env.APP_ENV === "development";
}

/** Solo un UUID es un id de persona; cualquier otra cosa se ignora. */
export function isDevPersonId(value: unknown): value is string {
  return typeof value === "string" && UUID.test(value);
}

/**
 * Cabeceras para los fetch del servidor de Next hacia la API, a partir del
 * valor de la cookie. Vacío fuera de desarrollo o si la cookie no es un UUID
 * (así nunca se reenvía texto arbitrario del navegador).
 */
export function devPersonHeadersFrom(
  cookieValue: string | null | undefined,
  env: NodeJS.ProcessEnv = process.env,
): Record<string, string> {
  if (!devPersonsEnabled(env) || !isDevPersonId(cookieValue)) return {};
  return { [DEV_PERSON_HEADER]: cookieValue.toLowerCase() };
}

/** Texto para `document.cookie` que elige la persona (path /, SameSite=Lax). */
export function devPersonCookie(id: string): string {
  if (!isDevPersonId(id)) throw new Error("dev_person: id inválido");
  return `${DEV_PERSON_COOKIE}=${id.toLowerCase()}; Path=/; Max-Age=${COOKIE_MAX_AGE}; SameSite=Lax`;
}

/** Texto para `document.cookie` que olvida la persona. */
export function clearDevPersonCookie(): string {
  return `${DEV_PERSON_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax`;
}

/**
 * Lista de GET /api/dev/persons ({ persons: [{ id, name, isAdmin }] }).
 * Descarta lo que no cumple la forma; nunca lanza.
 */
export function parseDevPersons(body: unknown): DevPerson[] {
  if (!body || typeof body !== "object") return [];
  const list = (body as { persons?: unknown }).persons;
  if (!Array.isArray(list)) return [];
  const out: DevPerson[] = [];
  for (const raw of list) {
    if (!raw || typeof raw !== "object") continue;
    const p = raw as Record<string, unknown>;
    if (!isDevPersonId(p.id) || typeof p.name !== "string" || p.name.trim() === "") continue;
    out.push({ id: p.id.toLowerCase(), name: p.name.trim(), isAdmin: p.isAdmin === true });
  }
  return out;
}

/** La persona de la cookie, si sigue en la lista. */
export function findDevPerson(persons: DevPerson[], id: string | null | undefined): DevPerson | null {
  if (!isDevPersonId(id)) return null;
  const want = id.toLowerCase();
  return persons.find((p) => p.id === want) ?? null;
}

/** Guarda (o borra, con null) la persona elegida. Solo en el navegador. */
export function saveDevPersonCookie(id: string | null): void {
  document.cookie = id ? devPersonCookie(id) : clearDevPersonCookie();
}

export type DevNavLink = { href: string; label: string };

/**
 * Enlaces de la barra de prueba para moverse entre pantallas. "Admin" solo si
 * la persona elegida es admin. Fuera de desarrollo, ninguno.
 */
export function devNavLinks(current: DevPerson | null, env: NodeJS.ProcessEnv = process.env): DevNavLink[] {
  if (!devPersonsEnabled(env)) return [];
  const links: DevNavLink[] = [
    { href: "/", label: "Inicio" },
    { href: "/publicar", label: "Publicar" },
    { href: "/panel", label: "Mi panel" },
  ];
  if (current?.isAdmin) links.push({ href: "/admin", label: "Admin" });
  return links;
}

/** El enlace de la barra que corresponde a la ruta actual (el más específico). */
export function activeDevLink(links: DevNavLink[], pathname: string): string | null {
  let best: string | null = null;
  for (const l of links) {
    const match = l.href === "/" ? pathname === "/" : pathname === l.href || pathname.startsWith(`${l.href}/`);
    if (match && (best === null || l.href.length > best.length)) best = l.href;
  }
  return best;
}

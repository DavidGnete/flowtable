// Persona de prueba del lado del servidor de Next (contracts.md N2.2 y N2.6).
// No importar en componentes de cliente: usa next/headers y la URL interna.

import { cookies, headers } from "next/headers";

import { forwardedClientIP } from "@/lib/plataforma/client-ip";

import {
  DEV_PERSON_COOKIE,
  devPersonHeadersFrom,
  devPersonsEnabled,
  isDevPersonId,
  parseDevPersons,
  type DevPerson,
} from "./person";

const API = (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(/\/$/, "");

/** Id de la persona elegida (cookie dev_person), solo en desarrollo y si es un UUID. */
export async function currentDevPersonId(): Promise<string | null> {
  if (!devPersonsEnabled()) return null;
  const value = (await cookies()).get(DEV_PERSON_COOKIE)?.value;
  return isDevPersonId(value) ? value.toLowerCase() : null;
}

/**
 * Cabeceras para los fetch del servidor de Next hacia /api/me y /api/admin:
 * `X-Dev-Person` a partir de la cookie. Vacío fuera de desarrollo.
 *
 *   fetch(`${API}/api/me/places`, { headers: { ...(await devPersonHeaders()) } })
 */
export async function devPersonHeaders(): Promise<Record<string, string>> {
  if (!devPersonsEnabled()) return {};
  return devPersonHeadersFrom((await cookies()).get(DEV_PERSON_COOKIE)?.value);
}

/**
 * Cabeceras completas para llamar a la API desde el servidor de Next: JSON,
 * la IP del visitante (para el límite por IP) y la persona de prueba.
 */
export async function serverApiHeaders(): Promise<Record<string, string>> {
  const ip = forwardedClientIP((await headers()).get("x-forwarded-for"));
  return {
    Accept: "application/json",
    ...(ip ? { "X-Forwarded-For": ip } : {}),
    ...(await devPersonHeaders()),
  };
}

export type DevPersonsResult = { kind: "ok"; persons: DevPerson[] } | { kind: "unavailable" };

/** GET /api/dev/persons. Si la API no responde (o no está en modo dev), "unavailable". */
export async function getDevPersons(): Promise<DevPersonsResult> {
  if (!devPersonsEnabled()) return { kind: "unavailable" };
  try {
    const res = await fetch(`${API}/api/dev/persons`, {
      cache: "no-store",
      headers: await serverApiHeaders(),
    });
    if (!res.ok) return { kind: "unavailable" };
    return { kind: "ok", persons: parseDevPersons(await res.json()) };
  } catch {
    return { kind: "unavailable" };
  }
}

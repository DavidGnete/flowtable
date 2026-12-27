// Configuración de la plataforma que sale del ambiente. Todo se lee en tiempo
// de petición (no al compilar), para que la misma imagen sirva en cada ambiente.

/** El nombre no está decidido: vive en una sola variable (SKILL.md, regla 12). */
export function platformName(): string {
  return process.env.NEXT_PUBLIC_PLATFORM_NAME?.trim() || "[Nombre]";
}

/** URL base pública del sitio, sin barra final. La misma que usa la API. */
export function publicBaseURL(env: NodeJS.ProcessEnv = process.env): string {
  return (env.PUBLIC_BASE_URL?.trim() || "http://localhost:3000").replace(/\/+$/, "");
}

/** Solo producción se deja indexar (N1.5). Cualquier otro valor, o ninguno, no. */
export function isIndexable(env: NodeJS.ProcessEnv = process.env): boolean {
  return env.APP_ENV === "production";
}

/**
 * Datos simulados mientras la API pública no existe. Nunca en producción.
 * Se activa con PLATFORM_API_MOCK=1.
 */
export function mockEnabled(env: NodeJS.ProcessEnv = process.env): boolean {
  return env.PLATFORM_API_MOCK === "1" && env.APP_ENV !== "production";
}

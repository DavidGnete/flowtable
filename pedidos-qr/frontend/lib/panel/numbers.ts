// Conversiones entre lo que escribe el dueño y lo que guarda la API.
// Dinero en centavos enteros (regla 6); impuesto en puntos básicos (bps).

/**
 * "28000", "28.000" o "$ 28.000" → 2_800_000 centavos.
 * Solo pesos enteros: los puntos se toman como separador de miles.
 * Devuelve null si no es un número válido (vacío, letras, decimales, negativo).
 */
export function pesosToCents(input: string): number | null {
  const clean = input.trim().replace(/^\$/, "").replace(/\s/g, "");
  if (clean === "") return null;
  // Con puntos, deben ser grupos de miles bien formados: 1.000, 28.000.
  if (clean.includes(".") && !/^\d{1,3}(\.\d{3})+$/.test(clean)) return null;
  const digits = clean.replace(/\./g, "");
  if (!/^\d+$/.test(digits)) return null;
  const pesos = Number(digits);
  if (!Number.isSafeInteger(pesos * 100)) return null;
  return pesos * 100;
}

/** 2_800_000 → "28000", para el valor inicial de un campo. */
export function centsToPesosInput(cents: number): string {
  return String(Math.round(cents / 100));
}

/**
 * "8" → 800, "19" → 1900, "8,5" o "8.5" → 850. Entre 0 y 100 %, hasta dos
 * decimales. Devuelve null si no es válido.
 */
export function percentToBps(input: string): number | null {
  const clean = input.trim().replace(/%$/, "").trim().replace(",", ".");
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(clean)) return null;
  const bps = Math.round(Number(clean) * 100);
  if (bps < 0 || bps > 10000) return null;
  return bps;
}

/** 800 → "8", 850 → "8,5", 1900 → "19". */
export function bpsToPercentInput(bps: number): string {
  const whole = Math.trunc(bps / 100);
  const rest = bps % 100;
  if (rest === 0) return String(whole);
  return `${whole},${String(rest).padStart(2, "0").replace(/0$/, "")}`;
}

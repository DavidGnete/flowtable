// Contraste WCAG para avisar al dueño antes de guardar el diseño. El servidor
// valida otra vez (internal/tenant/theme): esto solo adelanta el aviso.

const HEX = /^#[0-9a-f]{6}$/;

export const MIN_CONTRAST = 4.5;
const WHITE = "#ffffff";
const NEAR_BLACK = "#14181c";

function luminance(hex: string): number | null {
  if (!HEX.test(hex)) return null;
  const ch = (i: number) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * ch(1) + 0.7152 * ch(3) + 0.0722 * ch(5);
}

/** Razón de contraste entre dos colores #rrggbb (1 a 21). Con un color inválido, 1. */
export function contrast(a: string, b: string): number {
  const la = luminance(a.toLowerCase());
  const lb = luminance(b.toLowerCase());
  if (la === null || lb === null) return 1;
  const [hi, lo] = la > lb ? [la, lb] : [lb, la];
  return (hi + 0.05) / (lo + 0.05);
}

/** Texto sobre el color de marca: blanco o casi negro, el que más contraste (igual que el servidor). */
export function onBrand(brand: string): string {
  return contrast(brand, WHITE) >= contrast(brand, NEAR_BLACK) ? WHITE : NEAR_BLACK;
}

const pairWords: Record<string, string> = {
  "onBrand/brand": "el texto de los botones sobre tu color de marca",
  "text/background": "el texto sobre el fondo",
  "text/surface": "el texto sobre las tarjetas",
  "muted/background": "el texto secundario sobre el fondo",
  "muted/surface": "el texto secundario sobre las tarjetas",
};

/** Un par que falla, en palabras. Acepta "a/b", "a-b", ["a","b"] o {a,b}/{fg,bg}. */
export function describePair(pair: unknown): string {
  let key = "";
  if (typeof pair === "string") key = pair.replace(/[-:, ]+/g, "/");
  else if (Array.isArray(pair) && pair.length >= 2) key = `${pair[0]}/${pair[1]}`;
  else if (pair && typeof pair === "object") {
    const p = pair as Record<string, unknown>;
    const a = p.a ?? p.fg ?? p.foreground ?? p.first;
    const b = p.b ?? p.bg ?? p.background ?? p.second;
    if (typeof a === "string" && typeof b === "string") key = `${a}/${b}`;
  }
  if (pairWords[key]) return pairWords[key];
  const [a, b] = key.split("/");
  if (a && b && pairWords[`${b}/${a}`]) return pairWords[`${b}/${a}`];
  return "algunos textos sobre su fondo";
}

/** Mensaje completo para un error THEME_CONTRAST con details.pairs. */
export function contrastMessage(pairs: unknown): string {
  const list = Array.isArray(pairs) ? pairs.map(describePair) : [];
  const unique = [...new Set(list)];
  if (unique.length === 0) {
    return "Algunos colores no se leen bien juntos. Prueba un color de marca más oscuro o más claro.";
  }
  return `No se lee bien ${unique.join(", ")}. Prueba un color de marca más oscuro o más claro.`;
}

/** Aviso antes de guardar si el color de marca no deja leer el texto de los botones. */
export function brandWarning(brand: string): string | null {
  if (!HEX.test(brand.toLowerCase())) return "Elige un color válido.";
  if (contrast(brand, onBrand(brand)) < MIN_CONTRAST) {
    return "Con este color, el texto de los botones no se lee bien. Prueba uno más oscuro o más claro.";
  }
  return null;
}

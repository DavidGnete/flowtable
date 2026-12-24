// Guía para dejar un local nuevo funcionando (/panel/[slug]/empezar).
// Lógica pura, sin React, para probarla. El estado de cada paso sale de los
// datos reales del local; en localStorage solo se recuerda lo que los datos
// no pueden decir ("ya revisé mi negocio", "me sirve un solo QR", "me gusta
// este estilo") y qué pasos saltó el dueño.
// Regla 10: el tipo de negocio solo cambia textos y valores sugeridos.

export type StepId = "negocio" | "productos" | "qr" | "estilo" | "abrir";
export type StepState = "done" | "skipped" | "todo";

export const STEPS: { id: StepId; title: string; hint: string }[] = [
  { id: "negocio", title: "Tu negocio", hint: "Confirma el nombre, la propina y cómo atiendes." },
  { id: "productos", title: "Tus productos", hint: "Sube lo que vendes con foto y precio." },
  { id: "qr", title: "Tus QR", hint: "Crea los QR donde piden tus clientes e imprímelos." },
  { id: "estilo", title: "Tu estilo", hint: "Elige cómo se ve tu catálogo." },
  { id: "abrir", title: "Abrir", hint: "Haz un pedido de prueba y abre tu local." },
];

export const TOTAL_STEPS = STEPS.length;

/** Lo que se sabe del local por la API. */
export type SetupFacts = {
  productCount: number;
  /** QR activos además del "Local" (mesas, barra, mostrador). */
  extraPointCount: number;
  /** El tema ya no es el que se puso al crear el local. */
  themeCustomized: boolean;
  isOpen: boolean;
};

/** Lo que se recuerda en este navegador. */
export type Marks = { confirmed: StepId[]; skipped: StepId[] };

export const emptyMarks: Marks = { confirmed: [], skipped: [] };

const stepIds = new Set<string>(STEPS.map((s) => s.id));

function isStepId(v: unknown): v is StepId {
  return typeof v === "string" && stepIds.has(v);
}

/** Lee lo guardado en localStorage. Cualquier cosa rara vale como vacío. */
export function parseMarks(raw: string | null | undefined): Marks {
  if (!raw) return emptyMarks;
  try {
    const v: unknown = JSON.parse(raw);
    if (!v || typeof v !== "object") return emptyMarks;
    const o = v as Record<string, unknown>;
    const list = (x: unknown) => (Array.isArray(x) ? [...new Set(x.filter(isStepId))] : []);
    return { confirmed: list(o.confirmed), skipped: list(o.skipped) };
  } catch {
    return emptyMarks;
  }
}

export function marksStorageKey(slug: string): string {
  return `pqr:empezar:${slug}`;
}

/** Marca un paso como revisado (y deja de estar saltado). */
export function confirmStep(m: Marks, id: StepId): Marks {
  return {
    confirmed: m.confirmed.includes(id) ? m.confirmed : [...m.confirmed, id],
    skipped: m.skipped.filter((s) => s !== id),
  };
}

export function skipStep(m: Marks, id: StepId): Marks {
  return { confirmed: m.confirmed, skipped: m.skipped.includes(id) ? m.skipped : [...m.skipped, id] };
}

export function stepStates(f: SetupFacts, m: Marks): Record<StepId, StepState> {
  const ok = (id: StepId) => m.confirmed.includes(id);
  const done: Record<StepId, boolean> = {
    // Si ya hay productos, el dueño pasó por aquí: no hace falta confirmarlo.
    negocio: ok("negocio") || f.productCount > 0,
    productos: f.productCount > 0,
    // "Un solo QR para todo el local" es una elección válida: se confirma.
    qr: f.extraPointCount > 0 || ok("qr"),
    estilo: f.themeCustomized || ok("estilo"),
    abrir: f.isOpen,
  };
  const out = {} as Record<StepId, StepState>;
  for (const { id } of STEPS) out[id] = done[id] ? "done" : m.skipped.includes(id) ? "skipped" : "todo";
  return out;
}

export function doneCount(states: Record<StepId, StepState>): number {
  return STEPS.filter((s) => states[s.id] === "done").length;
}

export function isSetupComplete(states: Record<StepId, StepState>): boolean {
  return doneCount(states) === TOTAL_STEPS;
}

/**
 * Por dónde seguir: el primer paso pendiente que no se saltó; si solo quedan
 * saltados, el primero de ellos; si todo está listo, null.
 */
export function nextStep(states: Record<StepId, StepState>): StepId | null {
  return (
    STEPS.find((s) => states[s.id] === "todo")?.id ??
    STEPS.find((s) => states[s.id] === "skipped")?.id ??
    null
  );
}

export function stepIndex(id: StepId): number {
  return STEPS.findIndex((s) => s.id === id);
}

/** El paso que sigue en orden (el último se queda en el último). */
export function followingStep(id: StepId): StepId {
  const i = stepIndex(id);
  return STEPS[Math.min(i + 1, TOTAL_STEPS - 1)].id;
}

export function previousStep(id: StepId): StepId {
  return STEPS[Math.max(stepIndex(id) - 1, 0)].id;
}

/** "Paso 2 de 5". */
export function stepLabel(id: StepId): string {
  return `Paso ${stepIndex(id) + 1} de ${TOTAL_STEPS}`;
}

// --- Valores iniciales y textos por tipo de negocio (contracts.md, sección 1) ---

const initialPresets: Record<string, string> = {
  restaurant: "horno",
  bar: "barra",
  cafe: "grano",
  bakery: "miga",
  store: "vitrina",
  other: "vitrina",
};

export function initialPreset(businessType: string): string {
  return initialPresets[businessType] ?? "vitrina";
}

/**
 * true si el dueño ya cambió el tema con que nació el local: otro estilo,
 * otro color de marca, o subió logo o portada.
 */
export function isThemeCustomized(
  theme: { preset: string; brand: string; logoKey?: unknown; coverKey?: unknown },
  businessType: string,
  presetBrands: Record<string, { brand: string }>,
): boolean {
  if (theme.preset !== initialPreset(businessType)) return true;
  const base = presetBrands[theme.preset]?.brand;
  if (base && theme.brand.toLowerCase() !== base.toLowerCase()) return true;
  return Boolean(theme.logoKey) || Boolean(theme.coverKey);
}

export type ProductExamples = { category: string; product: string; price: string };

const examples: Record<string, ProductExamples> = {
  restaurant: { category: "Pizzas", product: "Pizza margarita", price: "28000" },
  bar: { category: "Cócteles", product: "Mojito", price: "24000" },
  cafe: { category: "Bebidas calientes", product: "Capuchino", price: "7500" },
  bakery: { category: "Panes", product: "Pan de bono", price: "3500" },
  store: { category: "Papelería", product: "Cuaderno argollado", price: "12000" },
  other: { category: "Lo más vendido", product: "Tu producto estrella", price: "20000" },
};

/** Textos de ejemplo para los campos ("Ej.: Pizza margarita"). */
export function productExamples(businessType: string): ProductExamples {
  return examples[businessType] ?? examples.other;
}

export type BusinessCopy = {
  tipsLabel: string;
  tipsHint: string;
  prepLabel: string;
  prepOn: string;
  prepOff: string;
};

const hospitality = new Set(["restaurant", "bar", "cafe"]);

const prepLabels: Record<string, string> = {
  restaurant: "Cocinas los pedidos antes de entregarlos",
  bar: "Preparas las bebidas antes de entregarlas",
  cafe: "Preparas las bebidas y la comida antes de entregarlas",
  bakery: "Preparas algo antes de entregarlo (café, sánduches)",
};

/** Propina y preparación, en palabras de cada negocio. */
export function businessCopy(businessType: string): BusinessCopy {
  return {
    tipsLabel: "Pedir propina",
    tipsHint: hospitality.has(businessType)
      ? "Es voluntaria: tu cliente elige 5\u00a0%, 10\u00a0%, 15\u00a0% o nada al pedir."
      : "Es voluntaria. En la mayoría de tiendas no se pide.",
    prepLabel: prepLabels[businessType] ?? "Alistas los pedidos antes de entregarlos",
    prepOn: "En Caja verás tus pedidos en Nuevos, Preparando y Listos.",
    prepOff: "Entregas de inmediato: en Caja verás Por cobrar y Por entregar.",
  };
}

// --- Puntos QR ---

export type PlaceChoice = "tables" | "bar" | "counter" | "single";

const suggestedPlaces: Record<string, PlaceChoice> = {
  restaurant: "tables",
  bar: "bar",
  cafe: "counter",
  bakery: "counter",
  store: "single",
  other: "single",
};

/** La respuesta más común a "¿Dónde piden tus clientes?" según el negocio. */
export function suggestedPlace(businessType: string): PlaceChoice {
  return suggestedPlaces[businessType] ?? "single";
}

export const placePoints: Record<"bar" | "counter", { label: string; kind: "bar" | "counter" }> = {
  bar: { label: "Barra", kind: "bar" },
  counter: { label: "Mostrador", kind: "counter" },
};

/**
 * Qué mesas crear para tener "Mesa 1" a "Mesa n" sin repetir las que ya
 * existen. null si ya están todas (o n no es válido).
 */
export function tablesToCreate(
  existingLabels: string[],
  n: number,
  prefix = "Mesa",
): { from: number; to: number } | null {
  if (!Number.isInteger(n) || n < 1 || n > 100) return null;
  const re = new RegExp(`^${prefix}\\s+(\\d+)$`, "i");
  let max = 0;
  for (const l of existingLabels) {
    const m = re.exec(l.trim());
    if (m) max = Math.max(max, Number(m[1]));
  }
  if (max >= n) return null;
  return { from: max + 1, to: n };
}

/** Lee "¿Cuántas mesas tienes?": entero de 1 a 100, o null. */
export function parseTableCount(input: string): number | null {
  const t = input.trim();
  if (!/^\d{1,3}$/.test(t)) return null;
  const n = Number(t);
  return n >= 1 && n <= 100 ? n : null;
}

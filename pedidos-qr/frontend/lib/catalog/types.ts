// Forma de GET /api/public/catalog/{qrToken} (backend/internal/catalog/public.go).

export type Font = "editorial" | "cercana" | "directa";
export type Radius = "recto" | "suave" | "redondo";
export type Layout = "fotos" | "lista" | "carta";

export type Theme = {
  preset: string;
  brand: string;
  onBrand: string;
  background: string;
  surface: string;
  text: string;
  muted: string;
  border: string;
  font: Font;
  radius: Radius;
  layout: Layout;
  /** Llaves de imagen (POST /panel/images) del logo y la portada; null si no hay. */
  logoKey?: string | null;
  coverKey?: string | null;
};

export type PublicStore = {
  name: string;
  businessType: string;
  currency: string;
  isOpen: boolean;
  acceptsTips: boolean;
  acceptsOnline: boolean;
  acceptsCounter: boolean;
  /** Recibe transferencias (Bancolombia, Nequi, Nu). Las cuentas llegan en el seguimiento, no aquí (contracts.md §6.1). */
  acceptsTransfer?: boolean;
  /** La cocina puede preparar antes de confirmar el pago. */
  prepareBeforePayment?: boolean;
  hasPreparation: boolean;
};

export type Point = {
  label: string;
  kind: "table" | "bar" | "counter" | "storefront";
  fulfillment: "serve" | "pickup";
  showLabel: boolean;
};

export type Modifier = {
  id: string;
  name: string;
  priceCents: number;
  isAvailable: boolean;
};

export type ModifierGroup = {
  id: string;
  name: string;
  minSelect: number;
  maxSelect: number;
  modifiers: Modifier[];
};

export type Product = {
  id: string;
  name: string;
  description: string;
  priceCents: number;
  imageKey: string | null;
  isAvailable: boolean;
  isAgeRestricted: boolean;
  modifierGroups: ModifierGroup[];
};

export type Category = {
  id: string;
  name: string;
  products: Product[];
};

export type PublicCatalog = {
  store: PublicStore;
  theme: Theme;
  point: Point;
  categories: Category[];
};

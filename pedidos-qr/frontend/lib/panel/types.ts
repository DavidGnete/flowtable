// Formas JSON de la API del panel (contracts.md, secciones 1 y 2).

import type { Theme } from "@/lib/catalog/types";

export type { Theme };

export type BusinessType = "restaurant" | "bar" | "cafe" | "bakery" | "store" | "other";

export type StoreSummary = { slug: string; name: string; businessType: string };

export type Store = {
  slug: string;
  name: string;
  businessType: string;
  isOpen: boolean;
  acceptsTips: boolean;
  hasPreparation: boolean;
  acceptsCounter: boolean;
  /** Recibe transferencias (contracts.md §6.1). Exige al menos un medio activo. */
  acceptsTransfer: boolean;
  /** La cocina puede preparar antes de que la caja confirme el pago. */
  prepareBeforePayment: boolean;
  defaultTaxBps: number;
};

export type StorePatch = Partial<Omit<Store, "slug" | "businessType">>;

export type ThemeInput = {
  preset: string;
  brand?: string;
  layout?: Theme["layout"];
  font?: Theme["font"];
  radius?: Theme["radius"];
  /** Si no viene, se conserva la guardada; null la quita. */
  logoKey?: string | null;
  coverKey?: string | null;
};

export type AdminModifier = { id: string; name: string; priceCents: number; isAvailable: boolean };

export type AdminGroup = {
  id: string;
  name: string;
  minSelect: number;
  maxSelect: number;
  modifiers: AdminModifier[];
};

export type ProductInput = {
  categoryId: string;
  name: string;
  description?: string;
  priceCents: number;
  imageKey?: string | null;
  sku?: string | null;
  taxRateBps?: number | null;
  isAgeRestricted?: boolean;
  isAvailable?: boolean;
};

export type AdminProduct = {
  id: string;
  categoryId: string;
  name: string;
  description?: string;
  priceCents: number;
  position: number;
  imageKey: string | null;
  sku?: string | null;
  taxRateBps?: number | null;
  isAvailable: boolean;
  isAgeRestricted: boolean;
  modifierGroups: AdminGroup[];
};

export type AdminCategory = {
  id: string;
  name: string;
  isActive: boolean;
  position: number;
  products: AdminProduct[];
};

export type GroupInput = {
  name: string;
  minSelect: number;
  maxSelect: number;
  modifiers: { name: string; priceCents: number; isAvailable?: boolean }[];
};

export type PointKind = "table" | "bar" | "counter" | "storefront";
export type Fulfillment = "serve" | "pickup";

export type Point = {
  id: string;
  label: string;
  kind: PointKind;
  fulfillment: Fulfillment;
  isActive: boolean;
  qrToken: string;
  url: string;
};

export type OrderStatus =
  "awaiting_payment" | "received" | "preparing" | "ready" | "delivered" | "cancelled" | "expired";

export type OrderItem = {
  name: string;
  quantity: number;
  unitPriceCents: number;
  totalCents: number;
  modifiers: string[];
  notes: string;
};

export type BoardOrder = {
  id: string;
  number: number;
  status: OrderStatus;
  /** Punto QR del pedido (para descartar los pendientes de un punto). */
  servicePointId: string;
  pointLabel: string;
  pointKind: string;
  fulfillment: Fulfillment;
  customerName: string;
  paymentMethod: OrderPaymentMethod;
  paid: boolean;
  /** El cliente tocó "Ya pagué" y nadie lo ha revisado. */
  paymentClaimed: boolean;
  /** Capturas del pago, la más nueva primero (máx. 3). */
  proofs: Proof[];
  latePayment: boolean;
  verifyAge: boolean;
  items: OrderItem[];
  notes: string;
  totalCents: number;
  createdAt: string;
  expiresAt: string;
};

export type Board = {
  orders: BoardOrder[];
  hasPreparation: boolean;
  /** El local deja preparar sin pago (botón "Preparar sin pago"). */
  prepareBeforePayment: boolean;
  serverTime: string;
};

export type OrderPaymentMethod = "counter" | "transfer" | "online";

export type Proof = {
  id: string;
  status: "pending" | "accepted" | "rejected";
  createdAt: string;
  /** Otro pedido del local con la misma captura (o casi igual). */
  duplicateOfNumber: number | null;
  /**
   * exact: misma imagen (sha256); similar: parecida (dHash). null si no se
   * repite (contracts.md §6.4). `normalizeProof` lo completa si no llega.
   */
  duplicateKind: DuplicateKind | null;
};

export type DuplicateKind = "exact" | "similar";

/** Nombre del contrato (contracts.md §6.4). */
export type BoardProof = Proof;

// Medios de pago del local (contracts.md §6.1).

export type PaymentProvider = "bancolombia" | "nequi" | "nu";
export type AccountType = "savings" | "checking" | "phone" | "key";

export type PaymentMethod = {
  id: string;
  provider: PaymentProvider;
  accountType: AccountType;
  accountNumber: string;
  holderName: string;
  qrImageKey: string | null;
  note: string;
  isActive: boolean;
};

export type PaymentMethodInput = Omit<PaymentMethod, "id"> & { id?: string };

export type PaymentMethods = { methods: PaymentMethod[]; updatedAt: string | null };

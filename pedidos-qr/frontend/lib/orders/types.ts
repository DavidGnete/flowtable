// Formas de la API de pedidos (contracts.md, sección 2).

import type { Theme } from "@/lib/catalog/types";

export type OrderStatus =
  | "awaiting_payment"
  | "received"
  | "preparing"
  | "ready"
  | "delivered"
  | "cancelled"
  | "expired";

export type TipRequest =
  | { kind: "none" }
  | { kind: "percent"; percent: number }
  | { kind: "amount"; amountCents: number };

export type CreateOrderItem = {
  productId: string;
  modifierIds: string[];
  quantity: number;
  notes: string;
};

export type CreateOrderRequest = {
  qrToken: string;
  customerName: string;
  paymentMethod: "counter";
  tip: TipRequest;
  notes: string;
  items: CreateOrderItem[];
};

export type CreateOrderResponse = {
  trackingToken: string;
  number: number;
  status: OrderStatus;
  totalCents: number;
};

export type TrackingItem = {
  name: string;
  quantity: number;
  unitPriceCents: number;
  totalCents: number;
  modifiers: string[];
  notes: string;
};

export type Tracking = {
  store: { name: string; hasPreparation: boolean };
  theme: Theme;
  qrToken: string | null;
  number: number;
  status: OrderStatus;
  paymentMethod: "counter" | "online";
  latePayment: boolean;
  point: { label: string; kind: string; fulfillment: "serve" | "pickup"; showLabel: boolean };
  customerName: string;
  items: TrackingItem[];
  subtotalCents: number;
  taxCents: number;
  tipCents: number;
  totalCents: number;
  createdAt: string;
  expiresAt: string;
};

/** Error de la API: {"error": {"code", "message", "details"}}. */
export type ApiError = {
  code: string;
  message: string;
  details?: Record<string, unknown>;
};

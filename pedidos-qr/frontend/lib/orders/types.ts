// Formas de la API de pedidos (contracts.md, secciones 2 y 6.2).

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

/** Cómo paga el cliente al pedir. "online" llega con la pasarela (fase 3). */
export type CheckoutPaymentMethod = "counter" | "transfer";
export type PaymentMethodKind = CheckoutPaymentMethod | "online";

export type CreateOrderRequest = {
  qrToken: string;
  customerName: string;
  paymentMethod: CheckoutPaymentMethod;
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
  paymentMethod: PaymentMethodKind;
  latePayment: boolean;
  /** El local confirmó el pago (en caja o la transferencia). */
  paid: boolean;
  /** El cliente dijo "Ya pagué" y nadie lo ha revisado. */
  paymentClaimed: boolean;
  /** Último "No llegó" del local; se limpia al volver a decir "Ya pagué". */
  paymentRejection: { reason: string; at: string } | null;
  /** Capturas que aún puede subir (3 − subidas). */
  proofsLeft: number;
  /** "Ya pagué" que aún puede enviar (0..3, contracts.md §6.4). Con 0, debe ir a la caja. */
  claimsLeft: number;
  /** Solo con transferencia y sin pagar; si no, null. */
  transfer: TransferInfo | null;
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

export type TransferProvider = "bancolombia" | "nequi" | "nu";
export type TransferAccountType = "savings" | "checking" | "phone" | "key";

/** Una cuenta del local para transferir (contracts.md §6.2). */
export type TransferMethod = {
  provider: TransferProvider;
  accountType: TransferAccountType;
  accountNumber: string;
  holderName: string;
  /** Imagen pública del QR del banco; null si no subió. */
  qrImageKey: string | null;
  note: string;
};

export type TransferInfo = {
  /** Lo que se escribe en la descripción: "Pedido 23". */
  reference: string;
  /** Cuentas activas, en el orden del local. */
  methods: TransferMethod[];
};

/** Error de la API: {"error": {"code", "message", "details"}}. */
export type ApiError = {
  code: string;
  message: string;
  details?: Record<string, unknown>;
};

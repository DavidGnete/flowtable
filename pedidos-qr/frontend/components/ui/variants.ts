// Clases y textos de las piezas base, sin React, para poder probarlos y para
// dar aspecto de botón a un <Link> con buttonClasses().

import type { OrderStatus } from "@/lib/orders/types";

type ClassPart = string | false | null | undefined;

/** Une clases y descarta las vacías: cx("a", cond && "b"). */
export function cx(...parts: ClassPart[]): string {
  return parts.filter(Boolean).join(" ");
}

export type ButtonVariant = "primary" | "secondary" | "danger" | "ghost";
/** md: 44 px (mínimo táctil). lg: 52 px, acción principal de una pantalla. xl: 72 px, caja. */
export type ButtonSize = "md" | "lg" | "xl";

const buttonBase =
  "inline-flex items-center justify-center gap-2 rounded-ui font-semibold whitespace-nowrap select-none [&_svg]:shrink-0 " +
  "transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-50 " +
  "focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text";

const buttonVariants: Record<ButtonVariant, string> = {
  primary: "bg-ui-accent text-ui-on-accent hover:opacity-90",
  secondary: "border border-ui-field bg-ui-surface text-ui-text hover:bg-ui-subtle",
  danger: "bg-ui-danger text-ui-on-danger hover:opacity-90",
  ghost: "text-ui-text underline-offset-4 hover:bg-ui-subtle",
};

const buttonSizes: Record<ButtonSize, string> = {
  md: "min-h-11 px-4 text-base",
  lg: "min-h-13 px-5 text-lg",
  xl: "min-h-18 px-6 text-xl",
};

export function buttonClasses({
  variant = "primary",
  size = "md",
  fullWidth = false,
  className,
}: {
  variant?: ButtonVariant;
  size?: ButtonSize;
  fullWidth?: boolean;
  className?: string;
} = {}): string {
  return cx(buttonBase, buttonVariants[variant], buttonSizes[size], fullWidth && "w-full", className);
}

/** Tonos de la insignia. Los de estado usan los --p-* del panel. */
export type BadgeTone = "neutral" | "due" | "new" | "prep" | "ready" | "alert";

const badgeTones: Record<BadgeTone, string> = {
  neutral: "bg-ui-subtle text-ui-muted",
  due: "bg-p-due/10 text-p-due",
  new: "bg-p-new/10 text-p-new",
  prep: "bg-p-prep/10 text-p-prep",
  ready: "bg-p-ready/10 text-p-ready",
  alert: "bg-p-alert/10 text-p-alert",
};

export function badgeClasses(tone: BadgeTone = "neutral"): string {
  return cx(
    "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-sm font-semibold leading-none whitespace-nowrap",
    badgeTones[tone],
  );
}

/** Estado del pedido → texto y tono, en palabras de la caja (docs/DISENO.md). */
export const orderStatusBadge: Record<OrderStatus, { label: string; tone: BadgeTone }> = {
  awaiting_payment: { label: "Por cobrar", tone: "due" },
  received: { label: "Nuevo", tone: "new" },
  preparing: { label: "Preparando", tone: "prep" },
  ready: { label: "Listo", tone: "ready" },
  delivered: { label: "Entregado", tone: "neutral" },
  cancelled: { label: "Cancelado", tone: "alert" },
  expired: { label: "Vencido", tone: "neutral" },
};

export type NoticeTone = "info" | "success" | "error" | "offline";

const noticeTones: Record<NoticeTone, string> = {
  info: "border-ui-border bg-ui-surface text-ui-text [--notice-icon:var(--ui-info)]",
  success: "border-ui-border bg-ui-surface text-ui-text [--notice-icon:var(--ui-success)]",
  error: "border-ui-danger bg-ui-surface text-ui-text [--notice-icon:var(--ui-danger)]",
  offline: "border-ui-text bg-ui-text text-ui-surface [--notice-icon:var(--ui-surface)]",
};

export function noticeClasses(tone: NoticeTone): string {
  return cx("flex items-start gap-3 rounded-ui border p-4", noticeTones[tone]);
}

/** Los errores y la falta de conexión se anuncian de inmediato; lo demás, con cortesía. */
export function noticeRole(tone: NoticeTone): "alert" | "status" {
  return tone === "error" || tone === "offline" ? "alert" : "status";
}

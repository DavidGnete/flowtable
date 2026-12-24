import type { ReactNode } from "react";

import type { OrderStatus } from "@/lib/orders/types";

import { badgeClasses, cx, orderStatusBadge, type BadgeTone } from "./variants";

/** Insignia corta con punto de color y texto (el color nunca va solo). */
export function Badge({
  tone = "neutral",
  children,
  className,
}: {
  tone?: BadgeTone;
  children: ReactNode;
  className?: string;
}) {
  return (
    <span className={cx(badgeClasses(tone), className)}>
      <span aria-hidden className="size-2 rounded-full bg-current" />
      {children}
    </span>
  );
}

/** Estado del pedido con su texto de caja: "Por cobrar", "Nuevo", "Listo"… */
export function StatusBadge({ status, className }: { status: OrderStatus; className?: string }) {
  const { label, tone } = orderStatusBadge[status];
  return (
    <Badge tone={tone} className={className}>
      {label}
    </Badge>
  );
}

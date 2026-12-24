"use client";

import Link from "next/link";

import { Card } from "@/components/ui";
import { useSavedOrders } from "@/lib/orders/use-saved-orders";

const time = new Intl.DateTimeFormat("es-CO", {
  day: "numeric",
  month: "short",
  hour: "numeric",
  minute: "2-digit",
});

/** "Tus pedidos": los pedidos hechos desde este QR en este celular. */
export function MyOrders({ qrToken }: { qrToken: string }) {
  const orders = useSavedOrders(qrToken);
  if (orders.length === 0) return null;
  return (
    <Card as="section" padding="none" aria-labelledby="my-orders-h" className="overflow-hidden">
      <h2 id="my-orders-h" className="px-4 pt-4 pb-1 font-ui-title text-lg font-bold">
        Tus pedidos
      </h2>
      <ul>
        {orders.slice(0, 5).map((o) => (
          <li key={o.trackingToken} className="border-t border-ui-border first:border-t-0">
            <Link
              href={`/m/${qrToken}/pedido/${encodeURIComponent(o.trackingToken)}`}
              className="flex min-h-13 items-center gap-3 px-4 hover:bg-ui-subtle focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-ui-text"
            >
              <span className="flex-1 font-semibold">
                Pedido <span className="tabular-nums">{o.number}</span>
              </span>
              <span className="text-sm text-ui-muted">{time.format(new Date(o.createdAt))}</span>
              <span aria-hidden className="text-xl text-ui-muted">
                ›
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </Card>
  );
}

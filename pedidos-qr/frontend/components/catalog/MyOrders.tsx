"use client";

import Link from "next/link";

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
    <section aria-labelledby="my-orders-h" className="mx-4 mb-4 rounded-t border border-t-border bg-t-surface p-4">
      <h2 id="my-orders-h" className="font-t-title text-lg font-bold">
        Tus pedidos
      </h2>
      <ul className="mt-1">
        {orders.slice(0, 5).map((o) => (
          <li key={o.trackingToken}>
            <Link
              href={`/m/${qrToken}/pedido/${encodeURIComponent(o.trackingToken)}`}
              className="flex min-h-11 items-center justify-between gap-3 font-semibold underline"
            >
              <span>Pedido {o.number}</span>
              <span className="text-sm font-normal text-t-muted no-underline">
                {time.format(new Date(o.createdAt))}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

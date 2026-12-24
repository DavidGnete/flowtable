"use client";

import type { ReactNode } from "react";

import type { CartView } from "@/lib/cart/cart";
import { productCount } from "@/lib/copy";
import { formatCOP } from "@/lib/money";

import { Sheet } from "./Sheet";

/** Barra inferior con cantidad y total, visible cuando hay productos. */
export function CartBar({ view, onOpen }: { view: CartView; onOpen: () => void }) {
  if (view.count === 0) return null;
  return (
    <div className="fixed inset-x-0 bottom-0 z-20 mx-auto max-w-lg p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
      <button
        type="button"
        onClick={onOpen}
        className="flex min-h-13 w-full items-center justify-between rounded-t bg-t-brand px-5 font-semibold text-t-on-brand shadow-lg"
      >
        <span>Ver pedido · {productCount(view.count)}</span>
        <span className="tabular-nums">{formatCOP(view.totalCents)}</span>
      </button>
    </div>
  );
}

type SheetProps = {
  open: boolean;
  view: CartView;
  onClose: () => void;
  onQuantity: (id: string, q: number) => void;
  onRemove: (id: string) => void;
  /** Productos que el servidor dijo que ya no están disponibles. */
  unavailableIds: ReadonlySet<string>;
  /** Formulario de checkout. */
  children: ReactNode;
};

/** "Tu pedido": revisar y cambiar cantidades, y hacer el pedido (checkout). */
export function CartSheet({
  open,
  view,
  onClose,
  onQuantity,
  onRemove,
  unavailableIds,
  children,
}: SheetProps) {
  return (
    <Sheet open={open} onClose={onClose} labelledBy="cart-title">
      {/* Todo se desplaza junto (productos y checkout); el título queda fijo. */}
      <div className="flex max-h-[92dvh] flex-col overflow-y-auto">
        <div className="sticky top-0 z-10 flex items-center justify-between border-b border-t-border bg-t-surface p-4">
          <h2 id="cart-title" className="font-t-title text-2xl font-bold">
            Tu pedido
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Cerrar"
            className="grid size-11 place-items-center rounded-full text-2xl"
          >
            ×
          </button>
        </div>

        <ul className="px-4">
          {view.lines.map((l) => (
            <li key={l.id} className="flex flex-col gap-2 border-b border-t-border py-4">
              {unavailableIds.has(l.productId) && (
                <p className="font-semibold">Ya no está disponible. Quítalo para poder pedir.</p>
              )}
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="font-semibold">{l.name}</p>
                  {l.modifierNames.length > 0 && (
                    <p className="text-sm text-t-muted">{l.modifierNames.join(", ")}</p>
                  )}
                  {l.notes && <p className="text-sm text-t-muted">Nota: {l.notes}</p>}
                </div>
                <p className="font-semibold tabular-nums">{formatCOP(l.totalCents)}</p>
              </div>
              <div className="flex items-center justify-between">
                <div className="flex items-center rounded-t border border-t-border">
                  <button
                    type="button"
                    aria-label={`Quitar uno de ${l.name}`}
                    onClick={() => onQuantity(l.id, l.quantity - 1)}
                    className="grid size-11 place-items-center text-xl"
                  >
                    −
                  </button>
                  <span className="w-8 text-center font-semibold tabular-nums">{l.quantity}</span>
                  <button
                    type="button"
                    aria-label={`Agregar uno de ${l.name}`}
                    onClick={() => onQuantity(l.id, l.quantity + 1)}
                    className="grid size-11 place-items-center text-xl"
                  >
                    +
                  </button>
                </div>
                <button
                  type="button"
                  onClick={() => onRemove(l.id)}
                  className="min-h-11 px-2 text-sm font-semibold underline"
                >
                  Quitar
                </button>
              </div>
            </li>
          ))}
        </ul>

        <div className="flex flex-col gap-3 p-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
          {children}
          <button
            type="button"
            onClick={onClose}
            className="min-h-12 rounded-t border border-t-border font-semibold"
          >
            Seguir pidiendo
          </button>
        </div>
      </div>
    </Sheet>
  );
}

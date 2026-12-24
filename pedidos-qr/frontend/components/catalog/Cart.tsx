"use client";

import type { ReactNode } from "react";

import { Button } from "@/components/ui";
import { AlertIcon, CloseIcon } from "@/components/ui/icons";
import { QuantityStepper } from "@/components/ui/QuantityStepper";
import type { CartView } from "@/lib/cart/cart";
import { MAX_QUANTITY } from "@/lib/cart/cart";
import { productCount } from "@/lib/copy";
import { formatCOP } from "@/lib/money";

import { Sheet } from "./Sheet";

/** Barra inferior flotante con cantidad y total, visible cuando hay productos. */
export function CartBar({ view, onOpen }: { view: CartView; onOpen: () => void }) {
  if (view.count === 0) return null;
  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-0 z-20 mx-auto max-w-lg px-3 pt-6 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
      <button
        type="button"
        onClick={onOpen}
        className="pointer-events-auto flex min-h-14 w-full items-center gap-3 rounded-ui-lg bg-ui-accent py-2 pr-5 pl-2 text-left text-lg font-semibold text-ui-on-accent shadow-ui-float transition-transform focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text active:scale-[0.99]"
      >
        <span
          aria-hidden
          className="grid size-10 shrink-0 place-items-center rounded-ui bg-ui-on-accent/15 tabular-nums"
        >
          {view.count}
        </span>
        <span className="flex-1">
          Ver tu pedido
          <span className="sr-only"> · {productCount(view.count)}</span>
        </span>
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
        <div className="sticky top-0 z-10 flex items-center justify-between gap-4 border-b border-ui-border bg-ui-surface px-5 py-4">
          <div>
            <h2 id="cart-title" className="font-ui-title text-2xl leading-tight font-bold">
              Tu pedido
            </h2>
            <p className="text-sm text-ui-muted">{productCount(view.count)}</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Cerrar"
            className="-mr-2 grid size-11 shrink-0 place-items-center rounded-full text-ui-muted hover:bg-ui-subtle hover:text-ui-text"
          >
            <CloseIcon />
          </button>
        </div>

        <ul className="px-5">
          {view.lines.map((l) => {
            const gone = unavailableIds.has(l.productId);
            return (
              <li key={l.id} className="flex flex-col gap-3 border-b border-ui-border py-4">
                {gone && (
                  <p className="flex items-start gap-2 font-semibold">
                    <AlertIcon className="mt-0.5 shrink-0" />
                    Ya no está disponible. Quítalo para poder pedir.
                  </p>
                )}
                <div className="flex items-start justify-between gap-3">
                  <div className={gone ? "opacity-60" : undefined}>
                    <p className="font-semibold leading-snug">{l.name}</p>
                    {l.modifierNames.length > 0 && (
                      <p className="text-sm text-ui-muted">{l.modifierNames.join(", ")}</p>
                    )}
                    {l.notes && <p className="text-sm text-ui-muted">Nota: {l.notes}</p>}
                  </div>
                  <p className="font-semibold tabular-nums">{formatCOP(l.totalCents)}</p>
                </div>
                <div className="flex items-center justify-between">
                  {/* min 0: bajar de 1 quita el producto, como antes. */}
                  <QuantityStepper
                    value={l.quantity}
                    min={0}
                    max={MAX_QUANTITY}
                    itemName={l.name}
                    onChange={(q) => onQuantity(l.id, q)}
                  />
                  <Button variant="ghost" onClick={() => onRemove(l.id)} className="underline">
                    Quitar
                  </Button>
                </div>
              </li>
            );
          })}
        </ul>

        <div className="flex flex-col gap-3 px-5 pt-5 pb-[max(1.25rem,env(safe-area-inset-bottom))]">
          {children}
          <Button variant="ghost" size="lg" fullWidth onClick={onClose}>
            Seguir pidiendo
          </Button>
        </div>
      </div>
    </Sheet>
  );
}

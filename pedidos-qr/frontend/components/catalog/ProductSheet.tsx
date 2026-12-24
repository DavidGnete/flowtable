"use client";

import Image from "next/image";
import { useState } from "react";

import { MAX_NOTES, MAX_QUANTITY } from "@/lib/cart/cart";
import {
  groupHint,
  initialSelection,
  missingGroups,
  selectedIds,
  toggle,
  unitPriceCents,
} from "@/lib/catalog/modifiers";
import type { Layout, Product } from "@/lib/catalog/types";
import { imageURL } from "@/lib/images";
import { formatCOP, formatExtra } from "@/lib/money";

import { Sheet } from "./Sheet";

type AddItem = { productId: string; modifierIds: string[]; quantity: number; notes: string };

type Props = {
  product: Product | null;
  layout: Layout;
  storeOpen: boolean;
  onClose: () => void;
  onAdd: (item: AddItem) => void;
};

export function ProductSheet({ product, layout, storeOpen, onClose, onAdd }: Props) {
  return (
    <Sheet open={product !== null} onClose={onClose} labelledBy="product-title">
      {product && (
        // key: al cambiar de producto, la selección arranca de cero.
        <ProductForm
          key={product.id}
          product={product}
          layout={layout}
          storeOpen={storeOpen}
          onClose={onClose}
          onAdd={onAdd}
        />
      )}
    </Sheet>
  );
}

function ProductForm({
  product,
  layout,
  storeOpen,
  onClose,
  onAdd,
}: Props & { product: Product }) {
  const [selection, setSelection] = useState(() => initialSelection(product));
  const [quantity, setQuantity] = useState(1);
  const [notes, setNotes] = useState("");

  const ids = selectedIds(product, selection);
  const missing = missingGroups(product, selection);
  const total = unitPriceCents(product, ids) * quantity;
  const img = layout === "carta" ? null : imageURL(product.imageKey);
  const canAdd = storeOpen && product.isAvailable && missing.length === 0;

  let buttonText = `Agregar · ${formatCOP(total)}`;
  if (!storeOpen) buttonText = "El local está cerrado";
  else if (!product.isAvailable) buttonText = "Agotado";
  else if (missing.length > 0) buttonText = `Elige: ${missing[0].name}`;

  return (
    <form
      className="flex max-h-[92dvh] flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (!canAdd) return;
        onAdd({ productId: product.id, modifierIds: ids, quantity, notes });
        onClose();
      }}
    >
      <div className="overflow-y-auto">
        {img && (
          <Image
            src={img}
            alt=""
            width={640}
            height={400}
            className="aspect-[16/10] w-full object-cover"
          />
        )}
        <div className="flex flex-col gap-2 p-4">
          <div className="flex items-start justify-between gap-3">
            <h2 id="product-title" className="font-t-title text-2xl leading-tight font-bold">
              {product.name}
            </h2>
            <button
              type="button"
              onClick={onClose}
              className="-mt-1 -mr-2 grid size-11 shrink-0 place-items-center rounded-full text-2xl"
              aria-label="Cerrar"
            >
              ×
            </button>
          </div>
          {product.description && <p className="text-t-muted">{product.description}</p>}
          <p className="font-semibold tabular-nums">{formatCOP(product.priceCents)}</p>
          {product.isAgeRestricted && (
            <p className="rounded-t border border-t-border p-3 text-sm">
              Producto para mayores de 18 años. Te pueden pedir tu documento al entregarlo.
            </p>
          )}
        </div>

        {product.modifierGroups.map((g) => {
          const chosen = selection[g.id] ?? [];
          const single = g.maxSelect === 1;
          return (
            <fieldset key={g.id} className="border-t border-t-border px-4 py-3">
              <legend className="flex w-full items-baseline justify-between pt-3">
                <span className="font-semibold">{g.name}</span>
                <span className="text-sm text-t-muted">
                  {groupHint(g)}
                  {g.minSelect > 0 ? " · Obligatorio" : ""}
                </span>
              </legend>
              <div className="mt-1 flex flex-col">
                {g.modifiers.map((m) => (
                  <label
                    key={m.id}
                    className={`flex min-h-11 items-center gap-3 py-1 ${m.isAvailable ? "" : "opacity-50"}`}
                  >
                    <input
                      type={single ? "radio" : "checkbox"}
                      name={g.id}
                      checked={chosen.includes(m.id)}
                      disabled={!m.isAvailable}
                      onChange={() => setSelection((s) => toggle(g, s, m.id))}
                      onClick={() => {
                        // Un radio marcado no se desmarca solo: si el grupo es
                        // opcional, el segundo toque lo quita.
                        if (single && g.minSelect === 0 && chosen.includes(m.id)) {
                          setSelection((s) => toggle(g, s, m.id));
                        }
                      }}
                      className="size-5 accent-[var(--t-brand)]"
                    />
                    <span className="flex-1">{m.name}</span>
                    <span className="text-sm text-t-muted tabular-nums">
                      {m.isAvailable ? formatExtra(m.priceCents) : "Agotado"}
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          );
        })}

        <div className="border-t border-t-border p-4">
          <label htmlFor="notes" className="font-semibold">
            Nota para el local <span className="font-normal text-t-muted">(opcional)</span>
          </label>
          <textarea
            id="notes"
            value={notes}
            maxLength={MAX_NOTES}
            onChange={(e) => setNotes(e.target.value)}
            rows={2}
            placeholder="Ej.: sin cebolla"
            className="mt-2 w-full rounded-t border border-t-border bg-t-background p-3 text-base"
          />
        </div>
      </div>

      <div className="flex items-center gap-3 border-t border-t-border p-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
        <div className="flex items-center rounded-t border border-t-border">
          <button
            type="button"
            aria-label="Quitar uno"
            disabled={quantity <= 1}
            onClick={() => setQuantity((q) => Math.max(1, q - 1))}
            className="grid size-11 place-items-center text-xl disabled:opacity-40"
          >
            −
          </button>
          <span className="w-8 text-center font-semibold tabular-nums" aria-live="polite">
            {quantity}
          </span>
          <button
            type="button"
            aria-label="Agregar uno"
            disabled={quantity >= MAX_QUANTITY}
            onClick={() => setQuantity((q) => Math.min(MAX_QUANTITY, q + 1))}
            className="grid size-11 place-items-center text-xl disabled:opacity-40"
          >
            +
          </button>
        </div>
        <button
          type="submit"
          disabled={!canAdd}
          className="min-h-12 flex-1 rounded-t bg-t-brand px-4 font-semibold text-t-on-brand tabular-nums disabled:opacity-50"
        >
          {buttonText}
        </button>
      </div>
    </form>
  );
}

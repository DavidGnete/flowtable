"use client";

import Image from "next/image";
import { useState } from "react";

import { Button, Textarea } from "@/components/ui";
import { CloseIcon } from "@/components/ui/icons";
import { QuantityStepper } from "@/components/ui/QuantityStepper";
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

  const closeButton = (
    <button
      type="button"
      onClick={onClose}
      aria-label="Cerrar"
      className={
        img
          ? "absolute top-3 right-3 grid size-11 place-items-center rounded-full bg-ui-surface/90 text-ui-text shadow-ui backdrop-blur-sm"
          : "-mt-1 -mr-2 grid size-11 shrink-0 place-items-center rounded-full text-ui-muted hover:bg-ui-subtle hover:text-ui-text"
      }
    >
      <CloseIcon />
    </button>
  );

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
      {/* Chrome enfoca el área desplazable al abrir el diálogo: sin anillo ahí. */}
      <div className="overflow-y-auto outline-none">
        {img && (
          <div className="relative">
            <Image
              src={img}
              alt=""
              width={640}
              height={400}
              sizes="(max-width: 512px) 100vw, 512px"
              className="aspect-16/10 w-full bg-ui-subtle object-cover"
            />
            {closeButton}
          </div>
        )}
        <div className="flex flex-col gap-2 px-5 pt-5 pb-4">
          <div className="flex items-start justify-between gap-3">
            <h2 id="product-title" className="font-ui-title text-2xl leading-tight font-bold text-balance">
              {product.name}
            </h2>
            {!img && closeButton}
          </div>
          {product.description && (
            <p className="leading-relaxed text-ui-muted text-pretty">{product.description}</p>
          )}
          <p className="text-lg font-semibold tabular-nums">{formatCOP(product.priceCents)}</p>
          {product.isAgeRestricted && (
            <p className="mt-1 flex items-start gap-2 rounded-ui border border-ui-border bg-ui-subtle p-3 text-sm">
              <span aria-hidden className="font-bold">
                +18
              </span>
              <span>Producto para mayores de 18 años. Te pueden pedir tu documento al entregarlo.</span>
            </p>
          )}
        </div>

        {product.modifierGroups.map((g) => {
          const chosen = selection[g.id] ?? [];
          const single = g.maxSelect === 1;
          const required = g.minSelect > 0;
          // Línea superior con sombra: un borde real lo corta la leyenda.
          return (
            <fieldset key={g.id} className="px-5 pt-2 pb-3 shadow-[inset_0_1px_0_var(--ui-border)]">
              <legend className="flex w-full items-baseline justify-between gap-3 pt-4">
                <span className="font-ui-title text-lg font-bold">{g.name}</span>
                <span className="shrink-0 text-sm text-ui-muted">
                  {groupHint(g)}
                  {required ? " · Obligatorio" : ""}
                </span>
              </legend>
              <div className="mt-2 flex flex-col gap-1.5">
                {g.modifiers.map((m) => {
                  const checked = chosen.includes(m.id);
                  return (
                    <label
                      key={m.id}
                      className={`flex min-h-12 cursor-pointer items-center gap-3 rounded-ui border px-3 py-2 transition-colors has-focus-visible:outline-3 has-focus-visible:outline-offset-1 has-focus-visible:outline-ui-text ${
                        checked ? "border-ui-accent bg-ui-subtle" : "border-ui-border hover:bg-ui-subtle"
                      } ${m.isAvailable ? "" : "cursor-not-allowed opacity-50"}`}
                    >
                      <input
                        type={single ? "radio" : "checkbox"}
                        name={g.id}
                        checked={checked}
                        disabled={!m.isAvailable}
                        onChange={() => setSelection((s) => toggle(g, s, m.id))}
                        onClick={() => {
                          // Un radio marcado no se desmarca solo: si el grupo es
                          // opcional, el segundo toque lo quita.
                          if (single && g.minSelect === 0 && checked) {
                            setSelection((s) => toggle(g, s, m.id));
                          }
                        }}
                        className="size-5 shrink-0 accent-ui-accent"
                      />
                      <span className="flex-1">{m.name}</span>
                      <span className="text-sm text-ui-muted tabular-nums">
                        {m.isAvailable ? formatExtra(m.priceCents) : "Agotado"}
                      </span>
                    </label>
                  );
                })}
              </div>
            </fieldset>
          );
        })}

        <div className="border-t border-ui-border px-5 pt-4 pb-5">
          <Textarea
            id="notes"
            label="Nota para el local"
            optional
            value={notes}
            maxLength={MAX_NOTES}
            onChange={(e) => setNotes(e.target.value)}
            rows={2}
            placeholder="Ej.: sin cebolla"
          />
        </div>
      </div>

      <div className="flex items-center gap-3 border-t border-ui-border bg-ui-surface px-5 pt-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
        <QuantityStepper value={quantity} onChange={setQuantity} max={MAX_QUANTITY} announce />
        <Button type="submit" size="lg" disabled={!canAdd} className="flex-1 tabular-nums">
          {buttonText}
        </Button>
      </div>
    </form>
  );
}

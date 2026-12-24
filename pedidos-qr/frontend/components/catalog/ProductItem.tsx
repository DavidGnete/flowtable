import Image from "next/image";

import type { Layout, Product } from "@/lib/catalog/types";
import { imageURL } from "@/lib/images";
import { formatCOP } from "@/lib/money";

type Props = {
  product: Product;
  layout: Layout;
  onOpen: (id: string) => void;
};

const focus =
  "focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text";

/** Un producto en el catálogo, según el layout del tema. */
export function ProductItem({ product, layout, onOpen }: Props) {
  const img = layout === "carta" ? null : imageURL(product.imageKey);
  const soldOut = !product.isAvailable;
  const open = () => onOpen(product.id);
  const label = `${product.name}, ${formatCOP(product.priceCents)}${soldOut ? ", agotado" : ""}`;
  const price = <span className="font-semibold tabular-nums">{formatCOP(product.priceCents)}</span>;

  if (layout === "fotos") {
    return (
      <button
        type="button"
        onClick={open}
        aria-label={label}
        className={`group flex h-full w-full flex-col overflow-hidden rounded-ui-lg border border-ui-border bg-ui-surface text-left shadow-ui transition-transform active:scale-[0.98] ${focus}`}
      >
        <span className={`relative block ${soldOut ? "opacity-50 grayscale" : ""}`}>
          {img ? (
            <Image
              src={img}
              alt=""
              width={400}
              height={400}
              sizes="(max-width: 640px) 50vw, 240px"
              className="aspect-square w-full bg-ui-subtle object-cover"
            />
          ) : (
            <Monogram name={product.name} />
          )}
        </span>
        <span className="flex flex-1 flex-col gap-1.5 p-3">
          <span className="font-ui-title leading-snug font-semibold text-balance">{product.name}</span>
          <Badges product={product} />
          <span className="mt-auto flex items-center justify-between gap-2 pt-1">
            {price}
            {!soldOut && <AddHint />}
          </span>
        </span>
      </button>
    );
  }

  if (layout === "lista") {
    return (
      <button
        type="button"
        onClick={open}
        aria-label={label}
        className={`flex min-h-24 w-full items-center gap-4 border-b border-ui-border py-4 text-left ${focus}`}
      >
        <span className={`flex flex-1 flex-col gap-1 ${soldOut ? "opacity-60" : ""}`}>
          <span className="font-ui-title text-lg leading-snug font-semibold">{product.name}</span>
          {product.description && (
            <span className="line-clamp-2 text-sm text-ui-muted">{product.description}</span>
          )}
          <Badges product={product} />
          <span className="pt-0.5">{price}</span>
        </span>
        {img && (
          <Image
            src={img}
            alt=""
            width={96}
            height={96}
            className={`size-24 shrink-0 rounded-ui-lg bg-ui-subtle object-cover ${soldOut ? "opacity-50 grayscale" : ""}`}
          />
        )}
      </button>
    );
  }

  // carta: solo texto, como una carta impresa (nombre ···· precio).
  return (
    <button
      type="button"
      onClick={open}
      aria-label={label}
      className={`flex w-full flex-col gap-1 border-b border-ui-border py-4 text-left ${focus} ${soldOut ? "opacity-60" : ""}`}
    >
      <span className="flex items-baseline gap-2">
        <span className="font-ui-title text-lg leading-snug font-semibold">{product.name}</span>
        <span aria-hidden className="min-w-4 flex-1 translate-y-[-0.2em] border-b border-dotted border-ui-muted/60" />
        <span className="shrink-0 text-lg">{price}</span>
      </span>
      {product.description && <span className="text-sm text-ui-muted text-pretty">{product.description}</span>}
      <Badges product={product} />
    </button>
  );
}

/** Sin foto en el layout de fotos: la inicial sobre un tono suave de la marca. */
function Monogram({ name }: { name: string }) {
  return (
    <span
      aria-hidden
      className="grid aspect-square w-full place-items-center bg-[color-mix(in_srgb,var(--ui-accent)_12%,var(--ui-surface))] font-ui-title text-5xl font-bold text-ui-text/70"
    >
      {name.trim().charAt(0).toUpperCase()}
    </span>
  );
}

/** "+" decorativo: dice que tocar agrega, sin ser otro botón. */
function AddHint() {
  return (
    <span
      aria-hidden
      className="grid size-8 shrink-0 place-items-center rounded-full bg-ui-accent text-lg leading-none font-semibold text-ui-on-accent"
    >
      +
    </span>
  );
}

function Badges({ product }: { product: Product }) {
  if (product.isAvailable && !product.isAgeRestricted) return null;
  return (
    <span className="flex flex-wrap gap-1.5 text-xs font-semibold">
      {!product.isAvailable && (
        <span className="rounded-full border border-ui-text px-2 py-0.5 text-ui-text">Agotado</span>
      )}
      {product.isAgeRestricted && (
        <span className="rounded-full border border-ui-field px-2 py-0.5 text-ui-muted">+18</span>
      )}
    </span>
  );
}

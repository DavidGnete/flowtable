import Image from "next/image";

import type { Layout, Product } from "@/lib/catalog/types";
import { imageURL } from "@/lib/images";
import { formatCOP } from "@/lib/money";

type Props = {
  product: Product;
  layout: Layout;
  onOpen: (id: string) => void;
};

/** Un producto en el catálogo, según el layout del tema. */
export function ProductItem({ product, layout, onOpen }: Props) {
  const img = layout === "carta" ? null : imageURL(product.imageKey);
  const soldOut = !product.isAvailable;
  const open = () => onOpen(product.id);
  const label = `${product.name}, ${formatCOP(product.priceCents)}${soldOut ? ", agotado" : ""}`;

  if (layout === "fotos") {
    return (
      <button
        type="button"
        onClick={open}
        aria-label={label}
        className={`flex h-full flex-col overflow-hidden rounded-t border border-t-border bg-t-surface text-left ${soldOut ? "opacity-60" : ""}`}
      >
        {img && (
          <Image
            src={img}
            alt=""
            width={400}
            height={400}
            sizes="(max-width: 640px) 50vw, 240px"
            className="aspect-square w-full object-cover"
          />
        )}
        <span className="flex flex-1 flex-col gap-1 p-3">
          <span className="font-t-title leading-tight font-semibold">{product.name}</span>
          <Badges product={product} />
          <span className="mt-auto pt-1 font-semibold tabular-nums">
            {formatCOP(product.priceCents)}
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
        className={`flex min-h-[88px] w-full items-start gap-3 border-b border-t-border py-4 text-left ${soldOut ? "opacity-60" : ""}`}
      >
        <span className="flex flex-1 flex-col gap-1">
          <span className="font-t-title leading-tight font-semibold">{product.name}</span>
          {product.description && (
            <span className="line-clamp-2 text-sm text-t-muted">{product.description}</span>
          )}
          <Badges product={product} />
          <span className="font-semibold tabular-nums">{formatCOP(product.priceCents)}</span>
        </span>
        {img && (
          <Image
            src={img}
            alt=""
            width={88}
            height={88}
            className="size-[88px] shrink-0 rounded-t object-cover"
          />
        )}
      </button>
    );
  }

  // carta: solo texto
  return (
    <button
      type="button"
      onClick={open}
      aria-label={label}
      className={`flex w-full flex-col gap-1 border-b border-t-border py-4 text-left ${soldOut ? "opacity-60" : ""}`}
    >
      <span className="flex items-baseline justify-between gap-4">
        <span className="font-t-title text-lg leading-tight font-semibold">{product.name}</span>
        <span className="shrink-0 font-semibold tabular-nums">
          {formatCOP(product.priceCents)}
        </span>
      </span>
      {product.description && <span className="text-sm text-t-muted">{product.description}</span>}
      <Badges product={product} />
    </button>
  );
}

function Badges({ product }: { product: Product }) {
  if (product.isAvailable && !product.isAgeRestricted) return null;
  return (
    <span className="flex flex-wrap gap-1.5 text-xs font-semibold">
      {!product.isAvailable && (
        <span className="rounded-t border border-t-text px-1.5 py-0.5">Agotado</span>
      )}
      {product.isAgeRestricted && (
        <span className="rounded-t border border-t-muted px-1.5 py-0.5 text-t-muted">+18</span>
      )}
    </span>
  );
}

"use client";

import { useSearchParams } from "next/navigation";
import { useMemo, useRef, useState } from "react";

import { useCart } from "@/lib/cart/use-cart";
import type { Product, PublicCatalog } from "@/lib/catalog/types";
import { catalogTitle } from "@/lib/copy";
import { newIdempotencyKey } from "@/lib/orders/checkout";
import { safeLayout } from "@/lib/theme/style";
import { useOnline } from "@/lib/use-online";

import { CartBar, CartSheet } from "./Cart";
import { CategoryNav, sectionId } from "./CategoryNav";
import { Checkout } from "./Checkout";
import { MyOrders } from "./MyOrders";
import { ProductItem } from "./ProductItem";
import { ProductSheet } from "./ProductSheet";

type Props = { qrToken: string; catalog: PublicCatalog };

export function CatalogView({ qrToken, catalog }: Props) {
  const { store, point, categories } = catalog;
  const layout = safeLayout(catalog.theme.layout);
  const title = catalogTitle(store.businessType);
  const online = useOnline();
  const cart = useCart(qrToken, catalog);
  const [cartOpen, setCartOpen] = useState(false);
  // Llave de idempotencia del checkout: nueva cada vez que se abre "Tu pedido".
  const [checkoutKey, setCheckoutKey] = useState("");
  // Productos que el servidor rechazó por agotados: se marcan, no se borran.
  const [unavailable, setUnavailable] = useState<ReadonlySet<string>>(new Set());
  const hasUnavailable = cart.view.lines.some((l) => unavailable.has(l.productId));

  function openCart() {
    setCheckoutKey(newIdempotencyKey());
    setCartOpen(true);
  }

  // El producto abierto vive en la URL (?p=<id>): el botón "atrás" del
  // celular cierra la hoja. Se usa history.pushState, que Next.js sincroniza
  // con useSearchParams sin volver a pedir el catálogo al servidor.
  const params = useSearchParams();
  const products = useMemo(() => {
    const m = new Map<string, Product>();
    for (const c of categories) for (const p of c.products) m.set(p.id, p);
    return m;
  }, [categories]);
  const openId = params.get("p");
  const product = openId ? (products.get(openId) ?? null) : null;
  const pushedHere = useRef(false);

  function openProduct(id: string) {
    pushedHere.current = true;
    window.history.pushState(null, "", `?p=${encodeURIComponent(id)}`);
  }

  function closeProduct() {
    if (pushedHere.current) {
      pushedHere.current = false;
      window.history.back();
    } else {
      window.history.replaceState(null, "", window.location.pathname);
    }
  }

  return (
    <div className={`mx-auto max-w-3xl ${cart.view.count > 0 ? "pb-28" : "pb-8"}`}>
      {!online && (
        <p
          role="status"
          className="sticky top-0 z-30 bg-t-text px-4 py-2 text-center text-sm font-semibold text-t-background"
        >
          Sin conexión. Revisa tu internet para seguir pidiendo.
        </p>
      )}

      <header className="px-4 pt-6 pb-4">
        <h1 className="font-t-title text-3xl leading-tight font-bold">{store.name}</h1>
        <p className="mt-1 flex flex-wrap items-center gap-2 text-t-muted">
          <span>{title}</span>
          {point.showLabel && (
            <span className="rounded-t border border-t-border bg-t-surface px-3 py-1 text-sm font-semibold text-t-text">
              {point.label}
            </span>
          )}
        </p>
      </header>

      {!store.isOpen && (
        <p role="status" className="mx-4 mb-4 rounded-t border border-t-border bg-t-surface p-4">
          <strong className="block">El local está cerrado</strong>
          Puedes ver la {title.toLowerCase()}, pero por ahora no recibe pedidos.
        </p>
      )}

      <MyOrders qrToken={qrToken} />

      {cart.view.removed.length > 0 && (
        <div role="status" className="mx-4 mb-4 rounded-t border border-t-border bg-t-surface p-4">
          <p>
            Quitamos de tu pedido {cart.view.removed.join(", ")} porque ya no{" "}
            {cart.view.removed.length === 1 ? "está disponible" : "están disponibles"}.
          </p>
          <button
            type="button"
            onClick={cart.dismissRemoved}
            className="mt-2 min-h-11 font-semibold underline"
          >
            Entendido
          </button>
        </div>
      )}

      {categories.length === 0 ? (
        <div className="px-4 py-16 text-center">
          <h2 className="font-t-title text-xl font-bold">Aún no hay productos</h2>
          <p className="mt-2 text-t-muted">
            Este local está preparando su {title.toLowerCase()}. Vuelve a intentarlo en unos
            minutos.
          </p>
        </div>
      ) : (
        <>
          <CategoryNav categories={categories} />
          {categories.map((c) => (
            <section
              key={c.id}
              id={sectionId(c.id)}
              aria-labelledby={`${sectionId(c.id)}-h`}
              className="scroll-mt-16 px-4 pt-6"
            >
              <h2 id={`${sectionId(c.id)}-h`} className="font-t-title mb-3 text-xl font-bold">
                {c.name}
              </h2>
              <ul className={layout === "fotos" ? "grid grid-cols-2 gap-3 sm:grid-cols-3" : ""}>
                {c.products.map((p) => (
                  <li key={p.id}>
                    <ProductItem product={p} layout={layout} onOpen={openProduct} />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </>
      )}

      <ProductSheet
        product={product}
        layout={layout}
        storeOpen={store.isOpen}
        onClose={closeProduct}
        onAdd={cart.add}
      />
      <CartBar view={cart.view} onOpen={openCart} />
      <CartSheet
        open={cartOpen && cart.view.count > 0}
        view={cart.view}
        onClose={() => setCartOpen(false)}
        onQuantity={cart.changeQuantity}
        onRemove={cart.remove}
        unavailableIds={unavailable}
      >
        <Checkout
          qrToken={qrToken}
          store={store}
          view={cart.view}
          openKey={checkoutKey}
          hasUnavailable={hasUnavailable}
          onUnavailable={(ids) => setUnavailable(new Set(ids))}
          onCreated={() => {
            cart.clear();
            setUnavailable(new Set());
          }}
        />
      </CartSheet>
    </div>
  );
}

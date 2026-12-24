"use client";

import { useSearchParams } from "next/navigation";
import { useMemo, useRef, useState } from "react";

import { Button, EmptyState, Notice } from "@/components/ui";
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
import { StoreHeader } from "./StoreHeader";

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
    <div className={`mx-auto max-w-3xl ${cart.view.count > 0 ? "pb-32" : "pb-10"}`}>
      {!online && (
        <Notice tone="offline" sticky className="z-30 py-3" title="Sin conexión">
          Revisa tu internet para seguir pidiendo.
        </Notice>
      )}

      {/* Encabezado con la marca del local (portada, logo, color): se nota de quién es la carta. */}
      <StoreHeader
        name={store.name}
        title={title}
        pointLabel={point.showLabel ? point.label : null}
        logoKey={catalog.theme.logoKey}
        coverKey={catalog.theme.coverKey}
        preload
      />

      <div className="flex flex-col gap-4 px-4 pt-5 empty:hidden">
        {!store.isOpen && (
          <Notice title="El local está cerrado">
            Puedes ver la {title.toLowerCase()}, pero por ahora no recibe pedidos.
          </Notice>
        )}

        {cart.view.removed.length > 0 && (
          <Notice
            title={`Quitamos de tu pedido ${cart.view.removed.join(", ")}`}
            action={
              <Button variant="ghost" onClick={cart.dismissRemoved} className="underline">
                Entendido
              </Button>
            }
          >
            {cart.view.removed.length === 1 ? "Ya no está disponible." : "Ya no están disponibles."}
          </Notice>
        )}

        <MyOrders qrToken={qrToken} />
      </div>

      {categories.length === 0 ? (
        <EmptyState
          className="mx-4 mt-6"
          title="Aún no hay productos"
          description={`Este local está preparando su ${title.toLowerCase()}. Vuelve a intentarlo en unos minutos.`}
        />
      ) : (
        <>
          <CategoryNav categories={categories} />
          {categories.map((c) => (
            <section
              key={c.id}
              id={sectionId(c.id)}
              aria-labelledby={`${sectionId(c.id)}-h`}
              className="scroll-mt-16 px-4 pt-8"
            >
              <h2 id={`${sectionId(c.id)}-h`} className="mb-3 font-ui-title text-2xl leading-tight font-bold">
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

"use client";

import Image from "next/image";
import { useState, type FormEvent } from "react";

import { imageURL } from "@/lib/images";
import { formatCOP } from "@/lib/money";
import {
  archiveProduct,
  createCategory,
  deleteCategory,
  getCatalog,
  reorderCategories,
  reorderProducts,
  setAvailability,
  updateCategory,
} from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { moveItem } from "@/lib/panel/product-form";
import type { AdminCategory, AdminProduct } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { ProductForm } from "./ProductForm";
import { Button, Card, inputClass, LoadError, Loading, Notice, PageTitle, Toggle } from "./ui";

type Editing = { product: AdminProduct | null; categoryId: string } | null;

export function CatalogScreen({ slug }: { slug: string }) {
  const catalog = useResource(`catalog:${slug}`, () => getCatalog(slug));
  const [editing, setEditing] = useState<Editing>(null);
  const [msg, setMsg] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const [newName, setNewName] = useState("");
  const [busy, setBusy] = useState(false);

  if (catalog.error && !catalog.data) return <LoadError message={catalog.error} onRetry={catalog.reload} />;
  if (!catalog.data) return <Loading />;
  const categories = catalog.data;

  if (editing) {
    return (
      <ProductForm
        slug={slug}
        categories={categories}
        product={editing.product}
        categoryId={editing.categoryId}
        onCancel={() => setEditing(null)}
        onDone={() => {
          setMsg({ tone: "ok", text: editing.product ? "Guardamos el producto." : "Creamos el producto." });
          setEditing(null);
          catalog.reload();
        }}
      />
    );
  }

  /** Corre un cambio; si falla, muestra el error y vuelve a pedir el catálogo. */
  async function run(fn: () => Promise<unknown>, ok?: string) {
    setMsg(null);
    setBusy(true);
    try {
      await fn();
      if (ok) setMsg({ tone: "ok", text: ok });
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
      catalog.reload();
    } finally {
      setBusy(false);
    }
  }

  const replaceCategories = (next: AdminCategory[]) => catalog.setData(() => next);
  const patchCategory = (id: string, fn: (c: AdminCategory) => AdminCategory) =>
    catalog.setData((prev) => prev?.map((c) => (c.id === id ? fn(c) : c)));
  const patchProduct = (cid: string, pid: string, fn: (p: AdminProduct) => AdminProduct) =>
    patchCategory(cid, (c) => ({ ...c, products: c.products.map((p) => (p.id === pid ? fn(p) : p)) }));

  async function addCategory(e: FormEvent) {
    e.preventDefault();
    const name = newName.trim();
    if (!name) return setMsg({ tone: "error", text: "Escribe el nombre de la categoría. Ejemplo: Pizzas." });
    await run(async () => {
      const c = await createCategory(slug, name);
      catalog.setData((prev) => [...(prev ?? []), { ...c, products: c.products ?? [] }]);
      setNewName("");
    }, `Creamos la categoría "${name}".`);
  }

  function moveCategory(index: number, dir: -1 | 1) {
    const next = moveItem(categories, index, dir);
    replaceCategories(next);
    void run(() => reorderCategories(slug, next.map((c) => c.id)));
  }

  function moveProduct(c: AdminCategory, index: number, dir: -1 | 1) {
    const products = moveItem(c.products, index, dir);
    patchCategory(c.id, (x) => ({ ...x, products }));
    void run(() => reorderProducts(slug, c.id, products.map((p) => p.id)));
  }

  function renameCategory(c: AdminCategory) {
    const name = window.prompt("Nuevo nombre de la categoría", c.name)?.trim();
    if (!name || name === c.name) return;
    void run(async () => {
      const updated = await updateCategory(slug, c.id, { name });
      patchCategory(c.id, (x) => ({ ...x, name: updated.name }));
    });
  }

  function toggleCategory(c: AdminCategory, isActive: boolean) {
    void run(async () => {
      const updated = await updateCategory(slug, c.id, { isActive });
      patchCategory(c.id, (x) => ({ ...x, isActive: updated.isActive }));
    });
  }

  function removeCategory(c: AdminCategory) {
    if (c.products.length > 0) {
      setMsg({
        tone: "error",
        text: `"${c.name}" todavía tiene productos. Archívalos o muévelos a otra categoría antes de borrarla.`,
      });
      return;
    }
    if (!window.confirm(`¿Borrar la categoría "${c.name}"?`)) return;
    void run(async () => {
      await deleteCategory(slug, c.id);
      catalog.setData((prev) => prev?.filter((x) => x.id !== c.id));
    }, `Borramos "${c.name}".`);
  }

  function toggleAvailable(c: AdminCategory, p: AdminProduct, isAvailable: boolean) {
    void run(async () => {
      const updated = await setAvailability(slug, p.id, isAvailable);
      patchProduct(c.id, p.id, (x) => ({ ...x, isAvailable: updated.isAvailable }));
    });
  }

  function archive(c: AdminCategory, p: AdminProduct) {
    if (!window.confirm(`¿Archivar "${p.name}"? Dejará de aparecer en tu catálogo. Los pedidos anteriores no cambian.`)) {
      return;
    }
    void run(async () => {
      await archiveProduct(slug, p.id);
      patchCategory(c.id, (x) => ({ ...x, products: x.products.filter((y) => y.id !== p.id) }));
    }, `Archivamos "${p.name}".`);
  }

  return (
    <div className="flex flex-col gap-6">
      <PageTitle hint="Organiza tus productos por categorías. Los cambios se ven de inmediato en tus QR.">
        Catálogo
      </PageTitle>

      {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}

      {categories.length === 0 && (
        <Notice>Empieza creando una categoría, por ejemplo &quot;Pizzas&quot; o &quot;Bebidas&quot;. Luego agrega productos.</Notice>
      )}

      {categories.map((c, ci) => (
        <Card key={c.id} className={c.isActive ? "" : "opacity-80"}>
          <div className="flex flex-wrap items-center justify-between gap-3 border-b-2 border-p-border pb-3">
            <h2 className="text-xl font-bold">
              {c.name}
              {!c.isActive && <span className="ml-2 text-base font-semibold text-p-alert">(oculta)</span>}
            </h2>
            <div className="flex flex-wrap items-center gap-2">
              <Toggle
                checked={c.isActive}
                onChange={(v) => toggleCategory(c, v)}
                label={`Mostrar ${c.name} a los clientes`}
                onText="Visible"
                offText="Oculta"
                disabled={busy}
              />
              <Button aria-label={`Subir ${c.name}`} disabled={busy || ci === 0} onClick={() => moveCategory(ci, -1)}>
                ↑
              </Button>
              <Button
                aria-label={`Bajar ${c.name}`}
                disabled={busy || ci === categories.length - 1}
                onClick={() => moveCategory(ci, 1)}
              >
                ↓
              </Button>
              <details className="relative">
                <summary className="flex min-h-11 cursor-pointer items-center px-2 text-p-muted">Más</summary>
                <div className="absolute right-0 z-10 mt-1 flex w-48 flex-col gap-2 rounded-lg border-2 border-p-border bg-p-surface p-2">
                  <Button onClick={() => renameCategory(c)}>Cambiar nombre</Button>
                  <Button variant="danger" onClick={() => removeCategory(c)}>
                    Borrar categoría
                  </Button>
                </div>
              </details>
            </div>
          </div>

          {c.products.length === 0 ? (
            <p className="py-4 text-p-muted">Aún no hay productos en esta categoría.</p>
          ) : (
            <ul className="divide-y-2 divide-p-border">
              {c.products.map((p, pi) => {
                const img = imageURL(p.imageKey);
                return (
                  <li key={p.id} className="flex flex-wrap items-center gap-3 py-3">
                    {img ? (
                      <Image
                        src={img}
                        alt=""
                        width={64}
                        height={64}
                        unoptimized
                        className="size-16 rounded-lg object-cover"
                      />
                    ) : (
                      <div className="flex size-16 items-center justify-center rounded-lg bg-p-background text-xs text-p-muted">
                        Sin foto
                      </div>
                    )}
                    <div className="min-w-40 flex-1">
                      <p className="font-bold">{p.name}</p>
                      <p className="text-p-muted">
                        {formatCOP(p.priceCents)}
                        {p.modifierGroups?.length > 0 && ` · ${p.modifierGroups.length} grupo(s) de opciones`}
                        {p.isAgeRestricted && " · +18"}
                      </p>
                    </div>
                    <Toggle
                      checked={p.isAvailable}
                      onChange={(v) => toggleAvailable(c, p, v)}
                      label={`${p.name} disponible`}
                      onText="Disponible"
                      offText="Agotado"
                      disabled={busy}
                    />
                    <div className="flex gap-1">
                      <Button aria-label={`Subir ${p.name}`} disabled={busy || pi === 0} onClick={() => moveProduct(c, pi, -1)}>
                        ↑
                      </Button>
                      <Button
                        aria-label={`Bajar ${p.name}`}
                        disabled={busy || pi === c.products.length - 1}
                        onClick={() => moveProduct(c, pi, 1)}
                      >
                        ↓
                      </Button>
                    </div>
                    <Button onClick={() => setEditing({ product: p, categoryId: c.id })}>Editar</Button>
                    <Button variant="danger" onClick={() => archive(c, p)} disabled={busy}>
                      Archivar
                    </Button>
                  </li>
                );
              })}
            </ul>
          )}
          <Button
            variant="primary"
            className="mt-3"
            onClick={() => {
              setMsg(null);
              setEditing({ product: null, categoryId: c.id });
            }}
          >
            + Agregar producto a {c.name}
          </Button>
        </Card>
      ))}

      <Card>
        <form onSubmit={addCategory} className="flex flex-wrap items-end gap-3">
          <label className="flex min-w-56 flex-1 flex-col gap-1">
            <span className="font-semibold">Nueva categoría</span>
            <input
              className={inputClass}
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="Ejemplo: Bebidas"
              maxLength={60}
            />
          </label>
          <Button type="submit" variant="primary" disabled={busy}>
            Crear categoría
          </Button>
        </form>
      </Card>
    </div>
  );
}

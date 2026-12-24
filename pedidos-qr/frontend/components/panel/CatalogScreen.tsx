"use client";

import Image from "next/image";
import { useState, type FormEvent } from "react";

import { Badge, Button, Card, EmptyState, Input, Notice, PageHeader } from "@/components/ui";
import { RowSwitch } from "@/components/ui/RowSwitch";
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

import { ConfirmDialog, RenameDialog, type ConfirmRequest, type RenameRequest } from "./dialogs";
import { LoadError, Loading } from "./feedback";
import { DownIcon, ListIcon, PencilIcon, PhotoIcon, PlusIcon, UpIcon } from "./icons";
import { ProductForm } from "./ProductForm";

type Editing = { product: AdminProduct | null; categoryId: string } | null;

const NEW_CATEGORY_ID = "nueva-categoria";
const iconButton = "w-11 shrink-0 px-0!";

export function CatalogScreen({ slug }: { slug: string }) {
  const catalog = useResource(`catalog:${slug}`, () => getCatalog(slug));
  const [editing, setEditing] = useState<Editing>(null);
  const [msg, setMsg] = useState<{
    tone: "success" | "error";
    text: string;
  } | null>(null);
  const [newName, setNewName] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState<ConfirmRequest | null>(null);
  const [renaming, setRenaming] = useState<RenameRequest | null>(null);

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
          setMsg({
            tone: "success",
            text: editing.product ? "Guardamos el producto." : "Creamos el producto.",
          });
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
      if (ok) setMsg({ tone: "success", text: ok });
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
    patchCategory(cid, (c) => ({
      ...c,
      products: c.products.map((p) => (p.id === pid ? fn(p) : p)),
    }));

  async function addCategory(e: FormEvent) {
    e.preventDefault();
    const name = newName.trim();
    if (!name)
      return setMsg({
        tone: "error",
        text: "Escribe el nombre de la categoría. Ejemplo: Pizzas.",
      });
    await run(async () => {
      const c = await createCategory(slug, name);
      catalog.setData((prev) => [...(prev ?? []), { ...c, products: c.products ?? [] }]);
      setNewName("");
    }, `Creamos la categoría “${name}”.`);
  }

  function moveCategory(index: number, dir: -1 | 1) {
    const next = moveItem(categories, index, dir);
    replaceCategories(next);
    void run(() =>
      reorderCategories(
        slug,
        next.map((c) => c.id),
      ),
    );
  }

  function moveProduct(c: AdminCategory, index: number, dir: -1 | 1) {
    const products = moveItem(c.products, index, dir);
    patchCategory(c.id, (x) => ({ ...x, products }));
    void run(() =>
      reorderProducts(
        slug,
        c.id,
        products.map((p) => p.id),
      ),
    );
  }

  function renameCategory(c: AdminCategory) {
    setRenaming({
      title: "Cambiar nombre de la categoría",
      label: "Nombre de la categoría",
      value: c.name,
      maxLength: 60,
      onSave: (name) =>
        void run(async () => {
          const updated = await updateCategory(slug, c.id, { name });
          patchCategory(c.id, (x) => ({ ...x, name: updated.name }));
        }),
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
        text: `“${c.name}” todavía tiene productos. Archívalos o muévelos a otra categoría antes de borrarla.`,
      });
      return;
    }
    setConfirm({
      title: `¿Borrar la categoría “${c.name}”?`,
      description: "Está vacía, así que tus clientes no notarán nada.",
      confirmLabel: "Borrar categoría",
      onConfirm: () =>
        void run(async () => {
          await deleteCategory(slug, c.id);
          catalog.setData((prev) => prev?.filter((x) => x.id !== c.id));
        }, `Borramos “${c.name}”.`),
    });
  }

  function toggleAvailable(c: AdminCategory, p: AdminProduct, isAvailable: boolean) {
    void run(async () => {
      const updated = await setAvailability(slug, p.id, isAvailable);
      patchProduct(c.id, p.id, (x) => ({
        ...x,
        isAvailable: updated.isAvailable,
      }));
    });
  }

  function archive(c: AdminCategory, p: AdminProduct) {
    setConfirm({
      title: `¿Archivar “${p.name}”?`,
      description: "Dejará de aparecer en tu catálogo. Los pedidos anteriores no cambian.",
      confirmLabel: "Archivar producto",
      onConfirm: () =>
        void run(async () => {
          await archiveProduct(slug, p.id);
          patchCategory(c.id, (x) => ({
            ...x,
            products: x.products.filter((y) => y.id !== p.id),
          }));
        }, `Archivamos “${p.name}”.`),
    });
  }

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-8">
      <PageHeader
        className="pb-0"
        title="Catálogo"
        description="Organiza tus productos por categorías. Los cambios se ven de inmediato en tus QR."
      />

      {msg && <Notice tone={msg.tone} title={msg.text} />}

      {categories.length === 0 && (
        <EmptyState
          icon={<ListIcon />}
          title="Aún no tienes categorías"
          description="Empieza con una, por ejemplo “Pizzas” o “Bebidas”. Luego agrega tus productos."
          action={
            <Button onClick={() => document.getElementById(NEW_CATEGORY_ID)?.focus()}>
              Crear mi primera categoría
            </Button>
          }
        />
      )}

      {categories.map((c, ci) => (
        <Card as="section" key={c.id} padding="none" aria-labelledby={`cat-${c.id}`}>
          <div className="flex flex-col gap-2 border-b border-ui-border px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-5">
            <div className="flex min-w-0 items-center gap-3">
              <h2 id={`cat-${c.id}`} className="truncate font-ui-title text-xl font-bold">
                {c.name}
              </h2>
              {!c.isActive && <Badge>Oculta</Badge>}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-1">
              <RowSwitch
                label={`Mostrar ${c.name} a los clientes`}
                checked={c.isActive}
                onChange={(v) => toggleCategory(c, v)}
                stateLabels={["Visible", "Oculta"]}
                disabled={busy}
                className="sm:mr-2"
              />
              <div className="flex items-center gap-1">
                <Button
                  variant="ghost"
                  className={iconButton}
                  aria-label={`Subir ${c.name}`}
                  disabled={busy || ci === 0}
                  onClick={() => moveCategory(ci, -1)}
                >
                  <UpIcon />
                </Button>
                <Button
                  variant="ghost"
                  className={iconButton}
                  aria-label={`Bajar ${c.name}`}
                  disabled={busy || ci === categories.length - 1}
                  onClick={() => moveCategory(ci, 1)}
                >
                  <DownIcon />
                </Button>
                <Button
                  variant="ghost"
                  className={iconButton}
                  aria-label={`Cambiar el nombre de ${c.name}`}
                  onClick={() => renameCategory(c)}
                >
                  <PencilIcon />
                </Button>
                <Button
                  variant="ghost"
                  className="px-3! text-sm text-ui-muted sm:text-base"
                  onClick={() => removeCategory(c)}
                >
                  Borrar
                </Button>
              </div>
            </div>
          </div>

          {c.products.length === 0 ? (
            <p className="px-5 py-6 text-ui-muted">Aún no hay productos en esta categoría.</p>
          ) : (
            <ul className="divide-y divide-ui-border">
              {c.products.map((p, pi) => {
                const img = imageURL(p.imageKey);
                return (
                  <li
                    key={p.id}
                    className="flex flex-col gap-2 px-4 py-4 sm:flex-row sm:items-center sm:gap-4 sm:px-5"
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-4">
                      {img ? (
                        <Image
                          src={img}
                          alt=""
                          width={56}
                          height={56}
                          unoptimized
                          className="size-14 shrink-0 rounded-ui object-cover"
                        />
                      ) : (
                        <div
                          aria-hidden
                          className="grid size-14 shrink-0 place-items-center rounded-ui bg-ui-subtle text-ui-muted"
                        >
                          <PhotoIcon />
                        </div>
                      )}
                      <div className="min-w-0 flex-1">
                        <p className={p.isAvailable ? "font-semibold" : "font-semibold text-ui-muted"}>
                          {p.name}
                        </p>
                        <p className="text-sm text-ui-muted">
                          <span className="font-semibold text-ui-text tabular-nums">
                            {formatCOP(p.priceCents)}
                          </span>
                          {p.modifierGroups?.length > 0 &&
                            ` · ${p.modifierGroups.length} ${p.modifierGroups.length === 1 ? "grupo" : "grupos"} de opciones`}
                          {p.isAgeRestricted && " · +18"}
                        </p>
                      </div>
                      {/* En celular, Editar va junto al nombre; las demás acciones, en la fila de abajo. */}
                      <Button
                        variant="secondary"
                        className="sm:hidden"
                        onClick={() => setEditing({ product: p, categoryId: c.id })}
                      >
                        Editar
                      </Button>
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-1">
                      <RowSwitch
                        label={`${p.name} disponible`}
                        checked={p.isAvailable}
                        onChange={(v) => toggleAvailable(c, p, v)}
                        stateLabels={["Disponible", "Agotado"]}
                        disabled={busy}
                        className="sm:mr-2 sm:min-w-34"
                      />
                      <div className="flex items-center gap-1">
                        <Button
                          variant="ghost"
                          className={iconButton}
                          aria-label={`Subir ${p.name}`}
                          disabled={busy || pi === 0}
                          onClick={() => moveProduct(c, pi, -1)}
                        >
                          <UpIcon />
                        </Button>
                        <Button
                          variant="ghost"
                          className={iconButton}
                          aria-label={`Bajar ${p.name}`}
                          disabled={busy || pi === c.products.length - 1}
                          onClick={() => moveProduct(c, pi, 1)}
                        >
                          <DownIcon />
                        </Button>
                        <Button
                          variant="secondary"
                          className="max-sm:hidden"
                          onClick={() => setEditing({ product: p, categoryId: c.id })}
                        >
                          Editar
                        </Button>
                        <Button
                          variant="ghost"
                          className="px-3! text-sm text-ui-muted sm:text-base"
                          aria-label={`Archivar ${p.name}`}
                          onClick={() => archive(c, p)}
                          disabled={busy}
                        >
                          Archivar
                        </Button>
                      </div>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
          <div className="border-t border-ui-border px-4 py-4 sm:px-5">
            <Button
              variant="secondary"
              onClick={() => {
                setMsg(null);
                setEditing({ product: null, categoryId: c.id });
              }}
            >
              <PlusIcon />
              Agregar producto a {c.name}
            </Button>
          </div>
        </Card>
      ))}

      <Card as="section" padding="lg" aria-labelledby="nueva-categoria-titulo">
        <h2 id="nueva-categoria-titulo" className="sr-only">
          Nueva categoría
        </h2>
        <form onSubmit={addCategory} className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <Input
            id={NEW_CATEGORY_ID}
            className="flex-1"
            label="Nueva categoría"
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder="Ejemplo: Bebidas"
            maxLength={60}
          />
          <Button type="submit" variant={categories.length === 0 ? "primary" : "secondary"} disabled={busy}>
            <PlusIcon />
            Crear categoría
          </Button>
        </form>
      </Card>

      <ConfirmDialog request={confirm} onClose={() => setConfirm(null)} />
      <RenameDialog request={renaming} onClose={() => setRenaming(null)} />
    </div>
  );
}

"use client";

import Image from "next/image";
import Link from "next/link";
import { useState, type FormEvent } from "react";

import { Button, buttonClasses, Card, Input, Notice, Select } from "@/components/ui";
import { imageURL } from "@/lib/images";
import { formatCOP } from "@/lib/money";
import { createCategory, createProduct, uploadImage } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { productExamples } from "@/lib/panel/onboarding";
import { emptyDraft, validateDraft } from "@/lib/panel/product-form";
import type { AdminCategory } from "@/lib/panel/types";

import { PhotoIcon, PlusIcon } from "../icons";
import type { StepProps } from "./OnboardingGuide";

const MAX_IMAGE_BYTES = 5 * 1024 * 1024;

export function StepProducts({ slug, setup, update }: StepProps) {
  const ex = productExamples(setup.store.businessType);
  const categories = setup.categories;
  const products = categories.flatMap((c) => c.products.map((p) => ({ ...p, category: c.name })));

  function addCategory(c: AdminCategory) {
    update((s) => ({ ...s, categories: [...s.categories, { ...c, products: c.products ?? [] }] }));
  }

  return (
    <div className="flex flex-col gap-6">
      {categories.length === 0 ? (
        <CategoryForm slug={slug} example={ex.category} onCreated={addCategory} first />
      ) : (
        <QuickProduct slug={slug} categories={categories} examples={ex} update={update} onNewCategory={addCategory} />
      )}

      {products.length > 0 && (
        <section aria-labelledby="ya-tienes" className="flex flex-col gap-3">
          <h2 id="ya-tienes" className="font-ui-title text-lg font-bold">
            Tus productos <span className="font-normal text-ui-muted">({products.length})</span>
          </h2>
          <ul className="flex flex-col divide-y divide-ui-border rounded-ui-lg border border-ui-border bg-ui-surface">
            {products.map((p) => {
              const img = imageURL(p.imageKey);
              return (
                <li key={p.id} className="flex items-center gap-3 px-4 py-3">
                  {img ? (
                    <Image
                      src={img}
                      alt=""
                      width={48}
                      height={48}
                      unoptimized
                      className="size-12 shrink-0 rounded-ui object-cover"
                    />
                  ) : (
                    <span
                      aria-hidden
                      className="grid size-12 shrink-0 place-items-center rounded-ui bg-ui-subtle text-ui-muted"
                    >
                      <PhotoIcon width={20} height={20} />
                    </span>
                  )}
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-semibold">{p.name}</span>
                    <span className="text-sm text-ui-muted">{p.category}</span>
                  </span>
                  <span className="font-semibold tabular-nums">{formatCOP(p.priceCents)}</span>
                </li>
              );
            })}
          </ul>
          <p className="text-sm text-ui-muted">
            ¿Tamaños, adiciones o descripción?{" "}
            <Link href={`/panel/${slug}/catalogo`} className="font-semibold text-ui-text underline">
              Agrégalos en Catálogo
            </Link>
            .
          </p>
        </section>
      )}

    </div>
  );
}

function CategoryForm({
  slug,
  example,
  onCreated,
  first,
  onCancel,
}: {
  slug: string;
  example: string;
  onCreated: (c: AdminCategory) => void;
  first?: boolean;
  onCancel?: () => void;
}) {
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) return setError(`Escribe el nombre de la categoría. Ej.: ${example}.`);
    setBusy(true);
    setError(null);
    try {
      onCreated(await createCategory(slug, name.trim()));
      setName("");
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card as="section" padding="lg" aria-labelledby="nueva-cat">
      <h2 id="nueva-cat" className="font-ui-title text-lg font-bold">
        {first ? "Primero, crea una categoría" : "Nueva categoría"}
      </h2>
      {first && <p className="mt-1 text-ui-muted">Agrupa tus productos para que tus clientes los encuentren rápido.</p>}
      <form onSubmit={submit} className="mt-5 flex flex-col gap-4 sm:flex-row sm:items-end">
        <Input
          className="flex-1"
          label="Nombre de la categoría"
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={60}
          placeholder={`Ej.: ${example}`}
          autoFocus={!first}
        />
        <div className="flex gap-2">
          <Button type="submit" variant={first ? "primary" : "secondary"} loading={busy}>
            Crear categoría
          </Button>
          {onCancel && (
            <Button variant="ghost" onClick={onCancel}>
              Cancelar
            </Button>
          )}
        </div>
      </form>
      {error && <Notice tone="error" title={error} className="mt-4" />}
    </Card>
  );
}

function QuickProduct({
  slug,
  categories,
  examples,
  update,
  onNewCategory,
}: {
  slug: string;
  categories: AdminCategory[];
  examples: { category: string; product: string; price: string };
  update: StepProps["update"];
  onNewCategory: (c: AdminCategory) => void;
}) {
  const [categoryId, setCategoryId] = useState(categories[0].id);
  const [name, setName] = useState("");
  const [price, setPrice] = useState("");
  const [imageKey, setImageKey] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<string[]>([]);
  const [added, setAdded] = useState<string | null>(null);
  const [newCategory, setNewCategory] = useState(false);

  const current = categories.some((c) => c.id === categoryId) ? categoryId : categories[0].id;

  async function onPhoto(file: File | undefined) {
    if (!file) return;
    setErrors([]);
    if (file.size > MAX_IMAGE_BYTES) return setErrors(["La foto pesa más de 5 MB. Usa una más liviana."]);
    setUploading(true);
    try {
      setImageKey(await uploadImage(slug, file));
    } catch (err) {
      setErrors([errorText(err)]);
    } finally {
      setUploading(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setAdded(null);
    const v = validateDraft({ ...emptyDraft(current), name, price, imageKey });
    if (!v.ok) return setErrors(v.errors);
    setErrors([]);
    setBusy(true);
    try {
      const p = await createProduct(slug, v.input);
      update((s) => ({
        ...s,
        categories: s.categories.map((c) =>
          c.id === current ? { ...c, products: [...c.products, { ...p, modifierGroups: p.modifierGroups ?? [] }] } : c,
        ),
      }));
      setAdded(p.name);
      setName("");
      setPrice("");
      setImageKey(null);
    } catch (err) {
      setErrors([errorText(err)]);
    } finally {
      setBusy(false);
    }
  }

  const photo = imageURL(imageKey);

  return (
    <div className="flex flex-col gap-4">
      <Card as="section" padding="lg" aria-labelledby="nuevo-prod">
        <h2 id="nuevo-prod" className="font-ui-title text-lg font-bold">
          Agrega un producto
        </h2>
        <p className="mt-1 text-ui-muted">Nombre, precio y una foto. Con eso basta para empezar.</p>
        <form onSubmit={submit} className="mt-5 flex flex-col gap-5">
          <div className="grid gap-5 sm:grid-cols-[1fr_12rem]">
            <Input
              label="Nombre"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={80}
              placeholder={`Ej.: ${examples.product}`}
            />
            <Input
              label="Precio"
              hint="En pesos, con impuesto."
              prefix="$"
              inputMode="numeric"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
              placeholder={examples.price}
            />
          </div>

          {categories.length > 1 && (
            <Select label="Categoría" value={current} onChange={(e) => setCategoryId(e.target.value)}>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          )}

          <div className="flex flex-wrap items-center gap-4">
            {photo ? (
              <Image
                src={photo}
                alt="Foto del producto"
                width={80}
                height={80}
                unoptimized
                className="size-20 rounded-ui-lg border border-ui-border object-cover"
              />
            ) : (
              <span
                aria-hidden
                className="grid size-20 place-items-center rounded-ui-lg border border-dashed border-ui-field bg-ui-subtle text-ui-muted"
              >
                <PhotoIcon width={24} height={24} />
              </span>
            )}
            <div className="flex flex-col items-start gap-1">
              <label
                className={buttonClasses({
                  variant: "secondary",
                  className: "cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-ui-text",
                })}
              >
                {uploading ? "Subiendo…" : photo ? "Cambiar foto" : "Subir foto"}
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  className="sr-only"
                  disabled={uploading}
                  onChange={(e) => {
                    void onPhoto(e.target.files?.[0]);
                    e.target.value = "";
                  }}
                />
              </label>
              <span className="text-sm text-ui-muted">Opcional. Desde tu celular puedes tomarla ahí mismo.</span>
            </div>
          </div>

          {errors.length > 0 && (
            <Notice tone="error" title={errors.length === 1 ? errors[0] : "Revisa esto antes de agregar"}>
              {errors.length > 1 && (
                <ul className="list-disc pl-5">
                  {errors.map((e) => (
                    <li key={e}>{e}</li>
                  ))}
                </ul>
              )}
            </Notice>
          )}
          {added && (
            <Notice tone="success" title={`Agregamos “${added}”.`}>
              Agrega otro o sigue con el siguiente paso.
            </Notice>
          )}

          <Button type="submit" size="lg" loading={busy} disabled={uploading} className="sm:self-start">
            <PlusIcon />
            {busy ? "Agregando…" : "Agregar producto"}
          </Button>
        </form>
      </Card>

      {newCategory ? (
        <CategoryForm
          slug={slug}
          example={examples.category}
          onCancel={() => setNewCategory(false)}
          onCreated={(c) => {
            onNewCategory(c);
            setCategoryId(c.id);
            setNewCategory(false);
          }}
        />
      ) : (
        <Button variant="ghost" className="-ml-3 self-start text-ui-muted" onClick={() => setNewCategory(true)}>
          <PlusIcon />
          Crear otra categoría
        </Button>
      )}
    </div>
  );
}

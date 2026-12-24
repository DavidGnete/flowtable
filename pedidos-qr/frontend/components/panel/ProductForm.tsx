"use client";

import Image from "next/image";
import { useState, type FormEvent } from "react";

import { imageURL } from "@/lib/images";
import { createProduct, setModifierGroups, updateProduct, uploadImage } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import {
  draftFromProduct,
  draftKey,
  emptyDraft,
  emptyGroup,
  moveItem,
  validateDraft,
  type GroupDraft,
  type ProductDraft,
} from "@/lib/panel/product-form";
import type { AdminCategory, AdminProduct, GroupInput } from "@/lib/panel/types";

import { Button, Card, Field, inputClass, Notice } from "./ui";

const MAX_IMAGE_BYTES = 5 * 1024 * 1024;

function groupsOf(p: AdminProduct): GroupInput[] {
  return (p.modifierGroups ?? []).map((g) => ({
    name: g.name,
    minSelect: g.minSelect,
    maxSelect: g.maxSelect,
    modifiers: g.modifiers.map((m) => ({ name: m.name, priceCents: m.priceCents, isAvailable: m.isAvailable })),
  }));
}

export function ProductForm({
  slug,
  categories,
  product,
  categoryId,
  onDone,
  onCancel,
}: {
  slug: string;
  categories: AdminCategory[];
  product: AdminProduct | null;
  categoryId: string;
  onDone: () => void;
  onCancel: () => void;
}) {
  const [draft, setDraft] = useState<ProductDraft>(() =>
    product ? draftFromProduct(product) : emptyDraft(categoryId),
  );
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [photoError, setPhotoError] = useState<string | null>(null);

  const set = (patch: Partial<ProductDraft>) => setDraft((d) => ({ ...d, ...patch }));
  const setGroup = (key: string, patch: Partial<GroupDraft>) =>
    setDraft((d) => ({ ...d, groups: d.groups.map((g) => (g.key === key ? { ...g, ...patch } : g)) }));

  async function onPhoto(file: File | undefined) {
    if (!file) return;
    setPhotoError(null);
    if (file.size > MAX_IMAGE_BYTES) {
      setPhotoError("La foto pesa más de 5 MB. Usa una más liviana.");
      return;
    }
    setUploading(true);
    try {
      const key = await uploadImage(slug, file);
      set({ imageKey: key });
    } catch (err) {
      setPhotoError(errorText(err));
    } finally {
      setUploading(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const v = validateDraft(draft);
    if (!v.ok) {
      setErrors(v.errors);
      return;
    }
    setErrors([]);
    setBusy(true);
    try {
      if (product) {
        await updateProduct(slug, product.id, v.input);
        // Las opciones solo se reemplazan si cambiaron: así no se invalidan
        // los carritos abiertos que ya las tienen elegidas.
        if (JSON.stringify(v.groups) !== JSON.stringify(groupsOf(product))) {
          await setModifierGroups(slug, product.id, v.groups);
        }
      } else {
        const created = await createProduct(slug, v.input);
        if (v.groups.length > 0) await setModifierGroups(slug, created.id, v.groups);
      }
      onDone();
    } catch (err) {
      setErrors([errorText(err)]);
      setBusy(false);
    }
  }

  const photo = imageURL(draft.imageKey);

  return (
    <Card className="max-w-3xl">
      <h2 className="mb-4 text-2xl font-bold">{product ? `Editar "${product.name}"` : "Nuevo producto"}</h2>
      <form onSubmit={submit} className="flex flex-col gap-5">
        <Field label="Nombre">
          <input className={inputClass} value={draft.name} onChange={(e) => set({ name: e.target.value })} maxLength={80} />
        </Field>

        <Field label="Descripción (opcional)" hint="Qué trae, tamaño, ingredientes.">
          <textarea
            className={`${inputClass} min-h-20 py-2`}
            value={draft.description}
            onChange={(e) => set({ description: e.target.value })}
            maxLength={300}
          />
        </Field>

        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Precio en pesos" hint="Con impuesto incluido. Ejemplo: 28000.">
            <span className="flex items-center gap-2">
              <span className="text-lg font-semibold">$</span>
              <input
                className={inputClass}
                inputMode="numeric"
                value={draft.price}
                onChange={(e) => set({ price: e.target.value })}
                placeholder="28000"
              />
            </span>
          </Field>
          <Field label="Categoría">
            <select className={inputClass} value={draft.categoryId} onChange={(e) => set({ categoryId: e.target.value })}>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </Field>
        </div>

        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 font-semibold">Foto (opcional)</legend>
          <div className="flex flex-wrap items-center gap-4">
            {photo ? (
              <Image
                src={photo}
                alt="Foto del producto"
                width={128}
                height={128}
                unoptimized
                className="size-32 rounded-lg border-2 border-p-border object-cover"
              />
            ) : (
              <div className="flex size-32 items-center justify-center rounded-lg border-2 border-dashed border-p-border text-center text-sm text-p-muted">
                Sin foto
              </div>
            )}
            <div className="flex flex-col gap-2">
              <label className="inline-flex min-h-11 cursor-pointer items-center rounded-lg border-2 border-p-action px-4 font-semibold">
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
              {photo && (
                <Button variant="ghost" onClick={() => set({ imageKey: null })}>
                  Quitar foto
                </Button>
              )}
              <span className="text-sm text-p-muted">JPG, PNG o WebP de hasta 5 MB.</span>
            </div>
          </div>
          {photoError && <Notice tone="error">{photoError}</Notice>}
        </fieldset>

        <div className="flex flex-col gap-3">
          <label className="flex min-h-11 cursor-pointer items-center gap-3">
            <input
              type="checkbox"
              checked={draft.isAvailable}
              onChange={(e) => set({ isAvailable: e.target.checked })}
              className="size-6"
            />
            <span>
              <span className="font-semibold">Disponible</span>{" "}
              <span className="text-p-muted">(desmárcalo si se agotó)</span>
            </span>
          </label>
          <label className="flex min-h-11 cursor-pointer items-center gap-3">
            <input
              type="checkbox"
              checked={draft.isAgeRestricted}
              onChange={(e) => set({ isAgeRestricted: e.target.checked })}
              className="size-6"
            />
            <span>
              <span className="font-semibold">Solo para mayores de 18</span>{" "}
              <span className="text-p-muted">(la caja verá &quot;Verificar edad&quot;)</span>
            </span>
          </label>
          <label className="flex min-h-11 cursor-pointer items-center gap-3">
            <input
              type="checkbox"
              checked={draft.ownTax}
              onChange={(e) => set({ ownTax: e.target.checked })}
              className="size-6"
            />
            <span className="font-semibold">Este producto tiene un impuesto distinto al del local</span>
          </label>
          {draft.ownTax && (
            <Field label="Impuesto de este producto (%)" hint="Ejemplo: 19 para IVA, 0 si está exento.">
              <input
                className={`${inputClass} max-w-40`}
                inputMode="decimal"
                value={draft.tax}
                onChange={(e) => set({ tax: e.target.value })}
              />
            </Field>
          )}
        </div>

        <fieldset className="flex flex-col gap-3">
          <legend className="text-lg font-bold">Opciones para elegir</legend>
          <p className="text-sm text-p-muted">
            Por ejemplo &quot;Tamaño&quot; (Personal, Familiar) o &quot;Adiciones&quot; (Queso extra +$4.000).
          </p>
          {draft.groups.map((g, gi) => (
            <div key={g.key} className="flex flex-col gap-3 rounded-lg border-2 border-p-border p-3">
              <div className="flex flex-wrap items-end gap-3">
                <div className="min-w-48 flex-1">
                  <Field label="Nombre del grupo">
                    <input
                      className={inputClass}
                      value={g.name}
                      onChange={(e) => setGroup(g.key, { name: e.target.value })}
                      placeholder="Ejemplo: Tamaño"
                      maxLength={60}
                    />
                  </Field>
                </div>
                <div className="w-28">
                  <Field label="Mínimo">
                    <input
                      className={inputClass}
                      inputMode="numeric"
                      value={g.min}
                      onChange={(e) => setGroup(g.key, { min: e.target.value })}
                    />
                  </Field>
                </div>
                <div className="w-28">
                  <Field label="Máximo">
                    <input
                      className={inputClass}
                      inputMode="numeric"
                      value={g.max}
                      onChange={(e) => setGroup(g.key, { max: e.target.value })}
                    />
                  </Field>
                </div>
              </div>
              <p className="text-sm text-p-muted">
                Mínimo 0 = opcional. Mínimo 1 y máximo 1 = el cliente debe elegir una.
              </p>
              <ul className="flex flex-col gap-2">
                {g.modifiers.map((m) => (
                  <li key={m.key} className="flex flex-wrap items-center gap-2">
                    <input
                      aria-label="Nombre de la opción"
                      className={`${inputClass} min-w-40 flex-1`}
                      value={m.name}
                      onChange={(e) =>
                        setGroup(g.key, {
                          modifiers: g.modifiers.map((x) => (x.key === m.key ? { ...x, name: e.target.value } : x)),
                        })
                      }
                      placeholder="Opción"
                      maxLength={60}
                    />
                    <span className="flex items-center gap-1">
                      <span aria-hidden="true">+$</span>
                      <input
                        aria-label="Precio extra en pesos"
                        className={`${inputClass} w-28`}
                        inputMode="numeric"
                        value={m.price}
                        onChange={(e) =>
                          setGroup(g.key, {
                            modifiers: g.modifiers.map((x) => (x.key === m.key ? { ...x, price: e.target.value } : x)),
                          })
                        }
                      />
                    </span>
                    <label className="flex min-h-11 items-center gap-1 text-sm">
                      <input
                        type="checkbox"
                        checked={m.isAvailable}
                        onChange={(e) =>
                          setGroup(g.key, {
                            modifiers: g.modifiers.map((x) =>
                              x.key === m.key ? { ...x, isAvailable: e.target.checked } : x,
                            ),
                          })
                        }
                        className="size-5"
                      />
                      Disponible
                    </label>
                    <Button
                      variant="ghost"
                      aria-label={`Quitar la opción ${m.name}`}
                      onClick={() => setGroup(g.key, { modifiers: g.modifiers.filter((x) => x.key !== m.key) })}
                    >
                      Quitar
                    </Button>
                  </li>
                ))}
              </ul>
              <div className="flex flex-wrap gap-2">
                <Button
                  onClick={() =>
                    setGroup(g.key, {
                      modifiers: [...g.modifiers, { key: draftKey(), name: "", price: "0", isAvailable: true }],
                    })
                  }
                >
                  + Agregar opción
                </Button>
                <Button
                  aria-label="Subir grupo"
                  disabled={gi === 0}
                  onClick={() => set({ groups: moveItem(draft.groups, gi, -1) })}
                >
                  ↑
                </Button>
                <Button
                  aria-label="Bajar grupo"
                  disabled={gi === draft.groups.length - 1}
                  onClick={() => set({ groups: moveItem(draft.groups, gi, 1) })}
                >
                  ↓
                </Button>
                <Button variant="danger" onClick={() => set({ groups: draft.groups.filter((x) => x.key !== g.key) })}>
                  Quitar grupo
                </Button>
              </div>
            </div>
          ))}
          <Button className="self-start" onClick={() => set({ groups: [...draft.groups, emptyGroup()] })}>
            + Agregar grupo de opciones
          </Button>
        </fieldset>

        {errors.length > 0 && (
          <Notice tone="error">
            <ul className="list-disc pl-5">
              {errors.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          </Notice>
        )}

        <div className="flex flex-wrap gap-3">
          <Button type="submit" variant="primary" disabled={busy || uploading} className="min-h-12 text-lg">
            {busy ? "Guardando…" : product ? "Guardar cambios" : "Crear producto"}
          </Button>
          <Button onClick={onCancel} disabled={busy}>
            Volver sin guardar
          </Button>
        </div>
      </form>
    </Card>
  );
}

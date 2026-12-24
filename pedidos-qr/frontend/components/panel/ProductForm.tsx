"use client";

import Image from "next/image";
import { useState, type FormEvent } from "react";

import { Button, buttonClasses, Card, cx, Input, Notice, Select, Switch, Textarea } from "@/components/ui";
import { BackIcon } from "@/components/ui/icons";
import { RowSwitch } from "@/components/ui/RowSwitch";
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

import { DownIcon, PhotoIcon, PlusIcon, UpIcon } from "./icons";

const MAX_IMAGE_BYTES = 5 * 1024 * 1024;

// Campo sin etiqueta visible para las filas de opciones (llevan aria-label).
// Mismo aspecto que los campos de components/ui.
const bareInput =
  "w-full min-h-11 rounded-ui border border-ui-field bg-ui-surface px-3 text-base text-ui-text " +
  "placeholder:text-ui-muted focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-ui-text";

function groupsOf(p: AdminProduct): GroupInput[] {
  return (p.modifierGroups ?? []).map((g) => ({
    name: g.name,
    minSelect: g.minSelect,
    maxSelect: g.maxSelect,
    modifiers: g.modifiers.map((m) => ({
      name: m.name,
      priceCents: m.priceCents,
      isAvailable: m.isAvailable,
    })),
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
    setDraft((d) => ({
      ...d,
      groups: d.groups.map((g) => (g.key === key ? { ...g, ...patch } : g)),
    }));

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

  const updateModifier = (g: GroupDraft, key: string, patch: Partial<GroupDraft["modifiers"][number]>) =>
    setGroup(g.key, {
      modifiers: g.modifiers.map((x) => (x.key === key ? { ...x, ...patch } : x)),
    });

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-8">
      <div>
        <Button variant="ghost" className="-ml-3 text-ui-muted" onClick={onCancel} disabled={busy}>
          <BackIcon width={16} height={16} />
          Catálogo
        </Button>
        <h1 className="mt-1 font-ui-title text-3xl leading-tight font-bold tracking-tight text-balance">
          {product ? `Editar “${product.name}”` : "Nuevo producto"}
        </h1>
      </div>

      <form onSubmit={submit} className="flex flex-col gap-6">
        <Card as="section" padding="lg" className="flex flex-col gap-6" aria-label="Datos del producto">
          <Input
            label="Nombre"
            value={draft.name}
            onChange={(e) => set({ name: e.target.value })}
            maxLength={80}
          />
          <Textarea
            label="Descripción"
            optional
            hint="Qué trae, tamaño, ingredientes."
            value={draft.description}
            onChange={(e) => set({ description: e.target.value })}
            maxLength={300}
          />
          <div className="grid gap-6 sm:grid-cols-2">
            <Input
              label="Precio"
              hint="En pesos, con impuesto incluido."
              prefix="$"
              inputMode="numeric"
              value={draft.price}
              onChange={(e) => set({ price: e.target.value })}
              placeholder="28000"
            />
            <Select
              label="Categoría"
              value={draft.categoryId}
              onChange={(e) => set({ categoryId: e.target.value })}
            >
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </div>
        </Card>

        <Card as="section" padding="lg" aria-labelledby="foto-titulo">
          <h2 id="foto-titulo" className="font-semibold">
            Foto <span className="font-normal text-ui-muted">(opcional)</span>
          </h2>
          <div className="mt-3 flex flex-wrap items-center gap-5">
            {photo ? (
              <Image
                src={photo}
                alt="Foto del producto"
                width={128}
                height={128}
                unoptimized
                className="size-32 rounded-ui-lg border border-ui-border object-cover"
              />
            ) : (
              <div
                aria-hidden
                className="grid size-32 place-items-center rounded-ui-lg border border-dashed border-ui-field bg-ui-subtle text-ui-muted"
              >
                <PhotoIcon width={28} height={28} />
              </div>
            )}
            <div className="flex flex-col items-start gap-2">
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
              {photo && (
                <Button variant="ghost" className="text-ui-muted" onClick={() => set({ imageKey: null })}>
                  Quitar foto
                </Button>
              )}
              <span className="text-sm text-ui-muted">JPG, PNG o WebP de hasta 5 MB.</span>
            </div>
          </div>
          {photoError && <Notice tone="error" title={photoError} className="mt-4" />}
        </Card>

        <Card as="section" padding="lg" className="flex flex-col gap-6" aria-label="Disponibilidad y reglas">
          <Switch
            label="Disponible"
            description="Apágalo si se agotó. Tus clientes lo verán como agotado."
            checked={draft.isAvailable}
            onChange={(v) => set({ isAvailable: v })}
          />
          <Switch
            label="Solo para mayores de 18"
            description="La caja verá “Verificar edad” en el pedido."
            checked={draft.isAgeRestricted}
            onChange={(v) => set({ isAgeRestricted: v })}
          />
          <Switch
            label="Impuesto distinto al del local"
            description="Actívalo solo si este producto lleva otro impuesto."
            checked={draft.ownTax}
            onChange={(v) => set({ ownTax: v })}
          />
          {draft.ownTax && (
            <Input
              className="max-w-48"
              label="Impuesto de este producto"
              hint="Ejemplo: 19 para IVA, 0 si está exento."
              suffix="%"
              inputMode="decimal"
              value={draft.tax}
              onChange={(e) => set({ tax: e.target.value })}
            />
          )}
        </Card>

        <Card as="section" padding="lg" className="flex flex-col gap-5" aria-labelledby="opciones-titulo">
          <div>
            <h2 id="opciones-titulo" className="font-ui-title text-xl font-bold">
              Opciones para elegir
            </h2>
            <p className="mt-1 text-ui-muted">
              Por ejemplo “Tamaño” (Personal, Familiar) o “Adiciones” (Queso extra +$4.000).
            </p>
          </div>

          {draft.groups.map((g, gi) => (
            <fieldset
              key={g.key}
              className="flex flex-col gap-4 rounded-ui-lg border border-ui-border bg-ui-bg p-4"
            >
              <legend className="sr-only">Grupo {g.name || gi + 1}</legend>
              <div className="grid grid-cols-2 gap-4 sm:grid-cols-[1fr_7rem_7rem]">
                <Input
                  className="col-span-2 sm:col-span-1"
                  label="Nombre del grupo"
                  value={g.name}
                  onChange={(e) => setGroup(g.key, { name: e.target.value })}
                  placeholder="Ejemplo: Tamaño"
                  maxLength={60}
                />
                <Input
                  label="Mínimo"
                  inputMode="numeric"
                  value={g.min}
                  onChange={(e) => setGroup(g.key, { min: e.target.value })}
                />
                <Input
                  label="Máximo"
                  inputMode="numeric"
                  value={g.max}
                  onChange={(e) => setGroup(g.key, { max: e.target.value })}
                />
              </div>
              <p className="-mt-2 text-sm text-ui-muted">
                Mínimo 0 = opcional. Mínimo 1 y máximo 1 = el cliente debe elegir una.
              </p>

              {g.modifiers.length > 0 && (
                <ul className="flex flex-col gap-3 sm:gap-2">
                  {g.modifiers.map((m) => (
                    <li
                      key={m.key}
                      className="flex flex-wrap items-center gap-2 border-b border-ui-border pb-3 last:border-0 sm:border-0 sm:pb-0"
                    >
                      <input
                        aria-label="Nombre de la opción"
                        className={cx(bareInput, "min-w-0 flex-1 basis-32")}
                        value={m.name}
                        onChange={(e) => updateModifier(g, m.key, { name: e.target.value })}
                        placeholder="Opción"
                        maxLength={60}
                      />
                      <span className="relative w-28 shrink-0">
                        <span
                          aria-hidden
                          className="pointer-events-none absolute inset-y-0 left-3 grid place-items-center text-ui-muted"
                        >
                          +$
                        </span>
                        <input
                          aria-label="Precio extra en pesos"
                          className={cx(bareInput, "pl-9")}
                          inputMode="numeric"
                          value={m.price}
                          onChange={(e) => updateModifier(g, m.key, { price: e.target.value })}
                        />
                      </span>
                      <span className="flex items-center gap-2 max-sm:w-full max-sm:justify-between">
                        <RowSwitch
                          label={`${m.name || "Opción"} disponible`}
                          checked={m.isAvailable}
                          onChange={(v) => updateModifier(g, m.key, { isAvailable: v })}
                          stateLabels={["Disponible", "Agotada"]}
                        />
                        <Button
                          variant="ghost"
                          className="text-ui-muted"
                          aria-label={`Quitar la opción ${m.name}`}
                          onClick={() =>
                            setGroup(g.key, {
                              modifiers: g.modifiers.filter((x) => x.key !== m.key),
                            })
                          }
                        >
                          Quitar
                        </Button>
                      </span>
                    </li>
                  ))}
                </ul>
              )}

              <div className="flex flex-wrap items-center gap-1">
                <Button
                  variant="secondary"
                  className="mr-auto"
                  onClick={() =>
                    setGroup(g.key, {
                      modifiers: [
                        ...g.modifiers,
                        {
                          key: draftKey(),
                          name: "",
                          price: "0",
                          isAvailable: true,
                        },
                      ],
                    })
                  }
                >
                  <PlusIcon />
                  Agregar opción
                </Button>
                <Button
                  variant="ghost"
                  className="w-11 shrink-0 px-0!"
                  aria-label="Subir grupo"
                  disabled={gi === 0}
                  onClick={() => set({ groups: moveItem(draft.groups, gi, -1) })}
                >
                  <UpIcon />
                </Button>
                <Button
                  variant="ghost"
                  className="w-11 shrink-0 px-0!"
                  aria-label="Bajar grupo"
                  disabled={gi === draft.groups.length - 1}
                  onClick={() => set({ groups: moveItem(draft.groups, gi, 1) })}
                >
                  <DownIcon />
                </Button>
                <Button
                  variant="ghost"
                  className="text-ui-muted"
                  onClick={() => set({ groups: draft.groups.filter((x) => x.key !== g.key) })}
                >
                  Quitar grupo
                </Button>
              </div>
            </fieldset>
          ))}

          <Button
            variant="secondary"
            className="self-start"
            onClick={() => set({ groups: [...draft.groups, emptyGroup()] })}
          >
            <PlusIcon />
            Agregar grupo de opciones
          </Button>
        </Card>

        {errors.length > 0 && (
          <Notice tone="error" title="Revisa esto antes de guardar">
            <ul className="list-disc pl-5">
              {errors.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          </Notice>
        )}

        <div className="flex flex-col-reverse gap-3 sm:flex-row">
          <Button size="lg" variant="ghost" onClick={onCancel} disabled={busy}>
            Volver sin guardar
          </Button>
          <Button type="submit" size="lg" loading={busy} disabled={uploading} className="sm:order-first">
            {busy ? "Guardando…" : product ? "Guardar cambios" : "Crear producto"}
          </Button>
        </div>
      </form>
    </div>
  );
}

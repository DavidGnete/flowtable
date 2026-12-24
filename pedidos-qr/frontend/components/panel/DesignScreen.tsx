"use client";

import Image from "next/image";
import { useState } from "react";

import { ProductItem } from "@/components/catalog/ProductItem";
import { StoreHeader } from "@/components/catalog/StoreHeader";
import { Button, buttonClasses, Card, ChoiceGroup, cx, Notice, PageHeader } from "@/components/ui";
import type { Product, Theme } from "@/lib/catalog/types";
import { catalogTitle } from "@/lib/copy";
import { themeFontVariables } from "@/lib/fonts";
import { imageURL } from "@/lib/images";
import { getCatalog, getStore, getTheme, saveTheme, uploadImage } from "@/lib/panel/api";
import { brandWarning, contrastMessage, onBrand } from "@/lib/panel/contrast";
import { ApiError, errorText } from "@/lib/panel/errors";
import { fontInfo, layoutInfo, presetInfo, radiusInfo } from "@/lib/panel/labels";
import type { AdminCategory } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";
import presets from "@/lib/theme/presets.json";
import { themeStyle } from "@/lib/theme/style";

import { LoadError, Loading } from "./feedback";
import { PhotoIcon } from "./icons";

const MAX_IMAGE_BYTES = 5 * 1024 * 1024;

type PresetName = keyof typeof presets;

function isPreset(v: string): v is PresetName {
  return v in presets;
}

/** Tema de la vista previa: el preset con lo que el dueño cambió. */
function previewTheme(t: Theme): Theme {
  const base = isPreset(t.preset) ? presets[t.preset] : presets.vitrina;
  return {
    ...base,
    preset: t.preset,
    brand: t.brand,
    onBrand: onBrand(t.brand),
    font: t.font,
    radius: t.radius,
    layout: t.layout,
    logoKey: t.logoKey ?? null,
    coverKey: t.coverKey ?? null,
  } as Theme;
}

export function DesignScreen({ slug }: { slug: string }) {
  const data = useResource(`design:${slug}`, async () => {
    const [theme, store, categories] = await Promise.all([getTheme(slug), getStore(slug), getCatalog(slug)]);
    return { theme, store, categories };
  });
  if (data.error && !data.data) return <LoadError message={data.error} onRetry={data.reload} />;
  if (!data.data) return <Loading />;
  return (
    <DesignEditor
      slug={slug}
      initial={data.data.theme}
      storeName={data.data.store.name}
      businessType={data.data.store.businessType}
      categories={data.data.categories}
    />
  );
}

function DesignEditor({
  slug,
  initial,
  storeName,
  businessType,
  categories,
}: {
  slug: string;
  initial: Theme;
  storeName: string;
  businessType: string;
  categories: AdminCategory[];
}) {
  const [theme, setTheme] = useState<Theme>(initial);
  const [msg, setMsg] = useState<{
    tone: "success" | "error";
    text: string;
    suggested?: string;
  } | null>(null);
  const [busy, setBusy] = useState(false);
  const warning = brandWarning(theme.brand);

  function change(patch: Partial<Theme>) {
    setMsg(null);
    setTheme((t) => ({ ...t, ...patch }));
  }

  function pickPreset(name: string) {
    if (!isPreset(name)) return;
    const p = presets[name];
    change({
      preset: name,
      brand: p.brand,
      font: p.font as Theme["font"],
      radius: p.radius as Theme["radius"],
      layout: p.layout as Theme["layout"],
    });
  }

  async function save() {
    setBusy(true);
    setMsg(null);
    try {
      const saved = await saveTheme(slug, {
        preset: theme.preset,
        brand: theme.brand,
        layout: theme.layout,
        font: theme.font,
        radius: theme.radius,
        logoKey: theme.logoKey ?? null,
        coverKey: theme.coverKey ?? null,
      });
      setTheme(saved);
      setMsg({
        tone: "success",
        text: "Guardamos el diseño. Tus clientes ya lo ven así.",
      });
    } catch (err) {
      if (err instanceof ApiError && err.code === "THEME_CONTRAST") {
        const s = err.details.suggestedBrand;
        setMsg({
          tone: "error",
          text: contrastMessage(err.details.pairs),
          suggested: typeof s === "string" && /^#[0-9a-f]{6}$/.test(s) ? s : undefined,
        });
      } else {
        setMsg({ tone: "error", text: errorText(err) });
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        className="pb-0"
        title="Diseño"
        description="Elige un estilo de partida y ajústalo a tu marca. En la vista previa ves cómo queda en el celular."
      />
      <div className="grid gap-8 lg:grid-cols-[1fr_360px]">
        <div className="flex flex-col gap-6">
          <Card as="section" padding="lg">
            <fieldset>
              <legend className="font-ui-title text-lg font-bold">Estilo</legend>
              <div className="mt-4 grid gap-3 sm:grid-cols-2">
                {presetInfo.map((p) => {
                  const colors = isPreset(p.value) ? presets[p.value] : presets.vitrina;
                  const selected = theme.preset === p.value;
                  return (
                    <label
                      key={p.value}
                      className={cx(
                        "flex min-h-16 cursor-pointer items-center gap-3 rounded-ui border p-3 transition-colors",
                        "has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ui-text",
                        selected
                          ? "border-ui-accent ring-1 ring-ui-accent"
                          : "border-ui-border hover:border-ui-field",
                      )}
                    >
                      <input
                        type="radio"
                        name="preset"
                        checked={selected}
                        onChange={() => pickPreset(p.value)}
                        className="sr-only"
                      />
                      <span
                        aria-hidden
                        className="grid size-11 shrink-0 place-items-center rounded-ui border border-ui-border"
                        style={{ background: colors.background }}
                      >
                        <span className="size-5 rounded-full" style={{ background: colors.brand }} />
                      </span>
                      <span className="min-w-0">
                        <span className="block font-semibold">{p.label}</span>
                        <span className="text-sm text-ui-muted">{p.hint}</span>
                      </span>
                    </label>
                  );
                })}
              </div>
            </fieldset>
          </Card>

          <Card as="section" padding="lg" aria-labelledby="marca-titulo">
            <h2 id="marca-titulo" className="font-ui-title text-lg font-bold">
              Logo y portada <span className="text-sm font-normal text-ui-muted">(opcional)</span>
            </h2>
            <p className="mt-1 text-ui-muted">Así tus clientes reconocen tu local apenas escanean el QR.</p>
            <div className="mt-5 flex flex-col gap-6">
              <ImageField
                slug={slug}
                kind="logo"
                value={theme.logoKey ?? null}
                onChange={(logoKey) => change({ logoKey })}
              />
              <ImageField
                slug={slug}
                kind="cover"
                value={theme.coverKey ?? null}
                onChange={(coverKey) => change({ coverKey })}
              />
            </div>
          </Card>

          <Card as="section" padding="lg">
            <label htmlFor="brand-color" className="font-ui-title text-lg font-bold">
              Color de tu marca
            </label>
            <p className="mt-1 text-ui-muted">Se usa en los botones y en la categoría elegida.</p>
            <div className="mt-4 flex items-center gap-3">
              <input
                id="brand-color"
                type="color"
                value={theme.brand}
                onChange={(e) => change({ brand: e.target.value.toLowerCase() })}
                className="h-12 w-20 cursor-pointer rounded-ui border border-ui-field bg-ui-surface p-1"
              />
              <span className="font-mono text-ui-muted">{theme.brand}</span>
            </div>
            {warning && <Notice tone="error" title={warning} className="mt-4" />}
          </Card>

          <Card as="section" padding="lg">
            <ChoiceGroup
              legend="Cómo se ven los productos"
              name="layout"
              grid
              options={layoutInfo}
              value={theme.layout}
              onChange={(v) => change({ layout: v })}
            />
          </Card>

          <Card as="section" padding="lg">
            <details className="group">
              <summary className="min-h-11 cursor-pointer content-center font-ui-title text-lg font-bold">
                Letra y esquinas <span className="text-sm font-normal text-ui-muted">(opcional)</span>
              </summary>
              <div className="mt-4 flex flex-col gap-6">
                <ChoiceGroup
                  legend="Letra"
                  name="font"
                  options={fontInfo}
                  value={theme.font}
                  onChange={(v) => change({ font: v })}
                />
                <ChoiceGroup
                  legend="Esquinas"
                  name="radius"
                  options={radiusInfo}
                  value={theme.radius}
                  onChange={(v) => change({ radius: v })}
                />
              </div>
            </details>
          </Card>

          {msg && (
            <Notice
              tone={msg.tone}
              title={msg.text}
              action={
                msg.suggested ? (
                  <Button variant="secondary" onClick={() => change({ brand: msg.suggested })}>
                    <span aria-hidden className="size-5 rounded-full" style={{ background: msg.suggested }} />
                    Usar {msg.suggested}
                  </Button>
                ) : undefined
              }
            />
          )}
          <Button
            size="lg"
            onClick={save}
            loading={busy}
            disabled={warning !== null}
            className="sm:self-start"
          >
            {busy ? "Guardando…" : "Guardar diseño"}
          </Button>
        </div>

        <aside aria-label="Vista previa" className="lg:sticky lg:top-6 lg:self-start">
          <p className="mb-3 text-sm font-semibold text-ui-muted">Vista previa en un celular</p>
          <Preview
            theme={previewTheme(theme)}
            storeName={storeName}
            businessType={businessType}
            categories={categories}
          />
        </aside>
      </div>
    </div>
  );
}

const imageCopy = {
  logo: {
    title: "Tu logo",
    hint: "Sube tu logo. Se ve redondo junto al nombre de tu local; queda mejor si es cuadrado.",
    upload: "Subir logo",
    replace: "Cambiar logo",
    remove: "Quitar logo",
  },
  cover: {
    title: "Foto de portada",
    hint: "Tu local, tu plato estrella o tu vitrina. Va arriba del catálogo; usa una foto horizontal.",
    upload: "Subir portada",
    replace: "Cambiar portada",
    remove: "Quitar portada",
  },
} as const;

/** Subir, ver y quitar el logo o la portada. Se guarda con "Guardar diseño". */
function ImageField({
  slug,
  kind,
  value,
  onChange,
}: {
  slug: string;
  kind: "logo" | "cover";
  value: string | null;
  onChange: (key: string | null) => void;
}) {
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const copy = imageCopy[kind];
  const src = imageURL(value);
  const titleId = `${kind}-titulo`;

  async function onFile(file: File | undefined) {
    if (!file) return;
    setError(null);
    if (file.size > MAX_IMAGE_BYTES) {
      setError("La imagen pesa más de 5 MB. Usa una más liviana.");
      return;
    }
    setUploading(true);
    try {
      onChange(await uploadImage(slug, file));
    } catch (err) {
      setError(errorText(err));
    } finally {
      setUploading(false);
    }
  }

  const box = kind === "logo" ? "size-24 rounded-full" : "aspect-video w-full max-w-60 rounded-ui-lg sm:w-60";

  return (
    <div role="group" aria-labelledby={titleId}>
      <h3 id={titleId} className="font-semibold">
        {copy.title}
      </h3>
      <p className="mt-0.5 text-sm text-ui-muted">{copy.hint}</p>
      <div className="mt-3 flex flex-wrap items-center gap-5">
        {src ? (
          <span
            className={cx(
              "relative block shrink-0 overflow-hidden border border-ui-border",
              box,
              kind === "logo" && "bg-white",
            )}
          >
            <Image
              src={src}
              alt={kind === "logo" ? "Tu logo" : "Tu foto de portada"}
              fill
              sizes={kind === "logo" ? "96px" : "240px"}
              className={kind === "logo" ? "object-contain p-[6%]" : "object-cover"}
            />
          </span>
        ) : (
          <span
            aria-hidden
            className={cx(
              "grid shrink-0 place-items-center border border-dashed border-ui-field bg-ui-subtle text-ui-muted",
              box,
            )}
          >
            <PhotoIcon width={28} height={28} />
          </span>
        )}
        <div className="flex flex-col items-start gap-2">
          <label
            className={buttonClasses({
              variant: "secondary",
              className: "cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-ui-text",
            })}
          >
            {uploading ? "Subiendo…" : src ? copy.replace : copy.upload}
            <input
              type="file"
              accept="image/jpeg,image/png,image/webp"
              className="sr-only"
              disabled={uploading}
              onChange={(e) => {
                void onFile(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
          </label>
          {src && (
            <Button variant="ghost" className="text-ui-muted" onClick={() => onChange(null)}>
              {copy.remove}
            </Button>
          )}
          <span className="text-sm text-ui-muted">JPG, PNG o WebP de hasta 5 MB.</span>
        </div>
      </div>
      {error && <Notice tone="error" title={error} className="mt-4" />}
    </div>
  );
}

const sample: Product[] = [
  {
    id: "s1",
    name: "Producto de ejemplo",
    description: "Así se verá la descripción de tus productos.",
    priceCents: 2_800_000,
    imageKey: null,
    isAvailable: true,
    isAgeRestricted: false,
    modifierGroups: [],
  },
  {
    id: "s2",
    name: "Otro producto",
    description: "",
    priceCents: 1_200_000,
    imageKey: null,
    isAvailable: true,
    isAgeRestricted: false,
    modifierGroups: [],
  },
];

function Preview({
  theme,
  storeName,
  businessType,
  categories,
}: {
  theme: Theme;
  storeName: string;
  businessType: string;
  categories: AdminCategory[];
}) {
  const real = categories
    .filter((c) => c.isActive && c.products.length > 0)
    .slice(0, 2)
    .map((c) => ({
      id: c.id,
      name: c.name,
      products: c.products.slice(0, 4).map((p): Product => ({
        id: p.id,
        name: p.name,
        description: p.description ?? "",
        priceCents: p.priceCents,
        imageKey: p.imageKey,
        isAvailable: p.isAvailable,
        isAgeRestricted: p.isAgeRestricted,
        modifierGroups: [],
      })),
    }));
  const sections =
    real.length > 0 ? real : [{ id: "sample", name: "Categoría de ejemplo", products: sample }];
  const layout = theme.layout;

  return (
    <div
      style={themeStyle(theme)}
      className={`${themeFontVariables} ui-cliente font-t-body h-160 w-full max-w-90 overflow-y-auto rounded-[28px] border-8 border-ui-text bg-t-background shadow-ui-float text-t-text`}
    >
      <StoreHeader
        name={storeName}
        title={catalogTitle(businessType)}
        logoKey={theme.logoKey}
        coverKey={theme.coverKey}
        coverSizes="344px"
        compact
      />
      <div className="flex gap-2 overflow-hidden px-4 py-2">
        {sections.map((s, i) => (
          <span
            key={s.id}
            className={`rounded-t px-3 py-1 text-sm font-semibold whitespace-nowrap ${
              i === 0 ? "bg-t-brand text-t-on-brand" : "border border-t-border text-t-text"
            }`}
          >
            {s.name}
          </span>
        ))}
      </div>
      {sections.map((s) => (
        <section key={s.id} className="px-4 pt-4">
          <p className="font-t-title mb-3 text-xl font-bold">{s.name}</p>
          <ul className={layout === "fotos" ? "grid grid-cols-2 gap-3" : ""}>
            {s.products.map((p) => (
              <li key={p.id}>
                <ProductItem product={p} layout={layout} onOpen={() => {}} />
              </li>
            ))}
          </ul>
        </section>
      ))}
      <div className="sticky bottom-0 p-3">
        <span className="flex min-h-12 items-center justify-center rounded-t bg-t-brand font-semibold text-t-on-brand">
          Ver pedido · $40.000
        </span>
      </div>
    </div>
  );
}

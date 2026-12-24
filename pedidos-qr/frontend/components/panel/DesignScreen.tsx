"use client";

import { useState } from "react";

import { ProductItem } from "@/components/catalog/ProductItem";
import type { Product, Theme } from "@/lib/catalog/types";
import { catalogTitle } from "@/lib/copy";
import { themeFontVariables } from "@/lib/fonts";
import { getCatalog, getStore, getTheme, saveTheme } from "@/lib/panel/api";
import { brandWarning, contrastMessage, onBrand } from "@/lib/panel/contrast";
import { ApiError, errorText } from "@/lib/panel/errors";
import { fontInfo, layoutInfo, presetInfo, radiusInfo } from "@/lib/panel/labels";
import type { AdminCategory } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";
import presets from "@/lib/theme/presets.json";
import { themeStyle } from "@/lib/theme/style";

import { Button, Card, LoadError, Loading, Notice, PageTitle } from "./ui";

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
  const [msg, setMsg] = useState<{ tone: "ok" | "error"; text: string; suggested?: string } | null>(null);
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
      });
      setTheme(saved);
      setMsg({ tone: "ok", text: "Guardamos el diseño. Tus clientes ya lo ven así." });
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
    <div>
      <PageTitle hint="Elige un estilo de partida y ajústalo. A la derecha ves cómo queda.">Diseño</PageTitle>
      <div className="grid gap-6 lg:grid-cols-[1fr_380px]">
        <div className="flex flex-col gap-6">
          <Card>
            <fieldset>
              <legend className="mb-3 text-lg font-bold">Estilo</legend>
              <div className="grid gap-2 sm:grid-cols-2">
                {presetInfo.map((p) => {
                  const colors = isPreset(p.value) ? presets[p.value] : presets.vitrina;
                  return (
                    <label
                      key={p.value}
                      className={`flex min-h-16 cursor-pointer items-center gap-3 rounded-lg border-2 p-3 ${
                        theme.preset === p.value ? "border-p-action bg-p-background" : "border-p-border"
                      }`}
                    >
                      <input
                        type="radio"
                        name="preset"
                        checked={theme.preset === p.value}
                        onChange={() => pickPreset(p.value)}
                        className="size-5"
                      />
                      <span
                        aria-hidden="true"
                        className="flex size-10 shrink-0 items-center justify-center rounded-md border border-p-border"
                        style={{ background: colors.background }}
                      >
                        <span className="size-5 rounded-full" style={{ background: colors.brand }} />
                      </span>
                      <span>
                        <span className="block font-semibold">{p.label}</span>
                        <span className="text-sm text-p-muted">{p.hint}</span>
                      </span>
                    </label>
                  );
                })}
              </div>
            </fieldset>
          </Card>

          <Card>
            <label className="flex flex-col gap-2">
              <span className="text-lg font-bold">Color de tu marca</span>
              <span className="text-sm text-p-muted">Se usa en los botones y la categoría elegida.</span>
              <span className="flex items-center gap-3">
                <input
                  type="color"
                  value={theme.brand}
                  onChange={(e) => change({ brand: e.target.value.toLowerCase() })}
                  className="h-12 w-20 cursor-pointer rounded-lg border-2 border-p-border bg-p-surface"
                />
                <span className="font-mono">{theme.brand}</span>
              </span>
            </label>
            {warning && (
              <div className="mt-3">
                <Notice tone="error">{warning}</Notice>
              </div>
            )}
          </Card>

          <Card>
            <fieldset>
              <legend className="mb-3 text-lg font-bold">Cómo se ven los productos</legend>
              <div className="flex flex-col gap-2">
                {layoutInfo.map((l) => (
                  <label
                    key={l.value}
                    className={`flex min-h-12 cursor-pointer items-center gap-3 rounded-lg border-2 px-3 ${
                      theme.layout === l.value ? "border-p-action bg-p-background" : "border-p-border"
                    }`}
                  >
                    <input
                      type="radio"
                      name="layout"
                      checked={theme.layout === l.value}
                      onChange={() => change({ layout: l.value })}
                      className="size-5"
                    />
                    <span>
                      <span className="font-semibold">{l.label}</span>{" "}
                      <span className="text-sm text-p-muted">{l.hint}</span>
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          </Card>

          <Card>
            <details>
              <summary className="min-h-11 cursor-pointer content-center text-lg font-bold">
                Letra y esquinas
              </summary>
              <div className="mt-3 grid gap-4 sm:grid-cols-2">
                <OptionGroup
                  legend="Letra"
                  name="font"
                  options={fontInfo}
                  value={theme.font}
                  onChange={(v) => change({ font: v })}
                />
                <OptionGroup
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
            <Notice tone={msg.tone}>
              {msg.text}
              {msg.suggested && (
                <Button className="mt-2 flex" onClick={() => change({ brand: msg.suggested })}>
                  <span aria-hidden="true" className="size-5 rounded" style={{ background: msg.suggested }} />
                  Usar este color ({msg.suggested})
                </Button>
              )}
            </Notice>
          )}
          <Button
            variant="primary"
            onClick={save}
            disabled={busy || warning !== null}
            className="min-h-12 self-start text-lg"
          >
            {busy ? "Guardando…" : "Guardar diseño"}
          </Button>
        </div>

        <aside aria-label="Vista previa" className="lg:sticky lg:top-4 lg:self-start">
          <p className="mb-2 font-semibold text-p-muted">Vista previa en un celular</p>
          <Preview theme={previewTheme(theme)} storeName={storeName} businessType={businessType} categories={categories} />
        </aside>
      </div>
    </div>
  );
}

function OptionGroup<V extends string>({
  legend,
  name,
  options,
  value,
  onChange,
}: {
  legend: string;
  name: string;
  options: { value: V; label: string }[];
  value: string;
  onChange: (v: V) => void;
}) {
  return (
    <fieldset>
      <legend className="mb-2 font-semibold">{legend}</legend>
      <div className="flex flex-col gap-1">
        {options.map((o) => (
          <label key={o.value} className="flex min-h-11 cursor-pointer items-center gap-2">
            <input
              type="radio"
              name={name}
              checked={value === o.value}
              onChange={() => onChange(o.value)}
              className="size-5"
            />
            {o.label}
          </label>
        ))}
      </div>
    </fieldset>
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
      products: c.products.slice(0, 4).map(
        (p): Product => ({
          id: p.id,
          name: p.name,
          description: p.description ?? "",
          priceCents: p.priceCents,
          imageKey: p.imageKey,
          isAvailable: p.isAvailable,
          isAgeRestricted: p.isAgeRestricted,
          modifierGroups: [],
        }),
      ),
    }));
  const sections = real.length > 0 ? real : [{ id: "sample", name: "Categoría de ejemplo", products: sample }];
  const layout = theme.layout;

  return (
    <div
      style={themeStyle(theme)}
      className={`${themeFontVariables} font-t-body h-160 w-full max-w-90 overflow-y-auto rounded-[28px] border-8 border-p-text bg-t-background text-t-text`}
    >
      <div className="px-4 pt-6 pb-2">
        <p className="font-t-title text-2xl leading-tight font-bold">{storeName}</p>
        <p className="mt-1 text-t-muted">{catalogTitle(businessType)}</p>
      </div>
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

"use client";

import Link from "next/link";
import { useState } from "react";

import { Button, Card, cx, Notice } from "@/components/ui";
import type { Theme } from "@/lib/catalog/types";
import { catalogTitle } from "@/lib/copy";
import { themeFontVariables } from "@/lib/fonts";
import { formatCOP } from "@/lib/money";
import { saveTheme } from "@/lib/panel/api";
import { brandWarning, contrastMessage, onBrand } from "@/lib/panel/contrast";
import { ApiError, errorText } from "@/lib/panel/errors";
import { presetInfo } from "@/lib/panel/labels";
import { productExamples } from "@/lib/panel/onboarding";
import presets from "@/lib/theme/presets.json";
import { themeStyle } from "@/lib/theme/style";

import type { StepProps } from "./OnboardingGuide";

type PresetName = keyof typeof presets;
const isPreset = (v: string): v is PresetName => v in presets;

type Choice = { preset: PresetName; brand: string };

function themeFor(c: Choice): Theme {
  const p = presets[c.preset];
  return { ...p, preset: c.preset, brand: c.brand, onBrand: onBrand(c.brand) } as Theme;
}

export function StepStyle({ slug, setup, update, confirm, next }: StepProps) {
  const [choice, setChoice] = useState<Choice>(() => ({
    preset: isPreset(setup.theme.preset) ? setup.theme.preset : "vitrina",
    brand: setup.theme.brand,
  }));
  const [msg, setMsg] = useState<{ text: string; suggested?: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const warning = brandWarning(choice.brand);
  const theme = themeFor(choice);

  async function save() {
    setBusy(true);
    setMsg(null);
    try {
      // Sin logoKey ni coverKey: el servidor conserva el logo y la portada.
      const saved = await saveTheme(slug, {
        preset: theme.preset,
        brand: theme.brand,
        layout: theme.layout,
        font: theme.font,
        radius: theme.radius,
      });
      update((s) => ({ ...s, theme: saved }));
      confirm();
      next();
    } catch (err) {
      if (err instanceof ApiError && err.code === "THEME_CONTRAST") {
        const s = err.details.suggestedBrand;
        setMsg({
          text: contrastMessage(err.details.pairs),
          suggested: typeof s === "string" && /^#[0-9a-f]{6}$/.test(s) ? s : undefined,
        });
      } else {
        setMsg({ text: errorText(err) });
      }
      setBusy(false);
    }
  }

  return (
    <div className="grid gap-6 lg:grid-cols-[1fr_300px] lg:items-start">
      <div className="flex flex-col gap-6">
        <Card as="section" padding="lg">
          <fieldset>
            <legend className="font-ui-title text-lg font-bold">Elige un estilo</legend>
            <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-3">
              {presetInfo.map((p) => {
                if (!isPreset(p.value)) return null;
                const c = presets[p.value];
                const selected = choice.preset === p.value;
                return (
                  <label
                    key={p.value}
                    className={cx(
                      "flex cursor-pointer flex-col gap-2 rounded-ui-lg border p-2 transition-colors",
                      "has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ui-text",
                      selected ? "border-ui-accent ring-2 ring-ui-accent" : "border-ui-border hover:border-ui-field",
                    )}
                  >
                    <input
                      type="radio"
                      name="preset"
                      checked={selected}
                      onChange={() => {
                        setMsg(null);
                        setChoice({ preset: p.value as PresetName, brand: c.brand });
                      }}
                      className="sr-only"
                    />
                    <span
                      aria-hidden
                      className="flex h-16 flex-col justify-end gap-1.5 rounded-ui border border-ui-border p-2"
                      style={{ background: c.background }}
                    >
                      <span className="h-2 w-3/4 rounded-full" style={{ background: c.text, opacity: 0.85 }} />
                      <span className="h-3 w-full rounded" style={{ background: c.brand }} />
                    </span>
                    <span className="px-1 pb-1">
                      <span className="block font-semibold">{p.label}</span>
                      <span className="block text-sm leading-snug text-ui-muted">{p.hint.split(". ")[1]}</span>
                    </span>
                  </label>
                );
              })}
            </div>
          </fieldset>
        </Card>

        <Card as="section" padding="lg">
          <label htmlFor="onb-brand" className="font-ui-title text-lg font-bold">
            Color de tu marca
          </label>
          <p className="mt-1 text-ui-muted">Se usa en los botones de tu catálogo.</p>
          <div className="mt-4 flex items-center gap-3">
            <input
              id="onb-brand"
              type="color"
              value={choice.brand}
              onChange={(e) => {
                setMsg(null);
                setChoice((c) => ({ ...c, brand: e.target.value.toLowerCase() }));
              }}
              className="h-12 w-20 cursor-pointer rounded-ui border border-ui-field bg-ui-surface p-1"
            />
            <span className="font-mono text-ui-muted">{choice.brand}</span>
          </div>
          {warning && <Notice tone="error" title={warning} className="mt-4" />}
        </Card>
      </div>

      <aside aria-label="Vista previa" className="lg:sticky lg:top-6 lg:col-start-2 lg:row-span-2 lg:row-start-1">
        <p className="mb-3 text-sm font-semibold text-ui-muted">Así lo verán tus clientes</p>
        <MiniPreview
          theme={theme}
          storeName={setup.store.name}
          businessType={setup.store.businessType}
          products={setup.categories.flatMap((c) => c.products).slice(0, 3)}
        />
      </aside>

      <div className="flex flex-col gap-6">

        <p className="text-ui-muted">
          ¿Tienes logo o una foto de tu local?{" "}
          <Link href={`/panel/${slug}/diseno`} className="font-semibold text-ui-text underline">
            Súbelos en Diseño
          </Link>
          .
        </p>

        {msg && (
          <Notice
            tone="error"
            title={msg.text}
            action={
              msg.suggested ? (
                <Button
                  variant="secondary"
                  onClick={() => setChoice((c) => ({ ...c, brand: msg.suggested as string }))}
                >
                  <span aria-hidden className="size-5 rounded-full" style={{ background: msg.suggested }} />
                  Usar este color
                </Button>
              ) : undefined
            }
          />
        )}
        <Button size="lg" onClick={save} loading={busy} disabled={warning !== null} className="sm:self-start">
          {busy ? "Guardando…" : "Usar este estilo"}
        </Button>
      </div>
    </div>
  );
}

function MiniPreview({
  theme,
  storeName,
  businessType,
  products,
}: {
  theme: Theme;
  storeName: string;
  businessType: string;
  products: { id: string; name: string; priceCents: number }[];
}) {
  const ex = productExamples(businessType);
  const list =
    products.length > 0
      ? products
      : [{ id: "ejemplo", name: ex.product, priceCents: Number(ex.price) * 100 }];
  return (
    <div
      style={themeStyle(theme)}
      className={`${themeFontVariables} font-t-body mx-auto w-full max-w-72 overflow-hidden rounded-[24px] border-[6px] border-ui-text bg-t-background text-t-text shadow-ui-float`}
    >
      <div className="px-4 pt-5 pb-3">
        <p className="font-t-title text-xl leading-tight font-bold">{storeName}</p>
        <p className="text-sm text-t-muted">{catalogTitle(businessType)}</p>
      </div>
      <ul className="flex flex-col gap-2 px-3">
        {list.map((p) => (
          <li
            key={p.id}
            className="flex items-center justify-between gap-2 rounded-t border border-t-border bg-t-surface px-3 py-2.5"
          >
            <span className="truncate font-semibold">{p.name}</span>
            <span className="shrink-0 tabular-nums">{formatCOP(p.priceCents)}</span>
          </li>
        ))}
      </ul>
      <div className="p-3 pt-6">
        <span className="flex min-h-11 items-center justify-center rounded-t bg-t-brand font-semibold text-t-on-brand">
          Ver pedido
        </span>
      </div>
    </div>
  );
}

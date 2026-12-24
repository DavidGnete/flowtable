"use client";

import { useState, type FormEvent } from "react";

import { getStore, updateStore } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";
import { bpsToPercentInput, percentToBps } from "@/lib/panel/numbers";
import type { Store } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { Button, Card, Field, inputClass, LoadError, Loading, Notice, PageTitle, Toggle } from "./ui";

export function SettingsScreen({ slug }: { slug: string }) {
  const store = useResource(`store:${slug}`, () => getStore(slug));
  const [saved, setSaved] = useState(false);
  if (store.error && !store.data) return <LoadError message={store.error} onRetry={store.reload} />;
  if (!store.data) return <Loading />;
  return (
    <div className="max-w-2xl">
      <PageTitle>Ajustes</PageTitle>
      {saved && (
        <div className="mb-4">
          <Notice tone="ok">Guardamos tus cambios.</Notice>
        </div>
      )}
      {/* La key reinicia el formulario con lo que devolvió el servidor. */}
      <SettingsForm
        key={JSON.stringify(store.data)}
        slug={slug}
        store={store.data}
        onChange={() => setSaved(false)}
        onSaved={(s) => {
          store.setData(() => s);
          setSaved(true);
        }}
      />
    </div>
  );
}

function SettingsForm({
  slug,
  store,
  onSaved,
  onChange,
}: {
  slug: string;
  store: Store;
  onSaved: (s: Store) => void;
  onChange: () => void;
}) {
  const [name, setName] = useState(store.name);
  const [tips, setTips] = useState(store.acceptsTips);
  const [prep, setPrep] = useState(store.hasPreparation);
  const [tax, setTax] = useState(bpsToPercentInput(store.defaultTaxBps));
  const [msg, setMsg] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const bps = percentToBps(tax);
    if (!name.trim()) return setMsg({ tone: "error", text: "Escribe el nombre del local." });
    if (bps === null) {
      return setMsg({ tone: "error", text: "Escribe el impuesto como un porcentaje entre 0 y 100. Ejemplo: 8." });
    }
    setBusy(true);
    setMsg(null);
    try {
      const saved = await updateStore(slug, {
        name: name.trim(),
        acceptsTips: tips,
        hasPreparation: prep,
        defaultTaxBps: bps,
      });
      notifyStoreChanged();
      onSaved(saved);
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
      setBusy(false);
    }
  }

  return (
    <Card>
        <form onSubmit={submit} onInput={onChange} onClick={onChange} className="flex flex-col gap-6">
          <Field label="Nombre del local">
            <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
          </Field>

          <div className="flex flex-col gap-2">
            <span className="font-semibold">Propina</span>
            <Toggle
              checked={tips}
              onChange={setTips}
              label="Pedir propina"
              onText="Tus clientes pueden dejar propina"
              offText="Sin propina"
            />
            <span className="text-sm text-p-muted">Es voluntaria: el cliente la elige al pedir.</span>
          </div>

          <div className="flex flex-col gap-2">
            <span className="font-semibold">Preparación</span>
            <Toggle
              checked={prep}
              onChange={setPrep}
              label="Los pedidos se preparan"
              onText="Preparo los pedidos (cocina, barra)"
              offText="Entrego de inmediato (sin preparación)"
            />
            <span className="text-sm text-p-muted">
              Con preparación, la caja muestra Nuevos, Preparando y Listos. Sin ella, solo Por entregar.
            </span>
          </div>

          <Field
            label="Impuesto incluido en tus precios (%)"
            hint="Ejemplo: 8 para impuesto al consumo, 19 para IVA, 0 si no aplica. Pregúntale a tu contador."
          >
            <input
              className={`${inputClass} max-w-40`}
              inputMode="decimal"
              value={tax}
              onChange={(e) => setTax(e.target.value)}
            />
          </Field>

          {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}
          <Button type="submit" variant="primary" disabled={busy} className="min-h-12 self-start text-lg">
            {busy ? "Guardando…" : "Guardar cambios"}
          </Button>
        </form>
      </Card>
  );
}

"use client";

import { useState, type FormEvent } from "react";

import { Button, Card, Input, Notice, PageHeader, Switch } from "@/components/ui";
import { getStore, updateStore } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";
import { bpsToPercentInput, percentToBps } from "@/lib/panel/numbers";
import type { Store } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { LoadError, Loading } from "./feedback";
import { PaymentSettings } from "./PaymentSettings";

export function SettingsScreen({ slug }: { slug: string }) {
  const store = useResource(`store:${slug}`, () => getStore(slug));
  const [saved, setSaved] = useState(false);
  if (store.error && !store.data) return <LoadError message={store.error} onRetry={store.reload} />;
  if (!store.data) return <Loading />;
  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-8">
      <PageHeader
        className="pb-0"
        title="Ajustes"
        description="Lo básico de tu local. Puedes cambiarlo cuando quieras."
      />
      {saved && <Notice tone="success" title="Guardamos tus cambios." />}
      {/* La key reinicia el formulario con lo que devolvió el servidor (solo sus campos:
          los cambios de "Cómo te pagan" no borran lo que se esté escribiendo aquí). */}
      <SettingsForm
        key={formKey(store.data)}
        slug={slug}
        store={store.data}
        onChange={() => setSaved(false)}
        onSaved={(s) => {
          store.setData(() => s);
          setSaved(true);
        }}
      />
      <PaymentSettings slug={slug} store={store.data} onStoreChange={(s) => store.setData(() => s)} />
    </div>
  );
}

function formKey(s: Store): string {
  return JSON.stringify([s.name, s.acceptsTips, s.hasPreparation, s.defaultTaxBps]);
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
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const bps = percentToBps(tax);
    if (!name.trim()) return setMsg("Escribe el nombre del local.");
    if (bps === null) return setMsg("Escribe el impuesto como un porcentaje entre 0 y 100. Ejemplo: 8.");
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
      setMsg(errorText(err));
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} onInput={onChange} onClick={onChange} className="flex flex-col gap-6">
      <Card padding="lg" className="flex flex-col gap-8">
        <Input
          label="Nombre del local"
          hint="Así lo ven tus clientes en el catálogo."
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={80}
        />

        <Switch
          label="Pedir propina"
          description="Es voluntaria: el cliente la elige al pedir."
          checked={tips}
          onChange={setTips}
          stateLabels={["Sí", "No"]}
        />

        <Switch
          label="Los pedidos se preparan"
          description={
            prep
              ? "La caja muestra Nuevos, Preparando y Listos (cocina, barra)."
              : "Entregas de inmediato: la caja muestra Por cobrar, Por entregar y Entregados."
          }
          checked={prep}
          onChange={setPrep}
          stateLabels={["Sí", "No"]}
        />

        <Input
          className="[&_.relative]:max-w-40"
          label="Impuesto incluido en tus precios"
          hint="Ejemplo: 8 para impuesto al consumo, 19 para IVA, 0 si no aplica. Pregúntale a tu contador."
          suffix="%"
          inputMode="decimal"
          value={tax}
          onChange={(e) => setTax(e.target.value)}
        />
      </Card>

      {msg && <Notice tone="error" title={msg} />}
      <Button type="submit" size="lg" loading={busy} className="sm:self-start">
        {busy ? "Guardando…" : "Guardar cambios"}
      </Button>
    </form>
  );
}

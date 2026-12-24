"use client";

import { useState, type FormEvent } from "react";

import { Button, Card, Input, Notice, Switch } from "@/components/ui";
import { updateStore } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";
import { businessTypeLabel } from "@/lib/panel/labels";
import { businessCopy } from "@/lib/panel/onboarding";

import type { StepProps } from "./OnboardingGuide";

export function StepBusiness({ slug, setup, update, confirm, next }: StepProps) {
  const { store } = setup;
  const copy = businessCopy(store.businessType);
  const [name, setName] = useState(store.name);
  const [tips, setTips] = useState(store.acceptsTips);
  const [prep, setPrep] = useState(store.hasPreparation);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) return setError("Escribe el nombre de tu local.");
    setBusy(true);
    setError(null);
    try {
      const saved = await updateStore(slug, { name: name.trim(), acceptsTips: tips, hasPreparation: prep });
      update((s) => ({ ...s, store: saved }));
      notifyStoreChanged();
      confirm();
      next();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-6">
      <Card padding="lg" className="flex flex-col gap-8">
        <Input
          label="Nombre del local"
          hint="Así lo verán tus clientes en el catálogo."
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={80}
        />
        <div>
          <p className="font-semibold">Tipo de negocio</p>
          <p className="text-ui-muted">
            {businessTypeLabel(store.businessType)}. Con esto te sugerimos el estilo, la propina y los ejemplos.
          </p>
        </div>
        <Switch
          label={copy.tipsLabel}
          description={copy.tipsHint}
          checked={tips}
          onChange={setTips}
          stateLabels={["Sí", "No"]}
        />
        <Switch
          label={copy.prepLabel}
          description={prep ? copy.prepOn : copy.prepOff}
          checked={prep}
          onChange={setPrep}
          stateLabels={["Sí", "No"]}
        />
      </Card>
      <p className="text-sm text-ui-muted">El impuesto y lo demás lo ajustas cuando quieras en Ajustes.</p>
      {error && <Notice tone="error" title={error} />}
      <Button type="submit" size="lg" loading={busy} className="sm:self-start">
        {busy ? "Guardando…" : "Está bien así, seguir"}
      </Button>
    </form>
  );
}

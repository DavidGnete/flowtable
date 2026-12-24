"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { createStore, listStores } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { businessTypeLabel, businessTypes } from "@/lib/panel/labels";
import type { BusinessType } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { Button, Card, Field, inputClass, LoadError, Loading, Notice, PageTitle } from "./ui";

export function StoresScreen() {
  const router = useRouter();
  const stores = useResource("stores", listStores);
  const [name, setName] = useState("");
  const [type, setType] = useState<BusinessType | "">("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) return setError("Escribe el nombre de tu local.");
    if (!type) return setError("Elige qué tipo de negocio es.");
    setBusy(true);
    setError(null);
    try {
      const { slug } = await createStore(name.trim(), type);
      router.push(`/panel/${slug}`);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <>
      <PageTitle hint="Elige el local que vas a administrar o crea uno nuevo.">Mis locales</PageTitle>

      {stores.loading && <Loading />}
      {stores.error && <LoadError message={stores.error} onRetry={stores.reload} />}
      {stores.data && stores.data.length === 0 && (
        <p className="mb-6 text-p-muted">Aún no tienes locales. Crea el primero abajo.</p>
      )}
      {stores.data && stores.data.length > 0 && (
        <ul className="mb-8 flex flex-col gap-2">
          {stores.data.map((s) => (
            <li key={s.slug}>
              <Link
                href={`/panel/${s.slug}`}
                className="flex min-h-14 items-center justify-between gap-3 rounded-xl border-2 border-p-border bg-p-surface px-4 py-3"
              >
                <span>
                  <span className="block text-lg font-bold">{s.name}</span>
                  <span className="text-sm text-p-muted">{businessTypeLabel(s.businessType)}</span>
                </span>
                <span aria-hidden="true" className="text-2xl">
                  →
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}

      <Card>
        <h2 className="mb-4 text-xl font-bold">Crear un local</h2>
        <form onSubmit={submit} className="flex flex-col gap-4">
          <Field label="Nombre del local" hint="Así lo verán tus clientes. Puedes cambiarlo después.">
            <input
              className={inputClass}
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={80}
              placeholder="Ejemplo: Pizzería Don Luigi"
            />
          </Field>
          <fieldset>
            <legend className="mb-2 font-semibold">¿Qué tipo de negocio es?</legend>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              {businessTypes.map((b) => (
                <label
                  key={b.value}
                  className={`flex min-h-12 cursor-pointer items-center gap-2 rounded-lg border-2 px-3 font-semibold ${
                    type === b.value ? "border-p-action bg-p-background" : "border-p-border"
                  }`}
                >
                  <input
                    type="radio"
                    name="businessType"
                    value={b.value}
                    checked={type === b.value}
                    onChange={() => setType(b.value)}
                    className="size-5"
                  />
                  {b.label}
                </label>
              ))}
            </div>
            <p className="mt-2 text-sm text-p-muted">
              Solo sirve para dejarte todo listo de entrada. Después puedes ajustar cada cosa.
            </p>
          </fieldset>
          {error && <Notice tone="error">{error}</Notice>}
          <Button type="submit" variant="primary" disabled={busy} className="min-h-12 text-lg">
            {busy ? "Creando…" : "Crear local"}
          </Button>
        </form>
      </Card>
    </>
  );
}

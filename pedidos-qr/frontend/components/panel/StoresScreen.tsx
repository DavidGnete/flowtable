"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import {
  Button,
  buttonClasses,
  Card,
  ChoiceGroup,
  EmptyState,
  Input,
  Notice,
  PageHeader,
} from "@/components/ui";
import { createStore, listStores } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { businessTypeLabel, businessTypes } from "@/lib/panel/labels";
import type { BusinessType } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { LoadError, Loading } from "./feedback";
import { ChevronRightIcon, StoreIcon } from "./icons";

const NAME_ID = "nuevo-local-nombre";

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
      // Un local nuevo empieza por la guía paso a paso.
      router.push(`/panel/${slug}/empezar`);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  const hasStores = Boolean(stores.data && stores.data.length > 0);

  return (
    <div className="flex flex-col gap-10">
      <PageHeader
        className="pb-0"
        title="Mis locales"
        description="Elige el local que vas a administrar o crea uno nuevo."
        actions={
          hasStores && (
            <a href="#crear-local" className={buttonClasses({ variant: "secondary" })}>
              Crear otro local
            </a>
          )
        }
      />

      {stores.loading && !stores.data && <Loading />}
      {stores.error && !stores.data && <LoadError message={stores.error} onRetry={stores.reload} />}
      {stores.data && stores.data.length === 0 && (
        <EmptyState
          icon={<StoreIcon />}
          title="Aún no tienes locales"
          description="Crea el primero. En pocos minutos tendrás tu catálogo y tus QR listos."
          action={
            <Button onClick={() => document.getElementById(NAME_ID)?.focus()}>Crear mi primer local</Button>
          }
        />
      )}
      {hasStores && (
        <ul className="grid gap-3 sm:grid-cols-2">
          {stores.data?.map((s) => (
            <li key={s.slug}>
              <Link
                href={`/panel/${s.slug}`}
                className="group flex min-h-18 items-center justify-between gap-4 rounded-ui-lg border border-ui-border bg-ui-surface px-5 py-4 shadow-ui transition-colors hover:border-ui-field"
              >
                <span className="min-w-0">
                  <span className="block truncate font-ui-title text-lg font-bold">{s.name}</span>
                  <span className="text-sm text-ui-muted">{businessTypeLabel(s.businessType)}</span>
                </span>
                <ChevronRightIcon className="shrink-0 text-ui-muted transition-transform group-hover:translate-x-0.5" />
              </Link>
            </li>
          ))}
        </ul>
      )}

      <Card as="section" padding="lg" aria-labelledby="crear-local">
        <h2 id="crear-local" className="scroll-mt-8 font-ui-title text-xl font-bold">
          {hasStores ? "Crear otro local" : "Crear un local"}
        </h2>
        <form onSubmit={submit} className="mt-6 flex flex-col gap-6">
          <Input
            id={NAME_ID}
            label="Nombre del local"
            hint="Así lo verán tus clientes. Puedes cambiarlo después."
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={80}
            placeholder="Ejemplo: Pizzería Don Luigi"
          />
          <ChoiceGroup<BusinessType | "">
            legend="¿Qué tipo de negocio es?"
            hint="Solo sirve para dejarte todo listo de entrada. Después puedes ajustar cada cosa."
            name="businessType"
            grid
            options={businessTypes}
            value={type}
            onChange={setType}
          />
          {error && <Notice tone="error" title={error} />}
          <Button type="submit" size="lg" loading={busy} className="sm:self-start">
            {busy ? "Creando tu local…" : "Crear local"}
          </Button>
        </form>
      </Card>
    </div>
  );
}

"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";

import { Badge, Button, buttonClasses, Card, ChoiceGroup, Input, Notice } from "@/components/ui";
import { createPoint } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import {
  parseTableCount,
  placePoints,
  suggestedPlace,
  tablesToCreate,
  type PlaceChoice,
} from "@/lib/panel/onboarding";
import type { Point } from "@/lib/panel/types";

import { PrinterIcon } from "../icons";
import type { StepProps } from "./OnboardingGuide";

const choices: { value: PlaceChoice; label: string; hint: string }[] = [
  { value: "tables", label: "En las mesas", hint: "Les llevas el pedido" },
  { value: "bar", label: "En la barra", hint: "Lo recogen ahí" },
  { value: "counter", label: "En el mostrador", hint: "Lo recogen ahí" },
  { value: "single", label: "Un solo QR para todo", hint: "Recogen en la caja" },
];

type Msg = { tone: "success" | "error"; text: string } | null;

export function StepPoints({ slug, setup, update, confirm, done }: StepProps) {
  const [place, setPlace] = useState<PlaceChoice>(suggestedPlace(setup.store.businessType));
  const [count, setCount] = useState("5");
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  const active = setup.points.filter((p) => p.isActive);
  const labels = setup.points.map((p) => p.label);
  const storefront = active.find((p) => p.kind === "storefront");

  function add(ps: Point[]) {
    update((s) => ({ ...s, points: [...s.points, ...ps] }));
  }

  async function run(fn: () => Promise<string>) {
    setBusy(true);
    setMsg(null);
    try {
      setMsg({ tone: "success", text: await fn() });
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(false);
    }
  }

  function createTables(e: FormEvent) {
    e.preventDefault();
    const n = parseTableCount(count);
    if (n === null) return setMsg({ tone: "error", text: "Escribe cuántas mesas tienes, de 1 a 100." });
    const range = tablesToCreate(labels, n);
    if (!range) return setMsg({ tone: "success", text: `Ya tienes tus ${n} mesas. Ahora imprime sus QR.` });
    void run(async () => {
      const created = await createPoint(slug, {
        prefix: "Mesa",
        from: range.from,
        to: range.to,
        kind: "table",
        fulfillment: "serve",
      });
      add(created);
      return created.length === 1 ? "Creamos 1 QR de mesa." : `Creamos ${created.length} QR, uno por mesa.`;
    });
  }

  function createSingle(which: "bar" | "counter") {
    const { label, kind } = placePoints[which];
    if (labels.some((l) => l.toLowerCase() === label.toLowerCase())) {
      return setMsg({ tone: "success", text: `Ya tienes el QR de “${label}”. Ahora imprímelo.` });
    }
    void run(async () => {
      add(await createPoint(slug, { label, kind, fulfillment: "pickup" }));
      return `Creamos el QR de “${label}”.`;
    });
  }

  const printHref =
    place === "single" && storefront && active.length === 1
      ? `/panel/${slug}/qr/imprimir?id=${storefront.id}`
      : `/panel/${slug}/qr/imprimir`;

  return (
    <div className="flex flex-col gap-6">
      <Card as="section" padding="lg" className="flex flex-col gap-6">
        <ChoiceGroup<PlaceChoice>
          legend="¿Dónde piden tus clientes?"
          hint="Cada QR le dice a la caja de dónde viene el pedido."
          name="place"
          grid
          options={choices}
          value={place}
          onChange={(v) => {
            setPlace(v);
            setMsg(null);
          }}
        />

        {place === "tables" && (
          <form onSubmit={createTables} className="flex flex-col gap-4 sm:flex-row sm:items-end">
            <Input
              className="sm:max-w-48"
              label="¿Cuántas mesas tienes?"
              inputMode="numeric"
              value={count}
              onChange={(e) => setCount(e.target.value)}
            />
            <Button type="submit" loading={busy}>
              {busy ? "Creando…" : `Crear Mesa 1 a Mesa ${parseTableCount(count) ?? "…"}`}
            </Button>
          </form>
        )}

        {(place === "bar" || place === "counter") && (
          <div className="flex flex-col gap-3">
            <p className="text-ui-muted">
              Pones un QR en {place === "bar" ? "la barra" : "el mostrador"}; tu cliente pide desde ahí y
              recoge cuando esté listo.
            </p>
            <Button className="sm:self-start" loading={busy} onClick={() => createSingle(place)}>
              {busy ? "Creando…" : `Crear el QR de “${placePoints[place].label}”`}
            </Button>
          </div>
        )}

        {place === "single" && (
          <div className="flex flex-col gap-3">
            <p className="text-ui-muted">
              Ya tienes un QR llamado “{storefront?.label ?? "Local"}” para todo el local. Tu cliente pide
              desde donde esté y recoge en la caja.
            </p>
            <Button
              className="sm:self-start"
              variant={done ? "secondary" : "primary"}
              onClick={() => {
                confirm();
                setMsg({ tone: "success", text: "Listo, usarás un solo QR. Ahora imprímelo." });
              }}
            >
              Usar un solo QR
            </Button>
          </div>
        )}

        {msg && <Notice tone={msg.tone} title={msg.text} />}
      </Card>

      <Card as="section" padding="lg" aria-labelledby="imprimir" className="flex flex-col gap-4">
        <div>
          <h2 id="imprimir" className="font-ui-title text-lg font-bold">
            Imprime tus QR
          </h2>
          <p className="mt-1 text-ui-muted">Pégalos a la vista: en cada mesa, en la barra o en la entrada.</p>
        </div>
        {active.length > 0 && (
          <ul className="flex flex-wrap gap-2" aria-label="Tus QR">
            {active.map((p) => (
              <li key={p.id}>
                <Badge tone="neutral">{p.label}</Badge>
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-wrap items-center gap-3">
          <Link
            href={printHref}
            target="_blank"
            className={buttonClasses({ variant: done ? "primary" : "secondary" })}
          >
            <PrinterIcon />
            Imprimir mis QR
          </Link>
          <Link
            href={`/panel/${slug}/qr`}
            className="font-semibold text-ui-muted underline hover:text-ui-text"
          >
            Más opciones en Puntos QR
          </Link>
        </div>
      </Card>
    </div>
  );
}

"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";

import { createPoint, listPoints, regeneratePoint, updatePoint } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { fulfillmentLabel, pointKindLabel, pointKinds } from "@/lib/panel/labels";
import type { Fulfillment, Point, PointKind } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { Button, Card, Field, inputClass, LoadError, Loading, Notice, PageTitle, Toggle } from "./ui";
import { qrKey, useQRImages } from "./use-qr-images";

function fileName(label: string): string {
  const base = label
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
  return `qr-${base || "punto"}.png`;
}

export function PointsScreen({ slug }: { slug: string }) {
  const points = useResource(`points:${slug}`, () => listPoints(slug));
  const [msg, setMsg] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const list = points.data ?? [];
  const images = useQRImages(slug, list);

  function replace(p: Point) {
    points.setData((prev) => prev?.map((x) => (x.id === p.id ? p : x)));
  }
  function add(ps: Point[]) {
    points.setData((prev) => [...(prev ?? []), ...ps]);
  }

  async function regenerate(p: Point) {
    const ok = window.confirm(
      `¿Crear un QR nuevo para "${p.label}"? El QR que ya imprimiste dejará de funcionar y tendrás que imprimir el nuevo.`,
    );
    if (!ok) return;
    setMsg(null);
    try {
      replace(await regeneratePoint(slug, p.id));
      setMsg({ tone: "ok", text: `Listo. Imprime el QR nuevo de "${p.label}".` });
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    }
  }

  async function setActive(p: Point, isActive: boolean) {
    setMsg(null);
    try {
      replace(await updatePoint(slug, p.id, { isActive }));
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    }
  }

  async function rename(p: Point) {
    const label = window.prompt("Nuevo nombre del punto", p.label)?.trim();
    if (!label || label === p.label) return;
    setMsg(null);
    try {
      replace(await updatePoint(slug, p.id, { label }));
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageTitle hint="Cada QR abre tu catálogo y le dice a la caja de dónde viene el pedido.">
        Puntos QR
      </PageTitle>

      <div className="grid gap-4 md:grid-cols-2">
        <RangeForm slug={slug} onCreated={add} />
        <SingleForm slug={slug} onCreated={add} />
      </div>

      {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-bold">Tus QR</h2>
        {list.some((p) => p.isActive) && (
          <Link
            href={`/panel/${slug}/qr/imprimir`}
            className="inline-flex min-h-12 items-center rounded-lg bg-p-action px-5 text-lg font-semibold text-p-on-action"
          >
            Imprimir todos los QR
          </Link>
        )}
      </div>

      {points.loading && !points.data && <Loading />}
      {points.error && !points.data && <LoadError message={points.error} onRetry={points.reload} />}

      <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {list.map((p) => {
          const img = images[qrKey(p)];
          return (
            <li key={p.id} className={`rounded-xl border-2 border-p-border bg-p-surface p-4 ${p.isActive ? "" : "opacity-70"}`}>
              <div className="flex items-start justify-between gap-2">
                <div>
                  <p className="text-xl font-bold">{p.label}</p>
                  <p className="text-sm text-p-muted">
                    {pointKindLabel(p.kind)} · {fulfillmentLabel(p.fulfillment)}
                  </p>
                </div>
              </div>
              <div className="my-3 flex justify-center">
                {img ? (
                  // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
                  <img src={img} alt={`Código QR de ${p.label}`} width={180} height={180} className="size-44" />
                ) : (
                  <div className="flex size-44 items-center justify-center bg-p-background text-sm text-p-muted">
                    Cargando QR…
                  </div>
                )}
              </div>
              <div className="flex flex-col gap-2">
                <Toggle
                  checked={p.isActive}
                  onChange={(v) => void setActive(p, v)}
                  label={`${p.label} activo`}
                  onText="Activo"
                  offText="Apagado: no recibe pedidos"
                />
                <div className="flex flex-wrap gap-2">
                  {img && (
                    <a
                      href={img}
                      download={fileName(p.label)}
                      className="inline-flex min-h-11 items-center rounded-lg border-2 border-p-border px-3 font-semibold"
                    >
                      Descargar
                    </a>
                  )}
                  <Link
                    href={`/panel/${slug}/qr/imprimir?id=${p.id}`}
                    className="inline-flex min-h-11 items-center rounded-lg border-2 border-p-border px-3 font-semibold"
                  >
                    Imprimir
                  </Link>
                  <a
                    href={p.url}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex min-h-11 items-center rounded-lg border-2 border-p-border px-3 font-semibold"
                  >
                    Probar
                  </a>
                </div>
                <details>
                  <summary className="min-h-11 cursor-pointer content-center text-p-muted">Más opciones</summary>
                  <div className="mt-2 flex flex-wrap gap-2">
                    <Button onClick={() => void rename(p)}>Cambiar nombre</Button>
                    <Button variant="danger" onClick={() => void regenerate(p)}>
                      Crear QR nuevo
                    </Button>
                  </div>
                </details>
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function RangeForm({ slug, onCreated }: { slug: string; onCreated: (ps: Point[]) => void }) {
  const [prefix, setPrefix] = useState("Mesa");
  const [from, setFrom] = useState("1");
  const [to, setTo] = useState("10");
  const [msg, setMsg] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const a = Number(from);
    const b = Number(to);
    if (!prefix.trim()) return setMsg({ tone: "error", text: "Escribe cómo se llaman. Ejemplo: Mesa." });
    if (!Number.isInteger(a) || !Number.isInteger(b) || a < 1 || b < a || b - a >= 100) {
      return setMsg({ tone: "error", text: "Revisa los números: del 1 en adelante, hasta 100 de una vez." });
    }
    setBusy(true);
    setMsg(null);
    try {
      const created = await createPoint(slug, {
        prefix: prefix.trim(),
        from: a,
        to: b,
        kind: "table",
        fulfillment: "serve",
      });
      onCreated(created);
      setMsg({ tone: "ok", text: `Creamos ${created.length} QR.` });
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <h2 className="mb-1 text-lg font-bold">Crear varias mesas</h2>
      <p className="mb-3 text-sm text-p-muted">
        Ejemplo: Mesa 1 a Mesa 10. Al cliente le llevan el pedido a su mesa.
      </p>
      <form onSubmit={submit} className="flex flex-col gap-3">
        <Field label="Nombre">
          <input className={inputClass} value={prefix} onChange={(e) => setPrefix(e.target.value)} maxLength={30} />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Desde">
            <input className={inputClass} inputMode="numeric" value={from} onChange={(e) => setFrom(e.target.value)} />
          </Field>
          <Field label="Hasta">
            <input className={inputClass} inputMode="numeric" value={to} onChange={(e) => setTo(e.target.value)} />
          </Field>
        </div>
        {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}
        <Button type="submit" variant="primary" disabled={busy}>
          {busy ? "Creando…" : `Crear ${prefix.trim() || "Mesa"} ${from} a ${prefix.trim() || "Mesa"} ${to}`}
        </Button>
      </form>
    </Card>
  );
}

function SingleForm({ slug, onCreated }: { slug: string; onCreated: (ps: Point[]) => void }) {
  const [label, setLabel] = useState("");
  const [kind, setKind] = useState<PointKind>("bar");
  const [fulfillment, setFulfillment] = useState<Fulfillment>("pickup");
  const [msg, setMsg] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!label.trim()) return setMsg({ tone: "error", text: "Escribe el nombre del punto. Ejemplo: Barra." });
    setBusy(true);
    setMsg(null);
    try {
      const created = await createPoint(slug, { label: label.trim(), kind, fulfillment });
      onCreated(created);
      setMsg({ tone: "ok", text: `Creamos el QR de "${label.trim()}".` });
      setLabel("");
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <h2 className="mb-1 text-lg font-bold">Crear un QR suelto</h2>
      <p className="mb-3 text-sm text-p-muted">Para la barra, el mostrador o la entrada del local.</p>
      <form onSubmit={submit} className="flex flex-col gap-3">
        <Field label="Nombre">
          <input
            className={inputClass}
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            maxLength={40}
            placeholder="Ejemplo: Barra"
          />
        </Field>
        <Field label="¿Dónde va?">
          <select
            className={inputClass}
            value={kind}
            onChange={(e) => {
              const k = pointKinds.find((x) => x.value === e.target.value);
              if (k) {
                setKind(k.value);
                setFulfillment(k.fulfillment);
              }
            }}
          >
            {pointKinds.map((k) => (
              <option key={k.value} value={k.value}>
                {k.label}
              </option>
            ))}
          </select>
        </Field>
        <fieldset>
          <legend className="mb-1 font-semibold">¿Cómo recibe el cliente su pedido?</legend>
          {(["pickup", "serve"] as const).map((f) => (
            <label key={f} className="flex min-h-11 cursor-pointer items-center gap-2">
              <input
                type="radio"
                name="fulfillment"
                checked={fulfillment === f}
                onChange={() => setFulfillment(f)}
                className="size-5"
              />
              {f === "pickup" ? "Lo recoge en ese punto" : "Se lo llevan"}
            </label>
          ))}
        </fieldset>
        {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}
        <Button type="submit" variant="primary" disabled={busy}>
          {busy ? "Creando…" : "Crear QR"}
        </Button>
      </form>
    </Card>
  );
}

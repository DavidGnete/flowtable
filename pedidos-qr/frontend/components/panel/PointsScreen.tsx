"use client";

import Link from "next/link";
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
  Select,
} from "@/components/ui";
import { RowSwitch } from "@/components/ui/RowSwitch";
import { createPoint, listPoints, regeneratePoint, updatePoint } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { fulfillmentLabel, pointKindLabel, pointKinds } from "@/lib/panel/labels";
import type { Fulfillment, Point, PointKind } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { ConfirmDialog, RenameDialog, type ConfirmRequest, type RenameRequest } from "./dialogs";
import { LoadError, Loading } from "./feedback";
import { DownloadIcon, ExternalIcon, PrinterIcon, QrIcon } from "./icons";
import { qrKey, useQRImages } from "./use-qr-images";

type Msg = { tone: "success" | "error"; text: string } | null;

function fileName(label: string): string {
  const base = label
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
  return `qr-${base || "punto"}.png`;
}

// Íconos arriba del texto: los tres botones caben en tarjetas angostas sin salirse.
const smallButton = buttonClasses({
  variant: "secondary",
  className: "min-w-0 flex-col gap-1! px-1! py-2 text-sm",
});

export function PointsScreen({ slug }: { slug: string }) {
  const points = useResource(`points:${slug}`, () => listPoints(slug));
  const [msg, setMsg] = useState<Msg>(null);
  const [confirm, setConfirm] = useState<ConfirmRequest | null>(null);
  const [renaming, setRenaming] = useState<RenameRequest | null>(null);
  const list = points.data ?? [];
  const images = useQRImages(slug, list);

  function replace(p: Point) {
    points.setData((prev) => prev?.map((x) => (x.id === p.id ? p : x)));
  }
  function add(ps: Point[]) {
    points.setData((prev) => [...(prev ?? []), ...ps]);
  }

  function regenerate(p: Point) {
    setConfirm({
      title: `¿Crear un QR nuevo para “${p.label}”?`,
      description: "El QR que ya imprimiste dejará de funcionar y tendrás que imprimir el nuevo.",
      confirmLabel: "Crear QR nuevo",
      onConfirm: () =>
        void (async () => {
          setMsg(null);
          try {
            replace(await regeneratePoint(slug, p.id));
            setMsg({ tone: "success", text: `Listo. Imprime el QR nuevo de “${p.label}”.` });
          } catch (err) {
            setMsg({ tone: "error", text: errorText(err) });
          }
        })(),
    });
  }

  async function setActive(p: Point, isActive: boolean) {
    setMsg(null);
    try {
      replace(await updatePoint(slug, p.id, { isActive }));
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    }
  }

  function rename(p: Point) {
    setRenaming({
      title: "Cambiar nombre del punto",
      label: "Nombre del punto",
      value: p.label,
      maxLength: 40,
      onSave: (label) =>
        void (async () => {
          setMsg(null);
          try {
            replace(await updatePoint(slug, p.id, { label }));
          } catch (err) {
            setMsg({ tone: "error", text: errorText(err) });
          }
        })(),
    });
  }

  return (
    <div className="flex flex-col gap-10">
      <PageHeader
        className="pb-0"
        title="Puntos QR"
        description="Cada QR abre tu catálogo y le dice a la caja de dónde viene el pedido."
        actions={
          list.some((p) => p.isActive) ? (
            <Link href={`/panel/${slug}/qr/imprimir`} className={buttonClasses({ size: "lg" })}>
              <PrinterIcon />
              Imprimir todos los QR
            </Link>
          ) : undefined
        }
      />

      <div className="grid gap-6 md:grid-cols-2">
        <RangeForm slug={slug} onCreated={add} />
        <SingleForm slug={slug} onCreated={add} />
      </div>

      <section aria-labelledby="tus-qr" className="flex flex-col gap-4">
        <h2 id="tus-qr" className="font-ui-title text-xl font-bold">
          Tus QR {points.data && <span className="font-normal text-ui-muted">({list.length})</span>}
        </h2>

        {msg && <Notice tone={msg.tone} title={msg.text} />}
        {points.loading && !points.data && <Loading />}
        {points.error && !points.data && <LoadError message={points.error} onRetry={points.reload} />}
        {points.data && list.length === 0 && (
          <EmptyState
            icon={<QrIcon />}
            title="Aún no tienes QR"
            description="Crea tus mesas o un QR suelto arriba. Luego imprímelos y ponlos a la vista."
          />
        )}

        <ul className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          {list.map((p) => {
            const img = images[qrKey(p)];
            return (
              <Card as="li" key={p.id} padding="none" className="flex flex-col">
                <div className="flex items-start justify-between gap-3 px-5 pt-5">
                  <div className="min-w-0">
                    <p className="truncate font-ui-title text-xl font-bold">{p.label}</p>
                    <p className="text-sm text-ui-muted">
                      {pointKindLabel(p.kind)} · {fulfillmentLabel(p.fulfillment)}
                    </p>
                  </div>
                </div>
                <div className="mx-5 my-4 grid place-items-center rounded-ui-lg bg-ui-subtle py-5">
                  {img ? (
                    // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
                    <img
                      src={img}
                      alt={`Código QR de ${p.label}`}
                      width={160}
                      height={160}
                      className={
                        p.isActive
                          ? "size-40 rounded-ui bg-white p-2"
                          : "size-40 rounded-ui bg-white p-2 opacity-40"
                      }
                    />
                  ) : (
                    <div className="grid size-40 place-items-center text-sm text-ui-muted">Cargando QR…</div>
                  )}
                </div>
                <div className="flex flex-col gap-3 px-5 pb-5">
                  <RowSwitch
                    label={`${p.label} activo`}
                    checked={p.isActive}
                    onChange={(v) => void setActive(p, v)}
                    stateLabels={["Activo: recibe pedidos", "Apagado: no recibe pedidos"]}
                  />
                  <div className="grid grid-cols-3 gap-2">
                    {img && (
                      <a href={img} download={fileName(p.label)} className={smallButton}>
                        <DownloadIcon width={16} height={16} />
                        Descargar
                      </a>
                    )}
                    <Link href={`/panel/${slug}/qr/imprimir?id=${p.id}`} className={smallButton}>
                      <PrinterIcon width={16} height={16} />
                      Imprimir
                    </Link>
                    <a href={p.url} target="_blank" rel="noreferrer" className={smallButton}>
                      <ExternalIcon width={16} height={16} />
                      Probar
                    </a>
                  </div>
                  <div className="flex flex-wrap justify-between gap-1 border-t border-ui-border pt-2">
                    <Button variant="ghost" className="-ml-2 text-sm text-ui-muted" onClick={() => rename(p)}>
                      Cambiar nombre
                    </Button>
                    <Button
                      variant="ghost"
                      className="-mr-2 text-sm text-ui-muted"
                      onClick={() => regenerate(p)}
                    >
                      Crear QR nuevo
                    </Button>
                  </div>
                </div>
              </Card>
            );
          })}
        </ul>
      </section>

      <ConfirmDialog request={confirm} onClose={() => setConfirm(null)} />
      <RenameDialog request={renaming} onClose={() => setRenaming(null)} />
    </div>
  );
}

function RangeForm({ slug, onCreated }: { slug: string; onCreated: (ps: Point[]) => void }) {
  const [prefix, setPrefix] = useState("Mesa");
  const [from, setFrom] = useState("1");
  const [to, setTo] = useState("10");
  const [msg, setMsg] = useState<Msg>(null);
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
      setMsg({ tone: "success", text: `Creamos ${created.length} QR.` });
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(false);
    }
  }

  const name = prefix.trim() || "Mesa";

  return (
    <Card as="section" padding="lg" aria-labelledby="crear-mesas">
      <h2 id="crear-mesas" className="font-ui-title text-lg font-bold">
        Crear varias mesas
      </h2>
      <p className="mt-1 text-ui-muted">
        Ejemplo: Mesa 1 a Mesa 10. Al cliente le llevan el pedido a su mesa.
      </p>
      <form onSubmit={submit} className="mt-5 flex flex-col gap-5">
        <Input label="Nombre" value={prefix} onChange={(e) => setPrefix(e.target.value)} maxLength={30} />
        <div className="grid grid-cols-2 gap-4">
          <Input label="Desde" inputMode="numeric" value={from} onChange={(e) => setFrom(e.target.value)} />
          <Input label="Hasta" inputMode="numeric" value={to} onChange={(e) => setTo(e.target.value)} />
        </div>
        {msg && <Notice tone={msg.tone} title={msg.text} />}
        <Button type="submit" variant="secondary" loading={busy}>
          {busy ? "Creando…" : `Crear ${name} ${from} a ${name} ${to}`}
        </Button>
      </form>
    </Card>
  );
}

function SingleForm({ slug, onCreated }: { slug: string; onCreated: (ps: Point[]) => void }) {
  const [label, setLabel] = useState("");
  const [kind, setKind] = useState<PointKind>("bar");
  const [fulfillment, setFulfillment] = useState<Fulfillment>("pickup");
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!label.trim()) return setMsg({ tone: "error", text: "Escribe el nombre del punto. Ejemplo: Barra." });
    setBusy(true);
    setMsg(null);
    try {
      const created = await createPoint(slug, { label: label.trim(), kind, fulfillment });
      onCreated(created);
      setMsg({ tone: "success", text: `Creamos el QR de "${label.trim()}".` });
      setLabel("");
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card as="section" padding="lg" aria-labelledby="crear-suelto">
      <h2 id="crear-suelto" className="font-ui-title text-lg font-bold">
        Crear un QR suelto
      </h2>
      <p className="mt-1 text-ui-muted">Para la barra, el mostrador o la entrada del local.</p>
      <form onSubmit={submit} className="mt-5 flex flex-col gap-5">
        <Input
          label="Nombre"
          value={label}
          onChange={(e) => setLabel(e.target.value)}
          maxLength={40}
          placeholder="Ejemplo: Barra"
        />
        <Select
          label="¿Dónde va?"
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
        </Select>
        <ChoiceGroup<Fulfillment>
          legend="¿Cómo recibe el cliente su pedido?"
          name="fulfillment"
          options={[
            { value: "pickup", label: "Lo recoge en ese punto" },
            { value: "serve", label: "Se lo llevan" },
          ]}
          value={fulfillment}
          onChange={setFulfillment}
        />
        {msg && <Notice tone={msg.tone} title={msg.text} />}
        <Button type="submit" variant="secondary" loading={busy}>
          {busy ? "Creando…" : "Crear QR"}
        </Button>
      </form>
    </Card>
  );
}

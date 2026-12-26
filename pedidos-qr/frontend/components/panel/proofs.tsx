"use client";

import { useEffect, useState, type ReactNode } from "react";

import { Badge, Dialog, Notice } from "@/components/ui";
import { formatCOP } from "@/lib/money";
import { getProofImage } from "@/lib/panel/api";
import { duplicateWarning, normalizeProof } from "@/lib/panel/board";
import type { BoardOrder, Proof } from "@/lib/panel/types";

import { PhotoIcon } from "./icons";

type ProofUrls = Record<string, string | "error">;

/**
 * URLs locales (blob:) de las capturas de pago de un pedido. Se piden con
 * fetch porque la API exige X-Store-Slug, que un <img src> no puede mandar.
 * Se liberan al desmontar o cuando cambian las capturas.
 */
export function useProofImages(slug: string, orderId: string, proofs: Proof[]): ProofUrls {
  const [urls, setUrls] = useState<ProofUrls>({});
  const wanted = proofs.map((p) => p.id).join(",");

  useEffect(() => {
    let alive = true;
    const created: string[] = [];
    const ids = wanted ? wanted.split(",") : [];
    Promise.all(
      ids.map(async (pid) => {
        try {
          const blob = await getProofImage(slug, orderId, pid);
          if (!alive) return [pid, "error"] as const;
          const url = URL.createObjectURL(blob);
          created.push(url);
          return [pid, url] as const;
        } catch {
          return [pid, "error"] as const;
        }
      }),
    ).then((pairs) => {
      if (alive) setUrls(Object.fromEntries(pairs));
    });
    return () => {
      alive = false;
      created.forEach((u) => URL.revokeObjectURL(u));
    };
  }, [slug, orderId, wanted]);

  return urls;
}

const proofStatus: Record<Proof["status"], { label: string; tone: "neutral" | "ready" | "alert" }> = {
  pending: { label: "Por revisar", tone: "neutral" },
  accepted: { label: "Aceptada", tone: "ready" },
  rejected: { label: "No llegó", tone: "alert" },
};

function timeOf(iso: string): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  return new Intl.DateTimeFormat("es-CO", { hour: "numeric", minute: "2-digit" }).format(t);
}

/** Miniatura de la captura más nueva; al tocarla abre la vista grande. */
export function ProofThumb({
  url,
  count,
  onOpen,
}: {
  url: string | "error" | undefined;
  count: number;
  onOpen: () => void;
}) {
  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onOpen();
      }}
      className="flex min-h-11 w-full items-center gap-3 rounded-ui border border-ui-border bg-ui-subtle p-2 text-left hover:bg-ui-border/40 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text"
    >
      <span className="grid size-16 shrink-0 place-items-center overflow-hidden rounded-ui bg-ui-surface text-ui-muted">
        {url && url !== "error" ? (
          // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
          <img src={url} alt="" className="size-full object-cover" />
        ) : (
          <PhotoIcon width={24} height={24} />
        )}
      </span>
      <span className="min-w-0">
        <span className="block font-semibold">
          {count === 1 ? "Ver la captura del pago" : `Ver las ${count} capturas del pago`}
        </span>
        <span className="block text-sm text-ui-muted">
          {url === "error" ? "No pudimos cargarla. Recarga la página." : "Compárala con tu app del banco."}
        </span>
      </span>
    </button>
  );
}

/** Vista grande de las capturas, con lo que hay que buscar en la app del banco. */
export function ProofDialog({
  open,
  onClose,
  order,
  urls,
  footer,
}: {
  open: boolean;
  onClose: () => void;
  order: BoardOrder;
  urls: ProofUrls;
  footer?: ReactNode;
}) {
  const dup = duplicateWarning(order.proofs);
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={`Busca ${formatCOP(order.totalCents)} · Pedido ${order.number}`}
      description="Abre la app de tu banco y confirma que el dinero llegó. La captura sola no prueba el pago."
      footer={footer}
    >
      <div className="flex flex-col gap-5">
        {dup?.kind === "exact" && (
          <Notice tone="error" title={dup.text}>
            Puede ser una captura repetida. Revisa bien tu app del banco.
          </Notice>
        )}
        {dup?.kind === "similar" && <Notice tone="info" title={dup.text} />}
        {order.proofs.map((raw, i) => {
          const p = normalizeProof(raw);
          const url = urls[p.id];
          const st = proofStatus[p.status];
          return (
            <figure key={p.id} className="flex flex-col gap-2">
              <figcaption className="flex flex-wrap items-center gap-2 text-sm text-ui-muted">
                <span className="font-semibold text-ui-text">
                  {order.proofs.length > 1 ? `Captura ${order.proofs.length - i}` : "Captura"}
                </span>
                {timeOf(p.createdAt) && <span className="tabular-nums">· {timeOf(p.createdAt)}</span>}
                <Badge tone={st.tone}>{st.label}</Badge>
                {p.duplicateKind === "exact" && (
                  <Badge tone="alert">Igual a la del Pedido {p.duplicateOfNumber}</Badge>
                )}
                {p.duplicateKind === "similar" && (
                  <Badge tone="neutral">Parecida a la del Pedido {p.duplicateOfNumber}</Badge>
                )}
              </figcaption>
              <div className="grid min-h-40 place-items-center overflow-hidden rounded-ui-lg border border-ui-border bg-ui-subtle">
                {url && url !== "error" ? (
                  // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
                  <img
                    src={url}
                    alt={`Captura del pago del pedido ${order.number}`}
                    className="max-h-[65dvh] w-full object-contain"
                  />
                ) : (
                  <p className="p-6 text-center text-ui-muted">
                    {url === "error" ? "No pudimos cargar esta captura." : "Cargando captura…"}
                  </p>
                )}
              </div>
            </figure>
          );
        })}
      </div>
    </Dialog>
  );
}

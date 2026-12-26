"use client";

import Image from "next/image";
import { useEffect, useId, useState } from "react";

import { Button, buttonClasses, Dialog, Notice } from "@/components/ui";
import { claimPayment } from "@/lib/orders/api";
import { describeClaimProblem } from "@/lib/orders/errors";
import { proofFileProblem } from "@/lib/orders/payment";
import type { Tracking } from "@/lib/orders/types";

type Props = {
  open: boolean;
  /** first: primer "Ya pagué" (se puede enviar sin captura). more: "Subir otra captura". */
  mode: "first" | "more";
  trackingToken: string;
  onClose: () => void;
  /** El servidor aceptó: seguimiento actualizado. */
  onDone: (t: Tracking) => void;
  /** El pedido cambió mientras tanto: volver a pedir el seguimiento. */
  onStale: () => void;
};

/** Hoja "Ya pagué": captura opcional (solo imágenes, hasta 5 MB) y envío. */
export function ClaimDialog({ open, mode, trackingToken, onClose, onDone, onStale }: Props) {
  const inputId = useId();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<string | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [sending, setSending] = useState<"file" | "none" | null>(null);

  // La vista previa es un blob: se libera al cambiar de foto o al cerrar.
  useEffect(() => {
    if (!preview) return;
    return () => URL.revokeObjectURL(preview);
  }, [preview]);

  function reset() {
    setFile(null);
    setPreview(null);
    setProblem(null);
    setSending(null);
  }

  function close() {
    if (sending) return;
    reset();
    onClose();
  }

  function pick(f: File | undefined) {
    if (!f) return;
    const p = proofFileProblem(f);
    if (p) {
      setProblem(p);
      return;
    }
    setProblem(null);
    setFile(f);
    setPreview(URL.createObjectURL(f));
  }

  async function send(withFile: boolean) {
    if (sending) return;
    if (withFile && !file) return;
    setSending(withFile ? "file" : "none");
    setProblem(null);
    const r = await claimPayment(trackingToken, withFile ? file : null);
    if (r.kind === "ok") {
      reset();
      onDone(r.value);
      return;
    }
    setSending(null);
    const p = describeClaimProblem(r);
    setProblem(p.message);
    if (p.refresh) onStale();
  }

  const first = mode === "first";

  return (
    <Dialog
      open={open}
      onClose={close}
      title={first ? "Sube la captura (opcional)" : "Subir otra captura"}
      description={
        first
          ? "La captura de tu transferencia ayuda al local a encontrar tu pago más rápido."
          : "Si la primera no se ve bien, sube otra. El local la revisa con su app del banco."
      }
      footer={
        <>
          {first ? (
            // Sin foto elegida, "Enviar sin captura" es la acción principal.
            <Button
              variant={file ? "secondary" : "primary"}
              size="lg"
              loading={sending === "none"}
              disabled={sending !== null}
              onClick={() => void send(false)}
            >
              Enviar sin captura
            </Button>
          ) : (
            <Button variant="secondary" size="lg" disabled={sending !== null} onClick={close}>
              Cancelar
            </Button>
          )}
          {(file || !first) && (
            <Button
              size="lg"
              loading={sending === "file"}
              disabled={!file || sending !== null}
              onClick={() => void send(true)}
            >
              Enviar
            </Button>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <input
          id={inputId}
          type="file"
          accept="image/*"
          className="peer sr-only"
          disabled={sending !== null}
          onChange={(e) => {
            pick(e.target.files?.[0]);
            e.target.value = ""; // deja volver a elegir la misma foto
          }}
        />
        {preview ? (
          <div className="flex flex-col items-center gap-3">
            <div className="relative h-72 w-full overflow-hidden rounded-ui-lg border border-ui-border bg-ui-subtle">
              <Image src={preview} alt="Tu captura" fill unoptimized className="object-contain" />
            </div>
            <label htmlFor={inputId} className={buttonClasses({ variant: "ghost", className: "cursor-pointer underline" })}>
              Elegir otra
            </label>
          </div>
        ) : (
          <label
            htmlFor={inputId}
            className="flex min-h-36 cursor-pointer flex-col items-center justify-center gap-2 rounded-ui-lg border-2 border-dashed border-ui-field bg-ui-subtle p-5 text-center hover:bg-ui-surface peer-focus-visible:outline-3 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ui-text"
          >
            <svg viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden className="text-ui-muted">
              <rect x="3" y="3" width="18" height="18" rx="3" />
              <circle cx="9" cy="9" r="2" />
              <path d="m21 15-5-5L5 21" />
            </svg>
            <span className="font-semibold">Elegir captura</span>
            <span className="text-sm text-ui-muted">Desde tus fotos · Hasta 5 MB</span>
          </label>
        )}
        {problem && <Notice tone="error" title={problem} />}
      </div>
    </Dialog>
  );
}

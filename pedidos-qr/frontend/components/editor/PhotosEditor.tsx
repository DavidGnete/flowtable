"use client";

// Fotos de la página: de 1 a `limit` (3 en el plan gratis). El servidor
// aplica el tope (PHOTO_LIMIT) y valida cada imagen; aquí solo se evita subir
// archivos de más de 5 MB, como en el resto del panel.

import { useId, useState } from "react";

import { TITLE_FONT } from "@/components/plataforma/fonts";
import { editorErrorText } from "@/lib/editor/errors";
import { LIMITS } from "@/lib/editor/form";
import type { EditablePhoto } from "@/lib/editor/types";
import { imageURL } from "@/lib/images";

import { CONTROL, FieldError, FOCUS, Hint } from "./fields";

const MAX_BYTES = 5 * 1024 * 1024;
const ORDINAL = ["primera", "segunda", "tercera", "cuarta", "quinta", "sexta"];

export type PhotoActions = {
  upload: (file: File) => Promise<void>;
  remove: (id: string) => Promise<void>;
  makeMain: (id: string) => Promise<void>;
  setAlt: (id: string, alt: string) => Promise<void>;
};

export function PhotosEditor({
  photos,
  limit,
  actions,
  label,
  compact = false,
}: {
  photos: EditablePhoto[];
  limit: number;
  actions: PhotoActions;
  label?: string;
  /** En el panel lateral la sección ya se llama "Fotos": el título queda solo para lectores de pantalla. */
  compact?: boolean;
}) {
  const id = useId();
  const [selected, setSelected] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [altDraft, setAltDraft] = useState<{ id: string; value: string } | null>(null);

  const sorted = [...photos].sort((a, b) => a.position - b.position);
  const current = sorted.find((p) => p.id === selected) ?? null;
  const empty = Math.max(0, limit - sorted.length);

  async function run(fn: () => Promise<void>) {
    setError(null);
    setBusy(true);
    try {
      await fn();
    } catch (err) {
      setError(editorErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function onFile(file: File | undefined) {
    if (!file) return;
    setError(null);
    if (file.size > MAX_BYTES) return setError("La foto pesa más de 5 MB. Usa una más liviana.");
    setUploading(true);
    try {
      await actions.upload(file);
    } catch (err) {
      setError(editorErrorText(err));
    } finally {
      setUploading(false);
    }
  }

  const altValue = current ? (altDraft?.id === current.id ? altDraft.value : current.alt) : "";

  return (
    <div className="flex flex-col gap-2.5" role="group" aria-labelledby={`${id}-t`}>
      <span id={`${id}-t`} className={compact ? "sr-only" : "text-base"}>
        {label ?? `Fotos (${limit} en el plan gratis)`}
      </span>
      <div className="grid grid-cols-3 gap-2.5">
        {sorted.map((p, i) => {
          const src = imageURL(p.key);
          const active = p.id === selected;
          return (
            <button
              key={p.id}
              type="button"
              aria-pressed={active}
              aria-label={`Foto ${i + 1}${i === 0 ? ", principal" : ""}. Toca para editarla`}
              onClick={() => setSelected(active ? null : p.id)}
              className={`relative aspect-square cursor-pointer overflow-hidden rounded-[14px] border-[3px] bg-white/30 p-0 ${FOCUS} ${
                active ? "border-(--ink)" : "border-transparent"
              }`}
            >
              {src ? (
                // eslint-disable-next-line @next/next/no-img-element -- fotos ya reducidas por la API
                <img src={src} alt="" className="block size-full object-cover" />
              ) : null}
              {i === 0 ? (
                <span className="absolute bottom-1.5 left-1.5 rounded-full bg-[#17231F] px-2 text-[15px] font-bold text-white">
                  Principal
                </span>
              ) : null}
            </button>
          );
        })}
        {Array.from({ length: empty }, (_, i) => {
          const n = sorted.length + i;
          const first = i === 0;
          const busyHere = uploading && first;
          return (
            <label
              key={`empty-${n}`}
              className={`flex aspect-square cursor-pointer flex-col items-center justify-center gap-1 rounded-[14px] border-2 border-dashed border-current text-center has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-(--ink) ${
                busyHere ? "opacity-70" : ""
              }`}
            >
              <span aria-hidden="true" className={`${TITLE_FONT} text-[30px] leading-none font-bold`}>
                {busyHere ? "…" : "+"}
              </span>
              {busyHere ? <span className="text-[15px]">Subiendo</span> : null}
              <span className="sr-only">{busyHere ? "Subiendo foto" : `Agregar ${ORDINAL[n] ?? "otra"} foto`}</span>
              <input
                type="file"
                accept="image/jpeg,image/png,image/webp"
                className="sr-only"
                disabled={uploading}
                onChange={(e) => {
                  void onFile(e.target.files?.[0]);
                  e.target.value = "";
                }}
              />
            </label>
          );
        })}
      </div>
      <Hint>
        {compact ? `Hasta ${limit} fotos en el plan gratis. ` : ""}JPG, PNG o WebP de hasta 5 MB. La primera es la
        principal. Toca una foto para editarla.
      </Hint>

      {current ? (
        <div className="flex flex-col gap-2.5 rounded-[14px] bg-white p-3 text-[#17231F]">
          <label htmlFor={`${id}-alt`} className="text-base font-bold">
            Describe la foto para quien no la puede ver
          </label>
          <input
            id={`${id}-alt`}
            type="text"
            maxLength={LIMITS.alt}
            value={altValue}
            placeholder="Ejemplo: terraza con vista a las montañas"
            onChange={(e) => setAltDraft({ id: current.id, value: e.target.value })}
            onBlur={() => {
              if (altDraft?.id === current.id && altDraft.value.trim() !== current.alt) {
                const value = altDraft.value.trim();
                void run(() => actions.setAlt(current.id, value));
              }
            }}
            className={`${CONTROL} h-[52px]`}
          />
          <div className="flex flex-wrap gap-2">
            {sorted[0]?.id !== current.id ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => void run(() => actions.makeMain(current.id))}
                className={`min-h-11 cursor-pointer rounded-[12px] border-2 border-[#17231F] px-3 text-base font-bold disabled:opacity-60 ${FOCUS}`}
              >
                Usar como principal
              </button>
            ) : null}
            <button
              type="button"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  await actions.remove(current.id);
                  setSelected(null);
                })
              }
              className={`min-h-11 cursor-pointer rounded-[12px] border-2 border-[#B02C23] px-3 text-base font-bold text-[#B02C23] disabled:opacity-60 ${FOCUS}`}
            >
              Quitar foto
            </button>
          </div>
        </div>
      ) : null}
      <FieldError>{error}</FieldError>
    </div>
  );
}

"use client";

// Acciones de una fila de /admin: Ocultar, Reactivar y Eliminar (con un
// diálogo que pide el motivo; Eliminar además el nombre) y el interruptor
// "Menú digital". Después de cada acción se vuelve a pedir la lista al
// servidor (router.refresh) para ver el estado real.

import { useRouter } from "next/navigation";
import { useEffect, useId, useOptimistic, useRef, useState, useTransition, type ReactNode } from "react";

import { deleteItem, hideItem, setMenuEnabled, unhideItem } from "./api";
import { MAX_REASON, nameConfirmed, reasonError, type RowActions } from "./filters";
import type { AdminKind } from "./types";

type Mode = "hide" | "unhide" | "delete";

type Target = { kind: AdminKind; id: string; name: string; menuEnabled: boolean; stopsMenu: boolean };

const BTN =
  "inline-flex min-h-11 cursor-pointer items-center rounded-[14px] px-4 text-base font-bold disabled:cursor-not-allowed disabled:opacity-60";

/**
 * Fila de acciones. `children` es el enlace "Ver" (lo pinta el servidor), que
 * va primero entre los botones. En celular el interruptor del menú ocupa su
 * propia línea y los botones quedan juntos debajo; en pantallas anchas todo va
 * en una sola fila alineada a la derecha.
 */
export function ItemActions({ item, can, children }: { item: Target; can: RowActions; children?: ReactNode }) {
  const [mode, setMode] = useState<Mode | null>(null);
  return (
    <div className="flex flex-wrap items-center gap-2 md:flex-none md:justify-end">
      {can.menu ? (
        <div className="basis-full md:basis-auto">
          <MenuSwitch item={item} />
        </div>
      ) : null}
      {children}
      {can.hide ? (
        <button type="button" onClick={() => setMode("hide")} className={`${BTN} bg-[#FCEFC4] text-[#17231F] hover:bg-[#F7E3A0]`}>
          Ocultar
        </button>
      ) : null}
      {can.unhide ? (
        <button type="button" onClick={() => setMode("unhide")} className={`${BTN} bg-[#DCEDE4] text-[#0B5D4B] hover:bg-[#C8E2D4]`}>
          Reactivar
        </button>
      ) : null}
      {can.remove ? (
        <button type="button" onClick={() => setMode("delete")} className={`${BTN} bg-[#F8DEDB] text-[#9E2A21] hover:bg-[#F2CBC6]`}>
          Eliminar
        </button>
      ) : null}
      {mode ? <ActionDialog mode={mode} item={item} onClose={() => setMode(null)} /> : null}
    </div>
  );
}

function MenuSwitch({ item }: { item: Target }) {
  const router = useRouter();
  const [on, setOptimistic] = useOptimistic(item.menuEnabled);
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState("");
  const errorId = useId();

  function toggle() {
    const next = !on;
    setError("");
    startTransition(async () => {
      setOptimistic(next);
      try {
        await setMenuEnabled(item.id, next);
        router.refresh();
      } catch (e) {
        setError(e instanceof Error ? e.message : "No pudimos cambiar el menú digital.");
      }
    });
  }

  // Un solo control tocable (texto + interruptor) de al menos 44 px de alto.
  return (
    <span className="inline-flex flex-col gap-1">
      <button
        type="button"
        role="switch"
        aria-checked={on}
        aria-describedby={error ? errorId : undefined}
        disabled={pending}
        onClick={toggle}
        className="inline-flex min-h-11 cursor-pointer items-center gap-3 rounded-[14px] border border-[#B8C9C0] bg-white px-4 text-base text-[#17231F] hover:bg-[#E3EEE8] disabled:cursor-wait disabled:opacity-60"
      >
        <span>Menú digital</span>
        <span
          aria-hidden="true"
          className={`relative inline-flex h-7 w-12 flex-none items-center rounded-full transition-colors ${
            on ? "bg-[#0B5D4B]" : "bg-[#6F8A7E]"
          }`}
        >
          <span
            className={`absolute top-0.5 size-6 rounded-full bg-white shadow transition-[left] ${on ? "left-[22px]" : "left-0.5"}`}
          />
        </span>
      </button>
      {error ? (
        <span id={errorId} role="alert" className="text-[15px] text-[#9E2A21]">
          {error}
        </span>
      ) : null}
    </span>
  );
}

const COPY: Record<Mode, { title: (what: string) => string; body: string; confirm: string }> = {
  hide: {
    title: (what) => `Ocultar ${what}`,
    body: "Deja de verse en público. La persona dueña verá el motivo y no podrá publicarlo de nuevo hasta que lo reactives.",
    confirm: "Ocultar",
  },
  unhide: {
    title: (what) => `Reactivar ${what}`,
    body: "Vuelve a borrador y se borra el motivo. La persona dueña decide cuándo publicarlo de nuevo.",
    confirm: "Reactivar",
  },
  delete: {
    title: (what) => `Eliminar ${what}`,
    body: "Sale de todo lo público y de la cuenta de la persona dueña. Queda en el registro.",
    confirm: "Eliminar",
  },
};

function ActionDialog({ mode, item, onClose }: { mode: Mode; item: Target; onClose: () => void }) {
  const router = useRouter();
  const ref = useRef<HTMLDialogElement>(null);
  const [reason, setReason] = useState("");
  const [typed, setTyped] = useState("");
  const [touched, setTouched] = useState(false);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();
  const ids = { title: useId(), reason: useId(), name: useId(), reasonHelp: useId() };

  useEffect(() => {
    const d = ref.current;
    if (d && !d.open) d.showModal();
  }, []);

  const copy = COPY[mode];
  const what = item.kind === "event" ? "evento" : "lugar";
  const needsReason = mode !== "unhide";
  const reasonMsg = needsReason ? reasonError(reason) : null;
  const nameOk = mode !== "delete" || nameConfirmed(typed, item.name);
  const canSubmit = !pending && !reasonMsg && nameOk;

  function submit(e: React.FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (!canSubmit) return;
    setError("");
    startTransition(async () => {
      try {
        if (mode === "hide") await hideItem(item.kind, item.id, reason);
        else if (mode === "unhide") await unhideItem(item.kind, item.id);
        else await deleteItem(item.kind, item.id, reason);
        router.refresh();
        onClose();
      } catch (err) {
        setError(err instanceof Error ? err.message : "No pudimos completar la acción. Intenta de nuevo.");
      }
    });
  }

  return (
    <dialog
      ref={ref}
      aria-labelledby={ids.title}
      onClose={onClose}
      className="m-auto w-[min(92vw,480px)] rounded-[18px] bg-white p-0 text-[#17231F] shadow-xl backdrop:bg-black/40"
    >
      <form onSubmit={submit} noValidate className="flex flex-col gap-4 p-6">
        <div className="flex flex-col gap-1">
          <h2 id={ids.title} className="m-0 font-(family-name:--font-gabarito) text-[26px] leading-tight font-bold">
            {copy.title(what)}
          </h2>
          <p className="m-0 text-[17px] font-bold break-words">{item.name}</p>
        </div>
        <p className="m-0 text-[17px] leading-snug text-[#44534D]">{copy.body}</p>
        {mode === "delete" && item.stopsMenu ? (
          <p className="m-0 rounded-[14px] bg-[#FCEFC4] px-4 py-3 text-[17px] leading-snug font-bold text-[#17231F]">
            Su menú digital y sus códigos QR dejarán de funcionar.
          </p>
        ) : null}

        {needsReason ? (
          <div className="flex flex-col gap-1.5">
            <label htmlFor={ids.reason} className="text-base font-bold">
              Motivo
            </label>
            <textarea
              id={ids.reason}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              onBlur={() => setTouched(true)}
              maxLength={MAX_REASON}
              rows={3}
              required
              aria-invalid={touched && reasonMsg ? true : undefined}
              aria-describedby={ids.reasonHelp}
              placeholder="Por ejemplo: las fotos no son del lugar."
              className="w-full rounded-[14px] border border-[#B8C9C0] px-4 py-3 text-base"
            />
            <span id={ids.reasonHelp} className={`text-[15px] ${touched && reasonMsg ? "text-[#9E2A21]" : "text-[#44534D]"}`}>
              {touched && reasonMsg ? reasonMsg : `${reason.trim().length} de ${MAX_REASON} caracteres`}
            </span>
          </div>
        ) : null}

        {mode === "delete" ? (
          <div className="flex flex-col gap-1.5">
            <label htmlFor={ids.name} className="text-base font-bold">
              Para confirmar, escribe el nombre: <span className="font-normal">{item.name}</span>
            </label>
            <input
              id={ids.name}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              autoComplete="off"
              spellCheck={false}
              aria-invalid={touched && !nameOk ? true : undefined}
              className="min-h-11 w-full rounded-[14px] border border-[#B8C9C0] px-4 text-base"
            />
            {touched && !nameOk ? (
              <span className="text-[15px] text-[#9E2A21]">El nombre no coincide.</span>
            ) : null}
          </div>
        ) : null}

        {error ? (
          <p role="alert" className="m-0 rounded-[14px] bg-[#F8DEDB] px-4 py-3 text-base text-[#9E2A21]">
            {error}
          </p>
        ) : null}

        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button
            type="button"
            onClick={() => ref.current?.close()}
            className={`${BTN} justify-center border border-[#B8C9C0] bg-white text-[#17231F] hover:bg-[#E3EEE8]`}
          >
            Cancelar
          </button>
          <button
            type="submit"
            disabled={pending || (mode === "delete" && !nameOk)}
            className={`${BTN} justify-center text-white ${mode === "delete" ? "bg-[#B02C23] hover:bg-[#9E2A21]" : "bg-[#0B5D4B] hover:bg-[#094D3E]"}`}
          >
            {pending ? "Guardando…" : copy.confirm}
          </button>
        </div>
      </form>
    </dialog>
  );
}

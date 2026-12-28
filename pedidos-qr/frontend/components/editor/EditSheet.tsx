"use client";

// Panel lateral de edición (estructura del "Edit Event" de Luma): entra desde
// la derecha, ocupa toda la pantalla en el celular y deja ver el resumen en
// pantallas anchas. El botón principal va fijo abajo.

import { useEffect, useId, useRef, type ReactNode } from "react";

import { TITLE_FONT } from "@/components/plataforma/fonts";

import { FOCUS, inkStyle } from "./fields";

export function EditSheet({
  open,
  onClose,
  title,
  children,
  footer,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
  footer: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={`${id}-t`}
      onClose={() => {
        if (open) onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
      className="fixed inset-y-0 right-0 left-auto m-0 h-dvh max-h-dvh w-full max-w-[540px] overflow-hidden border-0 bg-[#F4F7F5] p-0 text-[#17231F] shadow-[-12px_0_40px_rgba(0,0,0,0.18)] backdrop:bg-[#17231F]/35"
      style={inkStyle("#17231F", "#F4F7F5")}
    >
      <div className="flex h-full flex-col">
        <div className="flex items-center justify-between gap-3 border-b border-[#D9DEDA] bg-white px-5 py-3">
          <h2 id={`${id}-t`} className={`${TITLE_FONT} m-0 text-[24px] font-bold`}>
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            className={`min-h-11 cursor-pointer rounded-[14px] px-3 text-base font-bold underline underline-offset-4 ${FOCUS}`}
          >
            Cerrar
          </button>
        </div>
        <div className="flex flex-1 flex-col gap-8 overflow-y-auto px-5 py-6">{children}</div>
        <div className="border-t border-[#D9DEDA] bg-white px-5 py-4">{footer}</div>
      </div>
    </dialog>
  );
}

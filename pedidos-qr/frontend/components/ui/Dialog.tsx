"use client";

import { useEffect, useId, useRef, type ReactNode } from "react";

import { CloseIcon } from "./icons";

type Props = {
  open: boolean;
  onClose: () => void;
  title: string;
  /** Frase bajo el título: "Escribe el motivo; el cliente lo verá". */
  description?: ReactNode;
  children?: ReactNode;
  /** Acciones al pie, fijas al desplazar: primero la secundaria, luego la primaria. */
  footer?: ReactNode;
};

/**
 * Diálogo modal sobre <dialog>: hoja desde abajo en el celular y centrado
 * desde 640 px. El navegador maneja foco, Escape y fondo. Tocar el fondo cierra.
 */
export function Dialog({ open, onClose, title, description, children, footer }: Props) {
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
      aria-describedby={description ? `${id}-d` : undefined}
      className="ui-dialog"
      onClose={() => {
        if (open) onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="flex max-h-[92dvh] flex-col">
        <div className="flex items-start justify-between gap-4 border-b border-ui-border p-5 pb-4">
          <div>
            <h2 id={`${id}-t`} className="font-ui-title text-xl font-bold">
              {title}
            </h2>
            {description && (
              <p id={`${id}-d`} className="mt-1 text-ui-muted">
                {description}
              </p>
            )}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Cerrar"
            className="-m-2 grid size-11 shrink-0 place-items-center rounded-full text-ui-muted hover:bg-ui-subtle hover:text-ui-text"
          >
            <CloseIcon />
          </button>
        </div>
        {children && <div className="overflow-y-auto p-5">{children}</div>}
        {footer && (
          <div className="flex flex-col-reverse gap-2 border-t border-ui-border p-5 pt-4 pb-[max(1.25rem,env(safe-area-inset-bottom))] sm:flex-row sm:justify-end">
            {footer}
          </div>
        )}
      </div>
    </dialog>
  );
}

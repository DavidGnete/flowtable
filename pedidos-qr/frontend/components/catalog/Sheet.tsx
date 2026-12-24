"use client";

import { useEffect, useRef, type ReactNode } from "react";

type Props = {
  open: boolean;
  onClose: () => void;
  labelledBy: string;
  children: ReactNode;
};

/**
 * Hoja que sube desde abajo, hecha con <dialog>: el navegador maneja el
 * foco, la tecla Escape y el fondo oscuro. Tocar el fondo también la cierra.
 */
export function Sheet({ open, onClose, labelledBy, children }: Props) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={labelledBy}
      // Mismo estilo que el Dialog de components/ui: superficie, texto y
      // esquinas salen del tema del local (contenedor ui-cliente).
      className="ui-dialog overflow-hidden"
      // close se dispara también cuando el padre la cierra; solo avisamos si
      // la cerró la persona (Escape), para no cerrar dos veces.
      onClose={() => {
        if (open) onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      {children}
    </dialog>
  );
}

"use client";

import { useId, useState, type FormEvent, type ReactNode } from "react";

import { Button, Dialog, Input } from "@/components/ui";

export type ConfirmRequest = {
  title: string;
  description: ReactNode;
  /** Texto del botón que confirma: "Archivar producto". */
  confirmLabel: string;
  onConfirm: () => void;
};

/** Reemplaza window.confirm: pregunta antes de algo que no se puede deshacer fácil. */
export function ConfirmDialog({ request, onClose }: { request: ConfirmRequest | null; onClose: () => void }) {
  return (
    <Dialog
      open={request !== null}
      onClose={onClose}
      title={request?.title ?? ""}
      description={request?.description}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Volver
          </Button>
          <Button
            variant="danger"
            onClick={() => {
              request?.onConfirm();
              onClose();
            }}
          >
            {request?.confirmLabel}
          </Button>
        </>
      }
    />
  );
}

export type RenameRequest = {
  title: string;
  label: string;
  value: string;
  maxLength: number;
  onSave: (value: string) => void;
};

/** Reemplaza window.prompt para cambiar un nombre. */
export function RenameDialog({ request, onClose }: { request: RenameRequest | null; onClose: () => void }) {
  return (
    <Dialog open={request !== null} onClose={onClose} title={request?.title ?? ""}>
      {/* La key reinicia el campo con el nombre actual cada vez que se abre. */}
      {request && <RenameForm key={request.title + request.value} request={request} onClose={onClose} />}
    </Dialog>
  );
}

function RenameForm({ request, onClose }: { request: RenameRequest; onClose: () => void }) {
  const [value, setValue] = useState(request.value);
  const id = useId();

  function submit(e: FormEvent) {
    e.preventDefault();
    const next = value.trim();
    if (next && next !== request.value) request.onSave(next);
    onClose();
  }

  return (
    <form id={id} onSubmit={submit} className="flex flex-col gap-6">
      <Input
        label={request.label}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        maxLength={request.maxLength}
        autoFocus
      />
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <Button variant="ghost" onClick={onClose}>
          Volver
        </Button>
        <Button type="submit" disabled={!value.trim()}>
          Guardar nombre
        </Button>
      </div>
    </form>
  );
}

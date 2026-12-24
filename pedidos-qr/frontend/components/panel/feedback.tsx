// Estados comunes de las pantallas del panel: cargando y error al cargar.

import { Button, Notice } from "@/components/ui";

export function Loading({ text = "Cargando…" }: { text?: string }) {
  return (
    <div role="status" className="flex items-center justify-center gap-3 py-20 text-ui-muted">
      <span
        aria-hidden
        className="size-5 rounded-full border-2 border-current border-r-transparent motion-safe:animate-spin"
      />
      {text}
    </div>
  );
}

export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="py-10">
      <Notice
        tone="error"
        title="No pudimos cargar esta información"
        action={
          <Button variant="secondary" onClick={onRetry}>
            Intentar de nuevo
          </Button>
        }
      >
        {message}
      </Notice>
    </div>
  );
}

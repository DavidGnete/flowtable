"use client";

import { Button } from "@/components/ui";

// Algo falló al mostrar el panel. Se puede reintentar sin recargar.
export default function PanelError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-3 px-6">
      <h1 className="font-ui-title text-3xl font-bold tracking-tight">No pudimos mostrar esta pantalla</h1>
      <p className="text-ui-muted">Revisa tu conexión a internet e intenta de nuevo.</p>
      <Button size="lg" onClick={() => retry()} className="mt-4 self-start">
        Intentar de nuevo
      </Button>
    </main>
  );
}

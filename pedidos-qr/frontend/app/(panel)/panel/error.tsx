"use client";

// Algo falló al mostrar el panel. Se puede reintentar sin recargar.
export default function PanelError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-3 px-6">
      <h1 className="text-2xl font-bold">No pudimos mostrar esta pantalla</h1>
      <p className="text-p-muted">Revisa tu conexión a internet e intenta de nuevo.</p>
      <button
        type="button"
        onClick={() => retry()}
        className="mt-2 min-h-12 rounded-lg bg-p-action px-5 font-semibold text-p-on-action"
      >
        Intentar de nuevo
      </button>
    </main>
  );
}

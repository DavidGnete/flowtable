"use client";

// La API no respondió o falló al cargar el seguimiento. Se puede reintentar.
export default function TrackingError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-3 bg-p-background px-6 text-p-text">
      <h1 className="text-2xl font-bold">No pudimos cargar tu pedido</h1>
      <p className="text-p-muted">
        Revisa tu conexión a internet e intenta de nuevo.
      </p>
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

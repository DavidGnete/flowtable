// El enlace de seguimiento no existe. Sin tema: no sabemos de qué local es.
export default function TrackingNotFound() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-3 bg-p-background px-6 text-p-text">
      <h1 className="text-2xl font-bold">No encontramos este pedido</h1>
      <p className="text-p-muted">
        Revisa que el enlace esté completo. Si hiciste un pedido y no lo ves, pregunta en la caja
        con tu nombre.
      </p>
    </main>
  );
}

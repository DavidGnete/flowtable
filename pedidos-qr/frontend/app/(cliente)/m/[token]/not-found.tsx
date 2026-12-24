// QR inválido: no existe, lo regeneraron o el local no está activo.
// Sin tema: no sabemos de qué local es.
export default function QRNotFound() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-3 bg-p-background px-6 text-p-text">
      <h1 className="text-2xl font-bold">Este código QR no funciona</h1>
      <p className="text-p-muted">
        Puede que lo hayan cambiado o que ya no esté activo. Pide ayuda a alguien del local para
        que te den el código correcto.
      </p>
    </main>
  );
}

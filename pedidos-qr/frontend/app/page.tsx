// Página provisional de la fase 0. Las pantallas reales llegan en las fases 1 y 2:
// app/(cliente)/m/[token] para el cliente y app/(panel)/panel para la caja.
export default function Home() {
  return (
    <main className="mx-auto flex min-h-screen max-w-xl flex-col justify-center gap-4 bg-p-background p-6 text-p-text">
      <h1 className="text-3xl font-bold">Pedidos QR</h1>
      <p className="text-p-muted">
        Escanea el código QR de tu mesa o del local para ver el catálogo y pedir desde tu celular.
      </p>
    </main>
  );
}

"use client";

// La API falló o no responde. El texto no da detalles técnicos.
export default function PublicError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <main className="mx-auto flex w-full max-w-xl flex-1 flex-col gap-4 px-5 pt-16 pb-16">
      <h1 className="m-0 font-(family-name:--font-gabarito) text-[36px] leading-none font-extrabold">
        No pudimos cargar esta página
      </h1>
      <p className="m-0 text-lg">Revisa tu conexión e inténtalo de nuevo en un momento.</p>
      <button
        type="button"
        onClick={reset}
        className="min-h-[58px] cursor-pointer rounded-[14px] bg-[#17231F] px-5 text-lg font-bold text-white"
      >
        Intentar de nuevo
      </button>
    </main>
  );
}

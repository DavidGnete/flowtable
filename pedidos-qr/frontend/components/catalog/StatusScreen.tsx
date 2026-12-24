import type { ReactNode } from "react";

/**
 * Pantalla completa para QR inválido, pedido no encontrado o error de carga.
 * Sin tema: aquí no sabemos de qué local es, así que usa los neutros del
 * sistema (ui-panel) con la misma forma calmada del cliente.
 */
export function StatusScreen({
  icon,
  title,
  children,
  action,
}: {
  icon: ReactNode;
  title: string;
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <main className="ui-panel flex min-h-dvh items-center bg-ui-bg px-6 py-12 text-ui-text">
      <div className="mx-auto flex w-full max-w-sm flex-col items-center text-center">
        <div
          aria-hidden
          className="mb-5 grid size-14 place-items-center rounded-full bg-ui-surface text-ui-muted shadow-ui [&_svg]:size-7"
        >
          {icon}
        </div>
        <h1 className="font-ui-title text-2xl leading-tight font-bold text-balance">{title}</h1>
        <div className="mt-3 text-ui-muted text-pretty">{children}</div>
        {action && <div className="mt-8 w-full">{action}</div>}
      </div>
    </main>
  );
}

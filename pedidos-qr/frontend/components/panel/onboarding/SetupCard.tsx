"use client";

import Link from "next/link";
import { useEffect } from "react";

import { buttonClasses, Card, cx } from "@/components/ui";
import { CheckIcon } from "@/components/ui/icons";
import { STORE_CHANGED } from "@/lib/panel/events";
import { doneCount, isSetupComplete, stepStates, STEPS, TOTAL_STEPS } from "@/lib/panel/onboarding";
import { useResource } from "@/lib/panel/use-resource";

import { loadSetup, setupFacts, useMarks } from "./setup";

/** Tarjeta de Inicio que lleva a la guía mientras falten pasos. Al terminar, desaparece. */
export function SetupCard({ slug }: { slug: string }) {
  const setup = useResource(`setup-card:${slug}`, () => loadSetup(slug));
  const [marks] = useMarks(slug);
  const { reload } = setup;

  // Inicio abre y cierra el local: el paso "Abrir" depende de eso.
  useEffect(() => {
    window.addEventListener(STORE_CHANGED, reload);
    return () => window.removeEventListener(STORE_CHANGED, reload);
  }, [reload]);

  if (!setup.data) return null;
  const states = stepStates(setupFacts(setup.data), marks);
  if (isSetupComplete(states)) return null;
  const done = doneCount(states);

  return (
    <Card
      as="section"
      padding="lg"
      aria-labelledby="termina"
      className="border-ui-accent ring-1 ring-ui-accent"
    >
      <div className="flex flex-col gap-5 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <h2 id="termina" className="font-ui-title text-xl font-bold">
            Termina de configurar tu local · {done} de {TOTAL_STEPS}
          </h2>
          <p className="mt-1 text-ui-muted">
            {done === 0
              ? "Te guiamos paso a paso. En pocos minutos recibes tu primer pedido."
              : done >= 3
                ? "Te falta poco para recibir pedidos."
                : "Sigue donde quedaste. Puedes saltar lo que quieras y volver después."}
          </p>
        </div>
        <Link
          href={`/panel/${slug}/empezar`}
          className={buttonClasses({ size: "lg", className: "shrink-0" })}
        >
          {done === 0 ? "Empezar" : "Seguir con la guía"}
        </Link>
      </div>
      <ol className="mt-5 grid grid-cols-5 gap-2" aria-label="Pasos">
        {STEPS.map((s) => {
          const ok = states[s.id] === "done";
          const skipped = states[s.id] === "skipped";
          return (
            <li key={s.id} className="flex flex-col gap-1.5">
              <span
                aria-hidden
                className={cx(
                  "h-1.5 rounded-full",
                  ok
                    ? "bg-ui-accent"
                    : skipped
                      ? "bg-[repeating-linear-gradient(135deg,var(--ui-field)_0_3px,transparent_3px_7px)] opacity-70"
                      : "bg-ui-subtle",
                )}
              />
              <span className={cx("flex items-center gap-1 text-sm", ok ? "text-ui-text" : "text-ui-muted")}>
                {ok && <CheckIcon aria-hidden width={14} height={14} className="shrink-0" />}
                <span className="hidden truncate sm:inline">{s.title}</span>
                <span className="sr-only">{ok ? "listo" : skipped ? "saltado" : "pendiente"}</span>
              </span>
            </li>
          );
        })}
      </ol>
    </Card>
  );
}

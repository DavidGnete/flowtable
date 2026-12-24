"use client";

import Link from "next/link";
import { useState, type ReactNode, type SVGProps } from "react";

import { Button, buttonClasses, cx, Notice } from "@/components/ui";
import { CheckIcon } from "@/components/ui/icons";
import {
  confirmStep,
  doneCount,
  followingStep,
  isSetupComplete,
  nextStep,
  previousStep,
  skipStep,
  stepIndex,
  stepLabel,
  stepStates,
  STEPS,
  TOTAL_STEPS,
  type StepId,
  type StepState,
} from "@/lib/panel/onboarding";
import { useResource } from "@/lib/panel/use-resource";

import { LoadError, Loading } from "../feedback";
import { loadSetup, setupFacts, useMarks, type Setup } from "./setup";
import { StepBusiness } from "./StepBusiness";
import { StepOpen } from "./StepOpen";
import { StepPoints } from "./StepPoints";
import { StepProducts } from "./StepProducts";
import { StepStyle } from "./StepStyle";

export type StepProps = {
  slug: string;
  setup: Setup;
  /** Cambia los datos en pantalla tras guardar (sin volver a pedirlos). */
  update: (fn: (s: Setup) => Setup) => void;
  /** Recuerda en este navegador que el dueño revisó este paso. */
  confirm: () => void;
  /** Va al paso siguiente. */
  next: () => void;
  done: boolean;
};

const screens: Record<StepId, (p: StepProps) => ReactNode> = {
  negocio: StepBusiness,
  productos: StepProducts,
  qr: StepPoints,
  estilo: StepStyle,
  abrir: StepOpen,
};

export function OnboardingGuide({ slug }: { slug: string }) {
  const setup = useResource(`setup:${slug}`, () => loadSetup(slug));
  const [marks, setMarks] = useMarks(slug);
  const [chosen, setChosen] = useState<StepId | null>(null);

  if (setup.error && !setup.data) return <LoadError message={setup.error} onRetry={setup.reload} />;
  if (!setup.data) return <Loading />;

  const states = stepStates(setupFacts(setup.data), marks);
  // El paso de partida se fija una vez: si no, al agregar el primer producto
  // la guía saltaría sola al paso siguiente.
  const step = chosen ?? nextStep(states) ?? "abrir";
  if (chosen === null) setChosen(step);
  const info = STEPS[stepIndex(step)];
  const done = states[step] === "done";
  const complete = isSetupComplete(states);
  const isLast = stepIndex(step) === TOTAL_STEPS - 1;

  function go(id: StepId) {
    setChosen(id);
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  const Screen = screens[step];
  const following = STEPS[stepIndex(followingStep(step))];

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-8">
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <p className="text-sm font-semibold text-ui-muted">Configura tu local</p>
          <p className="text-sm text-ui-muted">
            {doneCount(states)} de {TOTAL_STEPS} listos
          </p>
        </div>
        <Stepper current={step} states={states} onPick={go} />
      </div>

      {complete && (
        <Notice
          tone="success"
          title="¡Tu local está listo!"
          action={
            <Link href={`/panel/${slug}/caja`} className={buttonClasses({ variant: "secondary" })}>
              Ir a Caja
            </Link>
          }
        >
          Ya puedes recibir pedidos. Cambia lo que quieras cuando quieras desde el panel.
        </Notice>
      )}

      <header>
        <p className="text-sm font-semibold text-ui-muted">{stepLabel(step)}</p>
        <h1 className="mt-1 font-ui-title text-3xl leading-tight font-bold tracking-tight text-balance">
          {info.title}
        </h1>
        <p className="mt-1 text-ui-muted">{info.hint}</p>
      </header>

      <Screen
        key={step}
        slug={slug}
        setup={setup.data}
        update={(fn) => setup.setData((prev) => (prev ? fn(prev) : prev))}
        confirm={() => setMarks((m) => confirmStep(m, step))}
        next={() => go(followingStep(step))}
        done={done}
      />

      <nav
        aria-label="Pasos de la guía"
        className="flex flex-col-reverse gap-3 border-t border-ui-border pt-6 sm:flex-row sm:items-center sm:justify-between"
      >
        {stepIndex(step) > 0 ? (
          <Button
            variant="ghost"
            className="-ml-3 self-start text-ui-muted"
            onClick={() => go(previousStep(step))}
          >
            Atrás
          </Button>
        ) : (
          <Link
            href={`/panel/${slug}`}
            className={buttonClasses({ variant: "ghost", className: "-ml-3 self-start text-ui-muted" })}
          >
            Terminar después
          </Link>
        )}
        {isLast ? (
          <Link
            href={`/panel/${slug}`}
            className={buttonClasses({ variant: complete ? "primary" : "secondary", size: "lg" })}
          >
            {complete ? "Ir al inicio" : "Terminar después"}
          </Link>
        ) : done ? (
          <Button size="lg" onClick={() => go(following.id)}>
            Seguir: {following.title}
          </Button>
        ) : (
          <Button
            variant="secondary"
            onClick={() => {
              setMarks((m) => skipStep(m, step));
              go(following.id);
            }}
          >
            Saltar por ahora
          </Button>
        )}
      </nav>
    </div>
  );
}

const stateText: Record<StepState, string> = { done: "listo", skipped: "saltado", todo: "pendiente" };

function Stepper({
  current,
  states,
  onPick,
}: {
  current: StepId;
  states: Record<StepId, StepState>;
  onPick: (id: StepId) => void;
}) {
  return (
    <ol className="grid grid-cols-5 gap-2">
      {STEPS.map((s, i) => {
        const st = states[s.id];
        const active = s.id === current;
        return (
          <li key={s.id}>
            <button
              type="button"
              onClick={() => onPick(s.id)}
              aria-current={active ? "step" : undefined}
              aria-label={`Paso ${i + 1}: ${s.title}, ${stateText[st]}`}
              title={`${s.title} (${stateText[st]})`}
              className="group flex min-h-11 w-full flex-col gap-2 rounded-ui pt-1 text-left focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text"
            >
              <span
                aria-hidden
                className={cx(
                  "h-1.5 w-full rounded-full transition-colors",
                  st === "done"
                    ? "bg-ui-accent"
                    : st === "skipped"
                      ? // Saltado: rayado, distinto de lo pendiente (liso) y de lo listo (lleno).
                        "bg-[repeating-linear-gradient(135deg,var(--ui-field)_0_3px,transparent_3px_7px)] opacity-70"
                      : active
                        ? "bg-ui-text/40"
                        : "bg-ui-subtle",
                )}
              />
              <span
                className={cx(
                  "flex items-center gap-1.5 text-sm",
                  active ? "font-semibold text-ui-text" : "text-ui-muted group-hover:text-ui-text",
                )}
              >
                {st === "done" ? (
                  <CheckIcon aria-hidden width={14} height={14} className="shrink-0" />
                ) : st === "skipped" ? (
                  <SkipIcon aria-hidden width={14} height={14} className="shrink-0" />
                ) : (
                  <span aria-hidden className="tabular-nums">
                    {i + 1}
                  </span>
                )}
                <span className="hidden truncate sm:inline">{s.title}</span>
              </span>
            </button>
          </li>
        );
      })}
    </ol>
  );
}

/** Flecha que pasa por encima: paso saltado. */
function SkipIcon(p: SVGProps<SVGSVGElement>) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2.2}
      strokeLinecap="round"
      strokeLinejoin="round"
      {...p}
    >
      <path d="M4 16c0-5 3.5-8 8-8s7 2.5 8 6" />
      <path d="M20 8v6h-6" />
    </svg>
  );
}

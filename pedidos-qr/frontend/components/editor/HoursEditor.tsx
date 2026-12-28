"use client";

// Horario (opcional para publicar un lugar). Empieza con "Mismo horario todos
// los días": una sola fila de Abre y Cierra, "Abierto las 24 horas" o
// "Cerrado". "Cambiar por día" abre las 7 filas; si el horario guardado ya es
// distinto por día, abre directo así.

import { useId, useState } from "react";

import {
  addRange,
  hoursErrors,
  initialHoursView,
  MAX_RANGES,
  removeRange,
  setDayMode,
  updateRange,
  updateWeek,
  type DayDraft,
  type DayMode,
} from "@/lib/editor/hours";
import type { Weekday } from "@/lib/plataforma/types";
import { weekdayName } from "@/lib/plataforma/time";

import { CONTROL_BASE, FieldError, FOCUS } from "./fields";

const MODES: { value: DayMode; label: string }[] = [
  { value: "open", label: "Abierto" },
  { value: "allDay", label: "Abierto las 24 horas" },
  { value: "closed", label: "Cerrado" },
];

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const LINK = `min-h-11 cursor-pointer text-[15px] font-bold underline underline-offset-4 ${FOCUS}`;

/** Modo, franjas y enlaces de un día (o de toda la semana, con `apply`). */
function DayBlock({
  day,
  label,
  selectId,
  onDays,
  apply,
}: {
  day: DayDraft;
  label: string;
  selectId: string;
  onDays: (days: DayDraft[]) => void;
  /** Aplica el cambio a un día o a toda la semana. */
  apply: (change: (all: DayDraft[]) => DayDraft[]) => DayDraft[];
}) {
  const w: Weekday = day.weekday;
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <label htmlFor={selectId} className="text-[17px] font-bold">
          {label}
        </label>
        <select
          id={selectId}
          value={day.mode}
          onChange={(e) => onDays(apply((all) => setDayMode(all, w, e.target.value as DayMode)))}
          className={`${CONTROL_BASE} h-11 max-w-[13rem] px-2 text-base`}
        >
          {MODES.map((m) => (
            <option key={m.value} value={m.value}>
              {m.label}
            </option>
          ))}
        </select>
      </div>

      {day.mode === "open"
        ? day.ranges.map((r, i) => (
            <div key={i} className="grid grid-cols-1 gap-2 @[25rem]:grid-cols-2">
              {(["opens", "closes"] as const).map((field) => (
                <label
                  key={field}
                  className="grid grid-cols-[4.5rem_minmax(0,1fr)] items-center gap-2 text-[15px] @[25rem]:grid-cols-[auto_minmax(0,1fr)]"
                >
                  {field === "opens" ? (i === 0 ? "Abre" : `Abre (${i + 1})`) : "Cierra"}
                  <input
                    type="time"
                    value={r[field]}
                    onChange={(e) =>
                      onDays(apply((all) => updateRange(all, w, i, { ...r, [field]: e.target.value })))
                    }
                    className={`${CONTROL_BASE} h-11 min-w-0 px-2 text-base`}
                  />
                </label>
              ))}
            </div>
          ))
        : null}

      {day.mode === "open" ? (
        <div className="flex flex-wrap gap-x-5">
          {day.ranges.length < MAX_RANGES ? (
            <button type="button" onClick={() => onDays(apply((all) => addRange(all, w)))} className={LINK}>
              + Otra franja
            </button>
          ) : null}
          {day.ranges.length > 1 ? (
            <button
              type="button"
              onClick={() => onDays(apply((all) => removeRange(all, w, day.ranges.length - 1)))}
              className={LINK}
            >
              Quitar la última franja
            </button>
          ) : null}
        </div>
      ) : null}
    </>
  );
}

export function HoursEditor({
  value,
  onChange,
  compact = false,
}: {
  value: DayDraft[];
  onChange: (days: DayDraft[]) => void;
  /** En el panel lateral la sección ya tiene título: la leyenda queda solo para lectores de pantalla. */
  compact?: boolean;
}) {
  const uid = useId();
  const [view, setView] = useState<"week" | "days">(() => initialHoursView(value));
  const errors = hoursErrors(value);
  const weekError = errors.get(1);

  return (
    <div className="@container">
      <fieldset className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
        <legend className={compact ? "sr-only" : "mb-2 p-0 text-base"}>
          Horario <span className="opacity-80">(opcional)</span>
        </legend>

        {view === "week" ? (
          <div className="flex flex-col gap-2 rounded-[14px] bg-white px-3 py-2.5 text-[#17231F]">
            <DayBlock
              day={value[0]}
              label="Todos los días"
              selectId={`${uid}-week`}
              onDays={onChange}
              apply={(change) => updateWeek(value, change)}
            />
            <FieldError>{weekError}</FieldError>
            <button type="button" onClick={() => setView("days")} className={`${LINK} self-start`}>
              Cambiar por día
            </button>
          </div>
        ) : (
          <>
            <ul className="m-0 flex list-none flex-col rounded-[14px] bg-white p-0 px-3 text-[#17231F]">
              {value.map((day) => (
                <li key={day.weekday} className="flex flex-col gap-2 border-b border-[#D9DEDA] py-2.5 last:border-b-0">
                  <DayBlock
                    day={day}
                    label={cap(weekdayName(day.weekday))}
                    selectId={`${uid}-${day.weekday}`}
                    onDays={onChange}
                    apply={(change) => change(value)}
                  />
                  <FieldError>{errors.get(day.weekday)}</FieldError>
                </li>
              ))}
            </ul>
            <button
              type="button"
              onClick={() => {
                onChange(updateWeek(value, (all) => all));
                setView("week");
              }}
              className={`${LINK} self-start`}
            >
              Usar el horario del lunes todos los días
            </button>
          </>
        )}
        <p className="m-0 text-[15px] opacity-90">
          Si cierras después de la medianoche, pon la hora de cierre del día siguiente (por ejemplo, 8 p. m. a 2 a. m.).
        </p>
      </fieldset>
    </div>
  );
}

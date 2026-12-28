"use client";

// Fecha y lugar de un evento. Estructura inspirada en el editor de eventos de
// Luma: inicio y fin con fecha y hora, y la zona horaria en una caja aparte a
// la derecha; luego "Presencial" o "Virtual". En presencial no existe el
// campo de enlace; en virtual el enlace es obligatorio (contracts.md N2.4).

import { useId } from "react";

import { shiftEnd, timeZoneOptions, gmtOffset } from "@/lib/editor/datetime";
import { setLocationKind, type EventForm } from "@/lib/editor/form";
import type { LocationKind } from "@/lib/editor/types";
import { joinUrlDomain } from "@/lib/editor/virtual";

import { ChoiceButtons, CONTROL, CONTROL_BASE, FieldError, Hint, TextField } from "./fields";

type Props = {
  form: EventForm;
  setForm: (update: (prev: EventForm) => EventForm) => void;
  errors: Partial<Record<string, string>>;
  /** En el panel lateral la sección ya tiene título: la leyenda queda solo para lectores de pantalla. */
  compact?: boolean;
};

export function EventTimeFields({ form, setForm, errors, now, compact = false }: Props & { now: Date }) {
  const id = useId();
  const zones = timeZoneOptions(form.timezone, now);
  const zoneCity = zones.find((z) => z.id === form.timezone)?.label.replace(/\s*\(.*\)$/, "") ?? form.timezone;
  const row = (which: "start" | "end", label: string) => {
    const value = form[which];
    return (
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,10rem)] items-center gap-2 @[22rem]:grid-cols-[3.5rem_minmax(0,1fr)_minmax(0,1fr)]">
        <span className="order-1 flex items-center gap-1.5 text-base font-bold">
          <span
            aria-hidden="true"
            className={`size-2.5 flex-none rounded-full border-2 border-[#17231F] ${which === "start" ? "bg-[#17231F]" : ""}`}
          />
          {label}
        </span>
        <input
          type="date"
          aria-label={`Fecha de ${label.toLowerCase()}`}
          value={value.date}
          onChange={(e) =>
            setForm((f) => {
              const next = { ...f[which], date: e.target.value };
              if (which === "start") return { ...f, start: next, end: shiftEnd(f.start, next, f.end, f.timezone) };
              return { ...f, end: next };
            })
          }
          className={`${CONTROL_BASE} h-11 min-w-0 px-2 text-[15px] order-3 col-span-2 @[22rem]:order-2 @[22rem]:col-span-1`}
        />
        <input
          type="time"
          aria-label={`Hora de ${label.toLowerCase()}`}
          value={value.time}
          onChange={(e) =>
            setForm((f) => {
              const next = { ...f[which], time: e.target.value };
              if (which === "start") return { ...f, start: next, end: shiftEnd(f.start, next, f.end, f.timezone) };
              return { ...f, end: next };
            })
          }
          className={`${CONTROL_BASE} h-11 min-w-0 px-2 text-[15px] order-2 @[22rem]:order-3`}
        />
      </div>
    );
  };

  return (
    <div className="@container">
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
      <legend className={compact ? "sr-only" : "mb-2 p-0 text-base"}>Cuándo es</legend>
      <div className="grid gap-2">
        <div className="@container flex flex-col gap-2 rounded-[14px] bg-white p-3 text-[#17231F]">
          {row("start", "Inicio")}
          {row("end", "Fin")}
        </div>
        <label className="flex flex-col justify-center gap-1 rounded-[14px] bg-white p-3 text-[#17231F]">
          <span className="flex items-center gap-1.5 text-[15px] font-bold">
            <svg aria-hidden="true" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2">
              <circle cx="12" cy="12" r="9" />
              <path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18" />
            </svg>
            {gmtOffset(form.timezone, now)}
          </span>
          <span className="sr-only">Zona horaria</span>
          <select
            value={form.timezone}
            onChange={(e) => setForm((f) => ({ ...f, timezone: e.target.value }))}
            className={`${CONTROL_BASE} h-11 border-0 px-1 text-[15px]`}
            aria-describedby={`${id}-tz`}
          >
            {zones.map((z) => (
              <option key={z.id} value={z.id}>
                {z.label}
              </option>
            ))}
          </select>
          <span id={`${id}-tz`} className="sr-only">
            Hora de {zoneCity}
          </span>
        </label>
      </div>
      <FieldError>{errors.time}</FieldError>
    </fieldset>
    </div>
  );
}

const KINDS: { value: LocationKind; label: string }[] = [
  { value: "in_person", label: "Presencial" },
  { value: "virtual", label: "Virtual" },
];

export function EventLocationFields({
  form,
  setForm,
  errors,
  cityName,
  places,
  compact = false,
}: Props & { cityName: string; places: { slug: string; name: string }[] | null }) {
  const placeId = useId();
  const domain = form.locationKind === "virtual" ? joinUrlDomain(form.joinUrl) : null;
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
      <legend className={compact ? "sr-only" : "mb-2 p-0 text-base"}>Dónde es</legend>
      <ChoiceButtons
        label="Dónde es"
        options={KINDS}
        value={form.locationKind}
        onChange={(k) => setForm((f) => setLocationKind(f, k))}
      />

      {form.locationKind === "in_person" ? (
        <>
          <TextField
            label="Nombre del sitio"
            optional
            placeholder="Ejemplo: Parque de los Deseos"
            value={form.venueName}
            maxLength={120}
            error={errors.venueName}
            onChange={(e) => setForm((f) => ({ ...f, venueName: e.target.value }))}
          />
          <TextField
            label="Dirección"
            placeholder="Calle, carrera y número, o cómo llegar"
            value={form.address}
            maxLength={200}
            autoComplete="street-address"
            error={errors.address}
            onChange={(e) => setForm((f) => ({ ...f, address: e.target.value }))}
          />
          {places && places.length > 0 ? (
            <div className="flex flex-col gap-2">
              <label htmlFor={placeId} className="text-base">
                ¿Es en un lugar de {cityName}? <span className="opacity-80">(opcional)</span>
              </label>
              <select
                id={placeId}
                value={form.placeSlug ?? ""}
                onChange={(e) => setForm((f) => ({ ...f, placeSlug: e.target.value || null }))}
                className={`${CONTROL} h-[52px]`}
              >
                <option value="">No, en otro sitio</option>
                {places.map((p) => (
                  <option key={p.slug} value={p.slug}>
                    {p.name}
                  </option>
                ))}
              </select>
              <Hint>Si eliges un lugar publicado, la página del evento enlaza a él.</Hint>
            </div>
          ) : null}
        </>
      ) : (
        <div className="flex flex-col gap-2">
          <TextField
            label="Enlace del evento"
            type="url"
            inputMode="url"
            required
            placeholder="https://"
            hint="Pega el enlace de Meet, Zoom, YouTube o la plataforma que uses. Debe empezar por https://"
            value={form.joinUrl}
            maxLength={500}
            autoComplete="off"
            error={errors.joinUrl}
            onChange={(e) => setForm((f) => ({ ...f, joinUrl: e.target.value }))}
          />
          {domain && !errors.joinUrl ? <Hint>Se abre en {domain}</Hint> : null}
        </div>
      )}
    </fieldset>
  );
}

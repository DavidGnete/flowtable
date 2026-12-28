"use client";

// Campos del editor de lugares y eventos (docs/diseno/5-publicar-lugar.png).
// Sirven sobre el color de la página (/publicar) y sobre fondo blanco (panel
// lateral "Editar"): toman la tinta y el papel de las variables CSS --ink y
// --paper del contenedor (ver `inkStyle`).

import { useId, type CSSProperties, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from "react";

import { TITLE_FONT } from "@/components/plataforma/fonts";
import { PAGE_THEMES } from "@/lib/plataforma/colors";
import type { PageColor } from "@/lib/plataforma/types";

/** Variables de color del editor: tinta (texto) y papel (fondo). */
export function inkStyle(ink: string, paper: string): CSSProperties {
  return { "--ink": ink, "--paper": paper, color: ink } as CSSProperties;
}

export const FOCUS = "focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-(--ink)";

/** Campo blanco sin tamaño de letra (para los que lo cambian). */
export const CONTROL_BASE =
  "w-full rounded-[14px] border-2 border-[#17231F]/20 bg-white text-[#17231F] " +
  "placeholder:text-[#5B6863] disabled:opacity-60 aria-invalid:border-[#B02C23] " +
  FOCUS;

export const CONTROL = `${CONTROL_BASE} px-3.5 text-[17px]`;

export function FieldError({ id, children }: { id?: string; children?: ReactNode }) {
  if (!children) return null;
  return (
    <p
      id={id}
      className="m-0 self-start rounded-[10px] bg-white px-2.5 py-1 text-[15px] leading-snug font-bold text-[#B02C23]"
    >
      {children}
    </p>
  );
}

export function Hint({ children, id }: { children: ReactNode; id?: string }) {
  return (
    <p id={id} className="m-0 text-[15px] leading-snug opacity-90">
      {children}
    </p>
  );
}

type TextProps = {
  label: string;
  hint?: ReactNode;
  error?: string;
  optional?: boolean;
} & Omit<InputHTMLAttributes<HTMLInputElement>, "className">;

export function TextField({ label, hint, error, optional, id, ...rest }: TextProps) {
  const auto = useId();
  const fid = id ?? auto;
  const describedBy = [hint ? `${fid}-h` : "", error ? `${fid}-e` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={fid} className="text-base">
        {label}
        {optional ? <span className="opacity-80"> (opcional)</span> : null}
      </label>
      {hint ? <Hint id={`${fid}-h`}>{hint}</Hint> : null}
      <input
        id={fid}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={`${CONTROL} h-[52px]`}
        {...rest}
      />
      <FieldError id={`${fid}-e`}>{error}</FieldError>
    </div>
  );
}

type AreaProps = {
  label: string;
  hint?: ReactNode;
  error?: string;
  /** Muestra "120 / 1000" bajo el campo. */
  max: number;
} & Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, "className" | "maxLength">;

export function TextArea({ label, hint, error, max, id, value, ...rest }: AreaProps) {
  const auto = useId();
  const fid = id ?? auto;
  const count = typeof value === "string" ? value.length : 0;
  const describedBy = [hint ? `${fid}-h` : "", `${fid}-c`, error ? `${fid}-e` : ""].filter(Boolean).join(" ");
  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={fid} className="text-base">
        {label}
      </label>
      {hint ? <Hint id={`${fid}-h`}>{hint}</Hint> : null}
      <textarea
        id={fid}
        rows={4}
        value={value}
        maxLength={max}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={`${CONTROL} min-h-[100px] resize-y py-3 leading-[1.4]`}
        {...rest}
      />
      <span id={`${fid}-c`} className="self-end text-[15px] opacity-80">
        {count} / {max}
      </span>
      <FieldError id={`${fid}-e`}>{error}</FieldError>
    </div>
  );
}

/** Nombre grande editable, subrayado (imagen 5). */
export function BigNameField({
  label,
  value,
  onChange,
  placeholder,
  max,
  error,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
  max: number;
  error?: string;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-base">
        {label}
      </label>
      <input
        id={id}
        type="text"
        value={value}
        maxLength={max}
        autoComplete="off"
        placeholder={placeholder}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-e` : undefined}
        onChange={(e) => onChange(e.target.value)}
        className={`${TITLE_FONT} w-full border-0 border-b-2 border-current bg-transparent px-0 pt-1 pb-2 text-[34px] leading-tight font-extrabold tracking-[-0.5px] text-inherit placeholder:text-current placeholder:opacity-55 md:text-[40px] ${FOCUS}`}
      />
      <FieldError id={`${id}-e`}>{error}</FieldError>
    </div>
  );
}

/** Botones de elección en rejilla de 2 (tipos de lugar, presencial o virtual). */
export function ChoiceButtons<T extends string>({
  label,
  options,
  value,
  onChange,
  columns = 2,
}: {
  label: string;
  options: { value: T; label: string; disabled?: boolean }[];
  value: T | null;
  onChange: (v: T) => void;
  columns?: 2 | 3 | 4;
}) {
  const cols = columns === 4 ? "grid-cols-2 sm:grid-cols-4" : columns === 3 ? "grid-cols-3" : "grid-cols-2";
  return (
    <div role="group" aria-label={label} className={`grid ${cols} gap-2`}>
      {options.map((o) => {
        const active = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={active}
            disabled={o.disabled}
            onClick={() => onChange(o.value)}
            className={`min-h-12 cursor-pointer rounded-[14px] border-2 border-(--ink) px-3 text-base font-bold disabled:cursor-not-allowed disabled:opacity-45 ${FOCUS} ${
              active ? "bg-(--ink) text-(--paper)" : "bg-transparent text-(--ink)"
            }`}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

const COLOR_NAMES: Record<PageColor, string> = {
  green: "Verde montaña",
  yellow: "Amarillo",
  wine: "Vino",
  blue: "Azul",
  sky: "Cielo",
};
const COLOR_ORDER: PageColor[] = ["green", "yellow", "wine", "blue", "sky"];

/** Círculos de color de la página (imagen 5). */
export function ColorPicker({
  label = "Color de tu página",
  value,
  onChange,
}: {
  label?: string;
  value: PageColor;
  onChange: (c: PageColor) => void;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-2.5">
      <span className="text-base" id={id}>
        {label}
      </span>
      <div role="group" aria-labelledby={id} className="flex flex-wrap gap-3">
        {COLOR_ORDER.map((c) => {
          const active = c === value;
          return (
            <button
              key={c}
              type="button"
              aria-label={COLOR_NAMES[c]}
              aria-pressed={active}
              title={COLOR_NAMES[c]}
              onClick={() => onChange(c)}
              className={`size-12 cursor-pointer rounded-full border-[3px] shadow-[inset_0_0_0_3px_var(--paper)] ${FOCUS} ${
                active ? "border-(--ink)" : "border-[#17231F]/15"
              }`}
              style={{ backgroundColor: PAGE_THEMES[c].bg }}
            />
          );
        })}
      </div>
    </div>
  );
}

/** Sección con título, para el panel lateral. */
export function Section({ title, children, id }: { title: string; children: ReactNode; id?: string }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <h3 id={id} className={`${TITLE_FONT} m-0 text-[22px] leading-tight font-bold`}>
        {title}
      </h3>
      {children}
    </section>
  );
}

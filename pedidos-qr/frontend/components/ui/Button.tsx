import type { ButtonHTMLAttributes } from "react";

import { buttonClasses, type ButtonSize, type ButtonVariant } from "./variants";

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  fullWidth?: boolean;
  /** Muestra un indicador, desactiva el botón y anuncia "Procesando". */
  loading?: boolean;
};

/**
 * Botón base. Dice lo que hace: "Pagar $62.000", no "Continuar".
 * Para un enlace con aspecto de botón: <Link className={buttonClasses()} />.
 */
export function Button({
  variant = "primary",
  size = "md",
  fullWidth,
  loading = false,
  className,
  disabled,
  type = "button",
  children,
  ...rest
}: Props) {
  return (
    <button
      type={type}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={buttonClasses({ variant, size, fullWidth, className })}
      {...rest}
    >
      {loading && (
        <span
          aria-hidden
          className="size-4 rounded-full border-2 border-current border-r-transparent motion-safe:animate-spin"
        />
      )}
      {children}
      {loading && <span className="sr-only">Procesando</span>}
    </button>
  );
}

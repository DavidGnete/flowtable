import type { HTMLAttributes } from "react";

import { cx } from "./variants";

type Props = HTMLAttributes<HTMLElement> & {
  as?: "div" | "section" | "article" | "li";
  /** none: el contenido maneja su espacio (listas). md: 16 px. lg: 24 px. */
  padding?: "none" | "md" | "lg";
  /** Resalta la tarjeta (pedido nuevo en caja) hasta que alguien la toque. */
  highlight?: boolean;
};

/** Superficie con borde suave y sombra mínima. */
export function Card({ as: Tag = "div", padding = "md", highlight, className, ...rest }: Props) {
  return (
    <Tag
      className={cx(
        "rounded-ui-lg border border-ui-border bg-ui-surface text-ui-text shadow-ui",
        padding === "md" && "p-4",
        padding === "lg" && "p-6",
        highlight && "ui-pulse border-p-new ring-2 ring-p-new",
        className,
      )}
      {...rest}
    />
  );
}

import type { ReactNode } from "react";

import { AlertIcon, CheckIcon, InfoIcon, OfflineIcon } from "./icons";
import { cx, noticeClasses, noticeRole, type NoticeTone } from "./variants";

const icons = { info: InfoIcon, success: CheckIcon, error: AlertIcon, offline: OfflineIcon };

type Props = {
  tone?: NoticeTone;
  /** Qué pasó, en una línea: "Tu banco rechazó el pago". */
  title: ReactNode;
  /** Qué hacer: "Intenta con otro medio". */
  children?: ReactNode;
  /** Botón o enlace opcional: "Reintentar". */
  action?: ReactNode;
  /** Fijo arriba de la pantalla (p. ej. sin conexión). */
  sticky?: boolean;
  className?: string;
};

/** Aviso con ícono y texto (nunca solo color). Errores y sin conexión usan role="alert". */
export function Notice({ tone = "info", title, children, action, sticky, className }: Props) {
  const Icon = icons[tone];
  return (
    <div
      role={noticeRole(tone)}
      className={cx(
        noticeClasses(tone),
        sticky && "sticky top-0 z-40 rounded-none border-x-0 border-t-0",
        className,
      )}
    >
      <Icon className="mt-0.5 shrink-0 text-(--notice-icon)" />
      <div className="min-w-0 flex-1">
        <p className="font-semibold">{title}</p>
        {children && <div className="mt-1 opacity-90">{children}</div>}
      </div>
      {action && <div className="shrink-0 self-center">{action}</div>}
    </div>
  );
}

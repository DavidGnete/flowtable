// IP del visitante para reenviarla a la API desde el servidor de Next. Sin
// esto, el límite de 120 peticiones por minuto por IP de la API se aplicaría a
// todo el sitio, porque cada fetch del servidor sale del contenedor web.
//
// En producción Caddy reemplaza X-Forwarded-For con la IP real
// (header_up X-Forwarded-For {remote_host}), así que la entrada de más a la
// derecha es la que puso el proxy de confianza.

import { isIP } from "node:net";

/**
 * La entrada más a la derecha de X-Forwarded-For, sin espacios, solo si es una
 * IPv4 o IPv6 válida. Cualquier otra cosa, o la cabecera ausente, da null.
 */
export function forwardedClientIP(header: string | null | undefined): string | null {
  if (!header) return null;
  const last = header.split(",").at(-1)?.trim() ?? "";
  if (last.length === 0 || last.length > 45) return null;
  return isIP(last) === 0 ? null : last;
}

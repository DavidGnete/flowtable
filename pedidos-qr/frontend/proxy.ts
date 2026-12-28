import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

// La IP del cliente no la elige el cliente (hallazgos A1 y H1 de seguridad).
//
// La API confía en el X-Forwarded-For que le llega desde Next
// (TRUSTED_PROXIES). Eso solo es seguro si quien está antes de Next lo
// reemplazó con la IP real:
//   - En producción, Caddy lo reemplaza siempre (deploy/caddy/Caddyfile,
//     `header_up X-Forwarded-For {remote_host}`): aquí no se toca.
//   - En desarrollo, Next es la entrada (`next dev` en :3000). El reenvío de
//     /api/* (rewrites de next.config.ts) pasa el X-Forwarded-For del
//     navegador tal cual, y Next solo pone la IP del socket cuando falta.
//     Cualquiera podía cambiarlo en cada petición y saltarse el límite por IP.
//     Se borra: el reenvío de /api/* llega sin él (la API usa la IP de Next) y
//     en las páginas Next vuelve a ponerlo con la IP del socket, que es la que
//     reenvían los fetch del servidor (lib/dev/server.ts).
const CLIENT_IP_HEADERS = ["x-forwarded-for", "x-real-ip", "forwarded"] as const;

export function proxy(request: NextRequest) {
  if (process.env.NODE_ENV === "production") return NextResponse.next();
  const headers = new Headers(request.headers);
  for (const name of CLIENT_IP_HEADERS) headers.delete(name);
  return NextResponse.next({ request: { headers } });
}

export const config = {
  // Todo menos los archivos estáticos de Next; incluye /api/*.
  matcher: ["/((?!_next/static|_next/image|favicon.ico).*)"],
};

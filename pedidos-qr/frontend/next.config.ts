import type { NextConfig } from "next";

// En desarrollo, /api/* se reenvía a la API en Go para trabajar bajo un solo
// dominio, como en producción (docs/ARQUITECTURA.md).
const apiURL = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
const isDev = process.env.NODE_ENV === "development";

// CSP sin nonces (guía de Next 16, "Without Nonces"). Lo esencial: nada de
// iframes ajenos (frame-ancestors), ni <object>, ni <base> o formularios
// hacia otros sitios. En producción además se fuerza https.
const csp = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${isDev ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' blob: data:",
  "font-src 'self'",
  "connect-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
  ...(isDev ? [] : ["upgrade-insecure-requests"]),
].join("; ");

const securityHeaders = [
  { key: "Content-Security-Policy", value: csp },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=()" },
];

// Las rutas del QR y del seguimiento llevan tokens: nunca se envían como Referer.
const tokenPathHeaders = [{ key: "Referrer-Policy", value: "no-referrer" }];

// 172.16.0.0/12 son 172.16 a 172.31: "172.*" incluiría IP públicas.
const privateRanges = [
  "192.168.*.*",
  "10.*.*.*",
  ...Array.from({ length: 16 }, (_, i) => `172.${16 + i}.*.*`),
];

const nextConfig: NextConfig = {
  poweredByHeader: false,
  cacheComponents: true,
  partialPrefetching: true,
  reactCompiler: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // Deja que un celular en la misma red local use el servidor de desarrollo
  // (WEB_BIND=0.0.0.0), y abrirlo como 127.0.0.1 en el propio equipo
  // (localhost ya está permitido). Solo aplica a `next dev`.
  allowedDevOrigins: ["127.0.0.1", ...privateRanges],
  async headers() {
    return [
      { source: "/:path*", headers: securityHeaders },
      { source: "/m/:path*", headers: tokenPathHeaders },
    ];
  },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiURL}/api/:path*` }];
  },
};

export default nextConfig;

# ---- dev: next dev; docker compose watch sincroniza los archivos ----
FROM node:24-alpine AS dev
WORKDIR /app
RUN corepack enable
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
ENV NEXT_TELEMETRY_DISABLED=1
EXPOSE 3000
CMD ["pnpm", "dev", "--hostname", "0.0.0.0"]

# ---- build: compila para producción ----
FROM dev AS build
# Next resuelve los rewrites de /api al compilar. En producción Caddy envía
# /api/* directo a la API; esto solo cubre las llamadas que pasen por Next.
ARG API_INTERNAL_URL=http://api:8080
ENV API_INTERNAL_URL=$API_INTERNAL_URL NODE_ENV=production
RUN pnpm build && pnpm prune --prod --ignore-scripts

# ---- prod: solo lo necesario para `next start`, usuario sin privilegios ----
# PENDIENTE: `docker build --target prod` sin probar (se detuvo la ola de infra).
# Comprobar pnpm prune --prod y next start con read_only + tmpfs .next/cache.
FROM node:24-alpine AS prod
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0
COPY --from=build /app/package.json /app/next.config.ts ./
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/public ./public
COPY --from=build --chown=node:node /app/.next ./.next
USER node
EXPOSE 3000
CMD ["node", "node_modules/next/dist/bin/next", "start"]

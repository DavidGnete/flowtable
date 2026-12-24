# Contexto de construcción: la raíz del repositorio (necesita db/migrations).

# ---- dev: compila al arrancar; docker compose watch sincroniza y reinicia ----
FROM golang:1.27-alpine AS dev
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY db/migrations /src/db/migrations
ENV MIGRATIONS_DIR=/src/db/migrations
CMD ["go", "run", "./cmd/api"]

# ---- build: binarios estáticos para producción ----
FROM dev AS build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ---- prod: sin shell, usuario sin privilegios ----
FROM gcr.io/distroless/static-debian12:nonroot AS prod
COPY --from=build /out/api /out/migrate /app/
COPY db/migrations /app/migrations
ENV MIGRATIONS_DIR=/app/migrations
EXPOSE 8080
ENTRYPOINT ["/app/api"]

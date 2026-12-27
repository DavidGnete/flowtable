---
name: plataforma
description: Reglas, contratos y dueños de archivos de la plataforma nacional de lugares (fases N1 a N7 de docs/FASES-PLATAFORMA.md). Úsala siempre que trabajes en la plataforma, como coordinador o como agente de una tarea.
---

# Plataforma nacional de lugares: reglas para agentes

Código en `pedidos-qr/` (la raíz git es `pedidos-qr-kit/`, rama `plataforma`).
Antes de escribir código lee, en este orden:

1. `pedidos-qr/CLAUDE.md`: las 17 reglas que no se rompen.
2. `pedidos-qr/docs/PLATAFORMA.md`: qué es, planes, rutas, datos, estados.
3. `pedidos-qr/docs/ARQUITECTURA-PLATAFORMA.md`: módulos y decisiones cerradas.
4. `pedidos-qr/docs/FASES-PLATAFORMA.md`: la fase en curso y su criterio.
5. `pedidos-qr/docs/diseno/DISENO.md` y las imágenes de `docs/diseno/` que nombre
   tu tarea. **Las imágenes mandan.** `docs/diseno/codigo/*.html` sirve para copiar
   medidas, colores e ilustraciones SVG; nunca es código de la app.
6. `contracts.md` (esta carpeta): rutas, formas JSON y reglas. **Fuente de verdad
   entre agentes.**
7. `agents.md` (esta carpeta): quién es dueño de qué archivos.

## Reglas para todos los agentes

1. **Respeta la propiedad de archivos** de `agents.md`. Si necesitas cambiar un
   archivo ajeno, no lo toques: anótalo en tu informe final.
2. **No crees migraciones** ni agregues dependencias (`go get`, `pnpm add`). Si
   falta algo, repórtalo. Las migraciones las escribe el coordinador.
3. **No hagas git.** El usuario hace los commits.
4. **No rompas el menú digital.** El catálogo por QR (`/m/...`), el panel, la caja y
   los pedidos deben seguir igual. Sus pruebas siguen en verde (regla 16).
5. **Ninguna ciudad ni tipo de lugar tiene código propio** (reglas 10 y 15): nada de
   `if city == "medellin"` ni `if type == "hotel"`. Todo sale de los datos.
6. **Los límites los aplica el servidor** (regla 12) y salen de `limits` del lugar.
7. Toda tabla con RLS se consulta respetando sus políticas. Lo público se lee sin
   `WithTenant` gracias a las políticas `public_read_published`; escribir datos de
   un lugar siempre va dentro de `db.WithTenant`.
8. Errores HTTP con `httpx.WriteError(w, status, CODE, mensaje)`, mensaje en español.
9. Textos de interfaz en español de Colombia, con "tú". Código en inglés.
10. **Datos ficticios** en pruebas y ejemplos. Nunca secretos en código, logs,
    salida de pruebas ni el chat. Nunca imprimas valores de `.env`.
11. Cada cambio de lógica trae su prueba. Pruebas de integración con
    `dbtest.AppPool(t)` / `dbtest.AdminPool(t)`, con sus propios datos (slugs
    `test-<uuid>`) y limpieza en `t.Cleanup`. La base de pruebas es compartida: no
    borres datos que no creaste.
12. El nombre de la plataforma no está decidido: vive en una sola variable
    (`NEXT_PUBLIC_PLATFORM_NAME`, por defecto `[Nombre]`).

## Comandos (desde `pedidos-qr/`)

En PowerShell, primero recarga el PATH:
`$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`

- `make sqlc` · `make test-go` · `make test-web` · `make lint` · `make smoke`.
- Una sola prueba de Go: carga las variables `TEST_*` de `.env` (sin mostrarlas) y
  corre `go test ./internal/<paquete>/ -run <Nombre> -count=1` desde `backend/`.
- La app de desarrollo (`make dev`) la maneja el coordinador. No levantes otra en
  los puertos 3000 u 8080; si necesitas ver pantallas, usa otro puerto y apágalo.

## Definición de terminado (de cada agente)

- Backend: `go build ./...`, `go vet ./...`, `golangci-lint run` y `make test-go` en verde.
- Frontend: `pnpm lint`, `pnpm typecheck` y `pnpm test` en verde.
- Cumple `contracts.md` al pie de la letra; si te desviaste, explícalo.
- Informe final corto en español: qué hiciste, qué probaste, qué quedó pendiente,
  desviaciones del contrato y archivos ajenos que necesitan cambio.

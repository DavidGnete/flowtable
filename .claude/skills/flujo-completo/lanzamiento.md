# Prioridad actual (decisión del usuario, 2026-12-24)

Primero la **app completa**; seguridad, login, Wompi y AWS quedan para después
(lo ya hecho de esas olas se conserva). Ola "app completa":

| Agente | Qué | Dueño de |
|---|---|---|
| `branding` | Logo y portada del local (`logoKey`, `coverKey` del tema, DISENO.md) | `backend/internal/tenant/theme/**`, `backend/internal/tenant/admin_theme.go` (+ pruebas), `frontend/lib/theme/**`, `frontend/components/panel/DesignScreen.tsx`, `frontend/app/(panel)/panel/[slug]/diseno/**`, `frontend/components/catalog/CatalogView.tsx` (solo el encabezado), `frontend/components/tracking/**` (solo el encabezado) |
| `onboarding` | Guía paso a paso para un local nuevo (meta: funcionando en < 30 min sin ayuda) | `frontend/app/(panel)/panel/[slug]/empezar/**` (nuevo), `frontend/components/panel/onboarding/**` (nuevo), `frontend/components/panel/HomeScreen.tsx`, `frontend/components/panel/StoresScreen.tsx`, `frontend/lib/panel/onboarding*.ts` (nuevo) |
| `visual-qa` (después) | Capturas de todas las pantallas en celular y computador y corrección de lo que se vea mal | se asigna al terminar los dos anteriores |

Sin migraciones nuevas: el logo y la portada viven en `stores.theme` (jsonb).

# Plan hacia internet (pasos 1 a 6)

Base: commit `7c2f2ab` (fase 2, flujo completo sin login). El coordinador
(sesión principal) integra cada ola: `make test`, `make lint`, `make smoke`
y prueba manual. Las reglas de `SKILL.md` siguen vigentes para todos.

| Paso | Qué | Quién | Ola |
|---|---|---|---|
| 1 | Prueba a mano del flujo (navegador + celular) | el usuario | 1 |
| 2 | Pasada de diseño en todas las pantallas | `design-panel`, `design-cliente` | 1 |
| 3 | Pago en línea con Wompi (sandbox) | `wompi-docs` (ola 1), `payments-backend`, `payments-web` (ola 2) | 1–2 |
| 4 | Login, roles y equipo (reemplaza el modo sin login) | `auth-backend`, `auth-web` | 2 |
| 5 | Revisión de seguridad | `security-baseline` (ola 1), `security-final` (ola 3, sesión sin contexto) | 1, 3 |
| 6 | AWS piloto con Terraform (sin `apply` sin aprobación) | `infra` | 1, ajustes en 3 |

## Ola 1 (en paralelo, sin archivos compartidos)

### `design-panel`
- Dueño de: `frontend/app/(panel)/**`, `frontend/components/panel/**`,
  `frontend/lib/panel/**` (solo lo visual; no cambies la lógica probada sin
  actualizar su prueba).
- Adopta `frontend/components/ui/**` y la clase `ui-panel` según
  `docs/SISTEMA-VISUAL.md` y las recomendaciones por pantalla del agente
  `design` (abajo). Borra `components/panel/ui.tsx` al terminar de migrar.
- Puede **agregar** piezas a `components/ui/**` si faltan (avísalo en el informe;
  `design-cliente` también puede agregar: no edites una pieza que no creaste
  en esta ola, crea una nueva).

### `design-cliente`
- Dueño de: `frontend/app/(cliente)/**`, `frontend/components/catalog/**`,
  `frontend/components/tracking/**`, `frontend/lib/orders/**` (solo visual).
- Adopta `components/ui/**` con `ui-cliente` + `themeStyle`, respetando la
  marca de cada local.

### `wompi-docs`
- Dueño de: `docs/WOMPI.md` (nuevo). Solo lectura del resto.
- Consulta la documentación vigente de Wompi (docs.wompi.co): checkout web
  (widget o redirección), firma de integridad, eventos (webhook) y su firma,
  consulta de transacciones, sandbox y datos de prueba, URLs de producción y
  sandbox, qué llaves hacen falta. Cita la URL de cada dato.
- Señala todo lo que contradiga `docs/ARQUITECTURA.md` (sección Pagos).
- Propón los contratos de la ola 2 en `docs/WOMPI.md`: rutas, tablas o
  columnas nuevas (el coordinador escribe la migración), eventos y pantallas.

### `security-baseline`
- Dueño de: `docs/SEGURIDAD-HALLAZGOS.md` (nuevo). **No cambia código.**
- Revisa el repositorio actual contra las 11 reglas de `CLAUDE.md` y la
  sección Seguridad de `ARQUITECTURA.md` (consultas fuera de WithTenant,
  IDs de local del cliente, precios del navegador, secretos en logs, rutas
  sin control, falta de límites, subida de imágenes, SSE, cabeceras HTTP).
  Hallazgos por gravedad con archivo, línea, cómo explotarlo y arreglo
  propuesto. Lo que dependa del login o de Wompi va en una sección aparte.

### `infra`
- Dueño de: `infra/**`, `deploy/**`, `docs/OPERACION.md`,
  `.github/workflows/deploy.yml` (nuevo), y en `backend/Dockerfile` y
  `frontend/Dockerfile` **solo agregar** etapas de producción (no cambies `dev`).
- Piloto de `ARQUITECTURA.md` (sección AWS): EC2 con Docker Compose (proxy con
  TLS, API, Next.js), RDS PostgreSQL con copias, S3 + CloudFront para
  imágenes, Secrets Manager, CloudWatch, ECR, GitHub Actions con OIDC, alertas
  y presupuesto. Estado remoto de Terraform. Estimado de costo mensual.
- **Nunca** `terraform apply`, nunca credenciales reales. `terraform fmt` y
  `terraform validate` con la imagen de Docker `hashicorp/terraform`.

## Ola 2 (cuando termine la ola 1; contratos los fija el coordinador)
`payments-backend`, `payments-web`, `auth-backend`, `auth-web`.
Requiere: dependencia `golang.org/x/crypto` (argon2id) aprobada por el usuario,
llaves de sandbox de Wompi puestas por el usuario en `.env` y un túnel HTTPS
para recibir webhooks en local.

## Ola 3
`security-final` (sesión nueva, sin contexto), correcciones aprobadas por el
usuario, `terraform plan` con la cuenta de AWS del usuario.

## Recomendaciones del agente `design` por pantalla (para la ola 1)
Ver su informe resumido en `docs/SISTEMA-VISUAL.md`. En corto:
- Panel: `ui-panel` en el layout; `PageHeader`; `Switch size="lg"` para
  abierto/cerrado; caja con `Badge`/`StatusBadge`, `Card highlight` para
  pedidos nuevos, `Button size="xl" fullWidth` para avanzar, cancelar en
  `Dialog`; `Notice tone="offline" sticky`; formularios con `Input`
  (`prefix="$"`, `suffix="%"`), `ChoiceGroup`, `EmptyState` cuando no hay datos.
- Cliente: `ui-cliente` junto a `themeStyle`; checkout con `Input`,
  `ChoiceGroup` y `Button size="lg" fullWidth`; `Notice`/`EmptyState` en vez
  de `div role="status"`; seguimiento con número grande y "qué sigue" en `Card`.

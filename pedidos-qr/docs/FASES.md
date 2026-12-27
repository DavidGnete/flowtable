# Fases de construcción

> **Nota (27 de diciembre de 2026):** Wompi y el pago en línea quedaron descartados. El menú digital cobra en caja o por transferencia directa al local, y una persona del local confirma el pago. Las secciones de pasarela y webhooks de este documento son históricas: no se construyen.

Copia un prompt a la vez en Claude Code. No pases a la siguiente fase hasta cumplir el criterio de aceptación, y haz un commit al cerrar cada una. Usa el modo de plan al comenzar cada fase.

## Fase 0. Base del proyecto
```
Lee CLAUDE.md y todos los archivos de docs/. Implementa la fase 0:
monorepo con backend Go y frontend Next.js, Docker Compose con PostgreSQL,
Makefile con los comandos de CLAUDE.md, .env.example, configuración por
variables de entorno, linters y GitHub Actions con pruebas.
Crea los dos roles de base de datos (migraciones y app_api) en el arranque
local, aplica db/migrations/00001_init.sql y configura sqlc.
Implementa WithTenant y una prueba de integración con dos locales que
demuestre que uno no puede leer ni escribir datos del otro.
Preséntame el plan antes de escribir código.
```
**Listo cuando:** `make dev` levanta todo con un comando y la prueba de aislamiento pasa.

## Fase 1. Catálogo visible desde el QR
```
Implementa la fase 1: make seed con tres locales ficticios (una pizzería con
preset horno, un bar con preset barra y una papelería con preset vitrina, sin
mesas, propina ni preparación), GET /api/public/catalog/{qrToken} y las
pantallas de catálogo y de producto según docs/DISENO.md, con los tres
layouts, el tema aplicado en el servidor y los estados de QR inválido,
local cerrado y catálogo vacío. El carrito vive en el navegador, separado por
token de QR. Todavía no se crean pedidos.
```
**Listo cuando:** abres los tres QR en tu celular y se ven como tres negocios distintos, sin código especial para ninguno.

## Fase 2. Pedido con pago en caja y tablero
```
Implementa la fase 2: login con sesión y roles, POST /api/public/orders con
idempotencia y totales calculados en el servidor, máquina de estados, pago
en caja, vencimiento a los 20 minutos, tablero de caja con SSE y seguimiento
del cliente. Sigue las secciones Estados, Cálculo de totales y Tiempo real
de docs/ARQUITECTURA.md. Prueba: totales con opciones y varias tarifas,
local sin preparación, doble envío
con la misma llave, producto agotado, transiciones inválidas y reconexión.
```
**Listo cuando:** pides desde el celular, aparece en la caja en menos de 2 segundos con su mesa, y al marcarlo listo el celular se actualiza.

## Fase 3. Pago en línea
```
Implementa la fase 3 con Wompi en sandbox. Primero consulta la documentación
vigente en docs.wompi.co sobre checkout web, firma de integridad, eventos y
consulta de transacciones, y dime si algo contradice docs/ARQUITECTURA.md.
Luego implementa la interfaz Provider, el cifrado de secretos, el webhook,
la conciliación y las pantallas de confirmación y rechazo.
Prueba: firma inválida, evento repetido, evento simultáneo con conciliación,
monto distinto, pago tardío, dos pagos aprobados y pedido cancelado.
No me pidas llaves en el chat: las pondré yo en .env.
```
**Listo cuando:** un pago de prueba llega a caja como "Pagado" y reenviar el mismo evento no duplica nada. Para recibir webhooks en local necesitas un túnel HTTPS.

## Fase 4. Autoservicio del dueño
```
Implementa la fase 4: panel de catálogo (categorías, productos, opciones, fotos,
orden, disponible), puntos con PDF de QR imprimible, diseño con vista previa y
validación de contraste, conexión de pasarela paso a paso, equipo con
invitaciones y ventas del día en la zona horaria del local.
Prueba los permisos: un cajero no puede cambiar precios, diseño ni pagos.
```
**Listo cuando:** alguien que no conoce el proyecto deja un local funcionando en menos de 30 minutos sin tu ayuda.

## Fase 5. Revisión de seguridad
```
Actúa como revisor de seguridad y no cambies código todavía. Revisa el
repositorio contra las 11 reglas de CLAUDE.md y la sección Seguridad de
docs/ARQUITECTURA.md. Busca: consultas fuera de WithTenant, IDs de local
tomados del cliente, precios confiados al navegador, secretos en logs,
rutas sin control de rol y falta de límites. Entrega los hallazgos por
gravedad, con archivo, línea y cómo explotarlos. Corrige cuando yo apruebe.
```
**Listo cuando:** no quedan hallazgos altos ni medios. Hazlo en una sesión nueva, para que revise sin el contexto de quien escribió el código.

## Fase 6. AWS y piloto
```
Implementa la fase 6: infraestructura de piloto de docs/ARQUITECTURA.md con
Terraform, estado remoto, imágenes en ECR, despliegue con GitHub Actions y
OIDC, copias de RDS, alertas y presupuesto. Muéstrame terraform plan y un
estimado de costo mensual; no ejecutes apply sin mi aprobación.
Escribe docs/OPERACION.md: desplegar, volver atrás, restaurar una copia y
qué hacer si un cliente pagó y el pedido no aparece.
```
**Listo cuando:** restauraste una copia de la base al menos una vez y un local real recibió pedidos pagados un día completo.

## Después del piloto
Decide con lo que pidan los locales: facturación electrónica con un proveedor autorizado, impresión de comandas, Mercado Pago, varias sedes, dividir cuenta, inventario y código de barras para tiendas, cobro automático de la mensualidad.

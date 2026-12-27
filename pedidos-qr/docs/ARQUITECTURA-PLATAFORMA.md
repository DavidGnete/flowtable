# Arquitectura aprobada

## Decisiones cerradas

- **Un solo repositorio:** la plataforma se construye en el mismo repositorio y carpeta del menú digital, en la rama `plataforma`. La rama principal conserva el menú que ya funciona.
- **Un solo backend en Go, dividido en módulos.** El menú digital es un módulo, no un servicio aparte.
- **Fotos en Amazon S3, entregadas por CloudFront.** No se usa Cloudinary. La API valida y reduce cada foto al subirla. La base de datos guarda solo la referencia.
- Capturas de pago y otros archivos privados nunca quedan en una dirección pública.

## Piezas

| Pieza | Función |
|---|---|
| Next.js | Todas las pantallas: públicas, cliente del QR, panel y administración |
| API en Go | Módulos de lugares, menú y pedidos, chat y visitas, cuentas |
| PostgreSQL | Todos los datos. En internet, en RDS con copias |
| S3 y CloudFront | Fotos, HTTPS y entrega rápida |
| SES | Recuperar contraseña y avisos de mensajes |
| Proveedor de mapas | Mapa y direcciones, detrás de una interfaz para poder cambiarlo |
| Google | Inicio de sesión opcional |
| GitHub | Código, pruebas y despliegue |
| CloudWatch y presupuesto de AWS | Fallas y alertas de gasto |

## Carpetas (guía; se ajusta al código real en N1)

```
backend/internal/
  menu/ order/ payment/ realtime/   ya existen
  place/ city/ event/               lugares
  chat/ visit/                      mensajes y visitas
  auth/ admin/                      cuentas
frontend/app/
  (publico)/ (cliente)/ (panel)/ (admin)/
db/migrations/   infra/   docs/
```

## Reglas

- Un módulo usa a otro por sus funciones, no leyendo sus tablas directamente.
- El chat reutiliza el tiempo real (SSE) de la caja.
- El mapa interactivo carga solo cuando la persona lo toca, y tiene un tope de gasto.
- Cada fase termina con todas las pruebas del menú en verde.
- En local, las fotos usan el almacenamiento actual con la misma interfaz que S3.

## Cuándo entra cada servicio

GitHub y Docker, ya. Mapas en N1. Google y correo en N5; en local, un buzón de prueba. EC2, RDS, S3, CloudFront y alertas en N7.

## Riesgos aceptados

- Al inicio hay un solo servidor: si cae, cae todo, incluida la caja. Se pasa a dos cuando haya más clientes.
- El mapa es el costo que más puede crecer.

## Lo que no se usa todavía

Microservicios, Kubernetes, Redis ni aplicación móvil.

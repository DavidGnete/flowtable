# Estado del proyecto y fases que faltan

Corte: 27 de diciembre de 2026 · Último commit: `da5a86e` (pago por transferencia)

Para el detalle de cómo se usa la app hoy, mira [COMO-FUNCIONA.md](COMO-FUNCIONA.md).
Este documento responde dos preguntas: **qué está construido** y **qué falta para
salir con un local real**.

---

## 1. Resumen en 30 segundos

- El **flujo completo funciona de punta a punta** en tu computador: el dueño crea su
  local, sube su carta e imprime sus QR; el cliente escanea, pide y paga (en caja o por
  transferencia); la caja ve el pedido en menos de 2 segundos y el cliente sigue su
  estado en vivo.
- **Probado a fondo:**
  - 11 paquetes de pruebas en Go;
  - 281 pruebas del frontend;
  - una prueba de humo con 81 verificaciones contra la app real;
  - pruebas de carga hasta 1.600 usuarios simultáneos;
  - dos revisiones de seguridad.
- **Falta para un piloto real:** inicio de sesión por local, revisión de seguridad final
  y publicar en internet (AWS). El pago en línea con Wompi queda opcional.

---

## 2. Lo que está construido

### Fases cerradas

| Fase | Qué incluye | Commit |
|---|---|---|
| **0. Base** | Monorepo Go + Next.js, Docker Compose, Postgres con aislamiento entre locales (RLS), Makefile, CI | `4627c68` |
| **1. Catálogo por QR** | Catálogo desde el QR con tres estilos de negocio, temas por local, estados de QR inválido, local cerrado y catálogo vacío | `bf749d2` |
| **2. Flujo completo sin login** | Panel del dueño, pedidos, caja en tiempo real y seguimiento del cliente | `7c2f2ab` |
| **Autoservicio del dueño** (antes fase 4, sin la parte de equipo) | Guía para locales nuevos, catálogo con fotos y opciones, puntos QR imprimibles, diseño con logo y portada | `38f5347` |
| **Pruebas de carga** | Programa propio (`make load-capacity`, `make load-abuse`) y resultados documentados | `38f5347` |
| **Pago por transferencia** (fase nueva) | Bancolombia, Nequi y Nu con captura opcional, más el endurecimiento de seguridad | `da5a86e` |

### Por pantalla

**Dueño (panel)**
- **Mis locales** y la **guía de 5 pasos**: negocio, productos, puntos, estilo y abrir.
- **Inicio**: abrir o cerrar el local y ver un resumen.
- **Catálogo**:
  - categorías y productos con foto;
  - opciones (tamaño, adiciones);
  - marca +18;
  - agotado, orden y archivar.
- **Puntos QR**: mesas, barra o mostrador; descargar, imprimir y probar.
- **Diseño**: color, estilo, logo y portada, con vista previa en un celular.
- **Ajustes**: impuesto incluido, propina, preparación y **Cómo te pagan** (caja o
  transferencia, hasta 5 cuentas con QR).
- **Caja en vivo**:
  - pedidos al instante, con sonido;
  - insignias de pago y miniatura de la captura con aviso de captura igual o parecida;
  - Pago recibido, No llegó y Preparar sin pago;
  - cancelar con motivo y descartar pendientes;
  - reconexión automática.

**Cliente (celular, sin instalar nada)**
- Catálogo con la marca del local, producto con opciones, carrito y checkout.
- Pago en caja o por transferencia: ve las cuentas con botones Copiar, toca "Ya pagué" y
  puede subir la captura.
- Seguimiento en vivo (Pagar → Recibido → Preparando → Listo → Entregado) y "Mis pedidos".

### Reglas que ya cumple
- Un local nunca ve ni toca datos de otro (lo garantiza la base de datos y está probado).
- El servidor calcula todos los precios; el celular solo manda productos y cantidades.
- **Solo una persona del local confirma un pago.** La captura del cliente no confirma nada.
- Los pedidos sin pagar vencen a los 20 minutos. Con "Ya pagué", el pedido espera a la
  caja hasta 2 horas.
- Topes contra abuso:
  - pedidos por IP, por punto QR y por local;
  - conexiones en vivo;
  - subidas de fotos y capturas;
  - "Ya pagué" por pedido.
- Privacidad:
  - el seguimiento caduca a los 7 días;
  - los nombres de clientes se borran a los 90 días;
  - las capturas son privadas y se borran a los 30 días.

### Calidad y rendimiento
| Prueba | Resultado |
|---|---|
| Pruebas de Go (`make test-go`) | 11 paquetes en verde |
| Pruebas web (`make test-web`) | 281 en verde |
| Lint (`make lint`) | Limpio |
| Prueba de humo (`make smoke`) | 81 ok · 0 fallidos |
| Carga (laptop de 16 núcleos) | Cómodo hasta **800 usuarios simultáneos** (~69 pedidos por segundo), sin pedidos perdidos ni duplicados. Ver [PRUEBAS-DE-CARGA.md](PRUEBAS-DE-CARGA.md) |
| Abuso (inundaciones, basura, reenvíos) | 9 de 9 controles pasan |

### Seguridad
- **Primera revisión** ([SEGURIDAD-HALLAZGOS.md](SEGURIDAD-HALLAZGOS.md)): se
  corrigieron los hallazgos altos y medios, entre ellos:
  - el límite por IP;
  - el modo sin login bloqueado en producción;
  - los cupos de conexiones;
  - las bombas de descompresión;
  - las cabeceras de seguridad;
  - el CSRF.
- **Segunda revisión** (pago por transferencia): no hubo hallazgos altos. El medio
  ("Ya pagué" falsos que bloqueaban el local) y los 5 bajos ya están corregidos y probados.

---

## 3. Lo que falta, en orden

### Fase A · Inicio de sesión por local ← **siguiente**
Hoy el panel funciona sin login, **solo en desarrollo**. La app se niega a arrancar así en
producción.
- Registro e inicio de sesión del dueño, con sesión segura por cookie y contraseñas
  guardadas con un algoritmo seguro. Necesita agregar la librería `golang.org/x/crypto`,
  que requiere tu aprobación.
- Roles **dueño** y **cajero**: el cajero usa la Caja, pero no cambia precios, diseño ni
  cuentas de pago.
- Equipo: invitar cajeros a un local.
- Recuperar contraseña.
- Quitar el modo sin login (`PANEL_DEV_MODE`). Los handlers ya están preparados: solo
  cambia cómo se identifica el local.
- **Listo cuando:** el dueño entra con su cuenta, invita a un cajero, y el cajero no
  puede tocar precios, diseño ni pagos.

### Fase B · Revisión de seguridad final
- Revisión completa en una sesión nueva, sin el contexto de quien escribió el código,
  contra las 11 reglas de `CLAUDE.md`. Esta vez incluye el login.
- Pendientes conocidos para esta fase:
  - **cuotas por local** (B2): máximo de puntos QR, fotos y disco;
  - DNS rebinding del modo dev (B5): desaparece con el login;
  - **política de privacidad** y aviso de tratamiento de datos (Ley 1581);
  - confirmar que `LOAD_TEST` y `PANEL_DEV_MODE` no pueden activarse en producción
    (ya está bloqueado; falta la verificación final).
- **Listo cuando:** no quedan hallazgos altos ni medios.

### Fase C · AWS y piloto
- Infraestructura con Terraform (la base ya está en `infra/` y `deploy/`, sin aplicar):
  - base de datos con copias de seguridad;
  - almacenamiento de fotos y capturas;
  - HTTPS con dominio propio;
  - alertas y presupuesto.
- Despliegue automático con GitHub Actions.
- `docs/OPERACION.md`: cómo desplegar, volver atrás, restaurar una copia y qué hacer si
  un cliente pagó y el pedido no aparece.
- **No se ejecuta nada en AWS sin tu aprobación** (primero el plan y el costo mensual).
- **Listo cuando:** restauraste una copia de la base al menos una vez y un local real
  recibió pedidos un día completo.

### Opcional · Pago en línea con Wompi
- El plan y la verificación de la documentación ya están en [WOMPI.md](WOMPI.md).
- La transferencia ya cubre el pago desde el celular. Wompi agrega tarjeta y PSE con
  confirmación automática, pero cada local necesita su propia cuenta de Wompi.

### Después del piloto (según lo que pidan los locales)
- Ventas del día e historial o reportes.
- Facturación electrónica con un proveedor autorizado.
- Impresión de comandas en cocina.
- Varias sedes por negocio.
- Dividir la cuenta.
- Inventario y código de barras para tiendas.
- Cobro automático de la mensualidad a los locales.

---

## 4. Detalles pendientes pequeños

| Detalle | Cuándo |
|---|---|
| Probar el botón **Copiar** en un celular real (en las pruebas automáticas no se puede) | Próxima prueba en celular |
| La caja no muestra la hora exacta del "Ya pagué", así que el botón de descartar no puede contar exacto los de más de 30 minutos | Con el login o antes del piloto |
| Si un pedido vencido se paga después, el celular del cliente se entera solo al recargar | Antes del piloto |
| La Caja vacía no avisa si el local está cerrado | Antes del piloto |
| La base de desarrollo tiene **locales de prueba** ("Smoke…", "Prueba…", "carga-…"); se pueden borrar o reiniciar la base | Cuando quieras |

## 5. Para probar en el celular

El celular y el computador deben estar en la **misma red privada** (tu casa o el punto de
acceso de tu celular). En redes públicas, como la de un centro comercial, los dispositivos
no se ven entre sí. Además, en esas redes no conviene dejar el panel sin login abierto:
usa `WEB_BIND=127.0.0.1`. Si cambia la IP del computador, actualiza `PUBLIC_BASE_URL`,
reinicia `make dev` y vuelve a descargar los QR.

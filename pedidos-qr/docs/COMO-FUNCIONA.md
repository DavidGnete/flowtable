# Cómo funciona la app hoy

Estado al 25 de diciembre de 2026. Esta guía describe lo que la app **hace hoy**: pago en caja o por transferencia, sin inicio de sesión, sin pasarela de pagos en línea y solo en tu computador. Lo que falta está al final.

## 1. La idea en una frase

Un local (restaurante, bar, papelería, cualquier tienda) sube sus productos en el **panel**. Pega códigos QR en sus mesas o en el mostrador. El cliente escanea el QR, ve el catálogo con la marca del local, pide desde el celular y sigue su pedido en vivo. El pedido aparece al instante en la **Caja** del local con su origen: Mesa 3, Barra o Mostrador.

## 2. Cómo arrancarla

Desde `pedidos-qr/`, en PowerShell:

```powershell
make dev      # base de datos, API y web; déjalo corriendo
make seed     # en otra terminal: crea los 3 locales de ejemplo e imprime sus enlaces y un QR
```

- **Computador:** http://localhost:3000/panel
- **Celular:** conéctalo al **mismo Wi-Fi** y usa la IP del computador: `http://192.168.6.175:3000/...` (`make dev` detecta la IP y la deja en `.env.dev`). Si el celular no carga, permite el puerto 3000 en el Firewall de Windows para redes privadas.
- Para escanear con el celular, usa el QR que imprime `make seed` o los de la pantalla **Puntos QR** del panel.

Otros comandos útiles:

| Comando | Para qué |
|---|---|
| `make seed ARGS="close pizzeria"` / `ARGS="open pizzeria"` | Cierra o abre un local de ejemplo (también `bar`, `papeleria`) |
| `make seed ARGS=empty` | Crea un local vacío, sin productos |
| `make smoke` | Recorre el flujo completo de forma automática (48 pasos) |
| `make test` · `make lint` | Pruebas y revisión de código |

> El panel sin inicio de sesión solo funciona en desarrollo (`PANEL_DEV_MODE=true` en `.env`, con `APP_ENV=development`). La configuración lo **impide** en producción.

## 3. Enlaces

| Qué | Enlace |
|---|---|
| Panel: mis locales | http://localhost:3000/panel |
| Inicio de un local | http://localhost:3000/panel/demo-pizzeria |
| Caja | http://localhost:3000/panel/demo-pizzeria/caja |
| Catálogo | http://localhost:3000/panel/demo-pizzeria/catalogo |
| Puntos QR / imprimir | http://localhost:3000/panel/demo-pizzeria/qr · `/qr/imprimir` |
| Diseño | http://localhost:3000/panel/demo-pizzeria/diseno |
| Ajustes | http://localhost:3000/panel/demo-pizzeria/ajustes |
| Guía para locales nuevos | http://localhost:3000/panel/demo-pizzeria/empezar |
| Catálogo cliente: Pizzería "Horno del Barrio" | http://localhost:3000/m/q72nsdhXX4pJi3THmb4YPA |
| Catálogo cliente: Bar "La Esquina Verde" (mesa) | http://localhost:3000/m/FCz12UIKktE1cUAid4AfwQ |
| Catálogo cliente: Bar (barra) | http://localhost:3000/m/INBStUj_GliKLTPwSLqGyg |
| Catálogo cliente: Papelería "El Lápiz" | http://localhost:3000/m/kjWDytcd76pP4WH1cS5FTA |
| Sistema visual (todos los componentes) | http://localhost:3000/diseno-sistema |

Los otros locales se llaman `demo-bar` y `demo-papeleria`: cambia `demo-pizzeria` en los enlaces del panel. En el celular, cambia `localhost` por `192.168.6.175`.

## 4. El flujo completo, paso a paso

```
Dueño crea el local → sube productos → crea puntos QR → ajusta diseño → abre el local
        ↓
Cliente escanea QR → ve catálogo → arma pedido → confirma → pantalla de seguimiento
        ↓
Caja recibe el pedido al instante → confirma pago → prepara → listo → entregado
        ↓
El celular del cliente se actualiza solo en cada paso
```

### Del lado del dueño (panel)

1. **Mis locales** (`/panel`): lista tus locales y tiene el formulario para crear uno nuevo. Al crearlo, entras directo a la guía.
2. **Guía `empezar`**: 5 pasos, con ejemplos según el tipo de negocio.
   - Negocio: nombre y tipo.
   - Productos: los primeros, con ejemplos como "Pizza margarita" o "Cuaderno argollado".
   - "¿Dónde piden tus clientes?": mesas, barra o mostrador, con la opción más común ya elegida.
   - Estilo: color, logo y portada.
   - Abrir: muestra un QR grande para hacer un pedido de prueba con tu celular.

   Puedes saltar pasos; los saltados se ven distintos de los pendientes y de los listos. Mientras falten pasos, **Inicio** muestra "Termina de configurar tu local · 3 de 5".
3. **Inicio**: interruptor **Local abierto / Cerrado**, resumen del local y accesos a cada sección.
4. **Catálogo**:
   - Categorías y productos con foto, precio y descripción.
   - Opciones, por ejemplo tamaño o adiciones, con mínimo y máximo.
   - Marca **+18**: la Caja ve la insignia "Verificar edad" en ese pedido.
   - Disponible / **agotado**, orden con ↑↓, y archivar.
5. **Puntos QR**: un QR por mesa, barra o mostrador, además del QR general del local. Puedes descargar, imprimir (página lista para imprimir) o probar.
6. **Diseño**: color principal, estilo, **logo** y **portada**, con vista previa en un celular. Fotos JPG, PNG o WebP de hasta 5 MB.
7. **Ajustes**:
   - Nombre del local.
   - "Impuesto incluido en tus precios".
   - "Pedir propina".
   - "Los pedidos se preparan" (si hay etapa de preparación).
   - **Cómo te pagan** (`#pagos`): pago en caja, transferencia, o ambos. Hasta 5 cuentas (Bancolombia, Nequi, Nu) con su QR opcional, y "Preparar antes de confirmar el pago". Muestra lo que verá el cliente.
8. **Caja**: el tablero en vivo.
   - Cada pedido muestra su número, su punto de origen (Mesa 1, Barra…), los minutos que lleva, los productos y el total.
   - Botones según el estado: **Confirmar pago** → Preparar → Listo → Entregado.
   - Insignias de pago: "Efectivo", "Transferencia", "Ya pagó · por verificar", "Sin pagar".
   - Captura del cliente: miniatura y vista grande con "Busca $X · Pedido N". Avisa si es **igual** a la de otro pedido o si solo **se parece**.
   - Transferencia: **Pago recibido**, **No llegó** (con motivo, que ve el cliente) y, si el local lo permite, **Preparar sin pago**. Los entregados sin pagar se quedan en la Caja hasta cobrarlos.
   - **Cancelar** pide un motivo.
   - **Descartar pendientes** cancela de una vez los pedidos sin pagar de un punto, incluidos los que dijeron "Ya pagué" hace más de 30 minutos.
   - **Activar sonido** suena cuando llega un pedido.
   - Si se cae la conexión, aparece "Sin conexión. Los pedidos pueden no estar al día", y la Caja se reconecta sola.

### Del lado del cliente (celular, sin instalar nada)

1. Escanea el QR y ve el catálogo con el logo, la portada y los colores del local, organizado por categorías.
2. Abre un producto, elige sus opciones y la cantidad, y lo agrega.
3. En **Checkout**:
   - Revisa su pedido y escribe su nombre.
   - Elige propina, si el local la pide.
   - Elige **Pagar en caja** o **Transferencia** (si el local tiene las dos).
4. Si eligió transferencia, ve el monto y las cuentas del local con botones **Copiar**, el QR del banco y "En la descripción escribe: Pedido N". Luego toca **Ya pagué** y, si quiere, sube la captura. Si la caja dice "No llegó", ve el motivo y puede volver a avisar.
5. Ve la **pantalla de seguimiento**: Pagar → Recibido → Preparando → Listo → Entregado. Se actualiza sola y le dice dónde esperar ("Quédate en Mesa 3").
6. **Mis pedidos** guarda sus pedidos recientes en ese celular.

## 5. Estados del pedido

| Estado | Qué significa |
|---|---|
| `awaiting_payment` | Pedido hecho, falta pagar (tiene 20 min; con "Ya pagué" espera a que la caja revise, máximo 2 horas) |
| `received` | Pago confirmado (o la caja lo mandó a preparar sin pago), el local lo recibió |
| `preparing` | En preparación (solo si el local prepara pedidos) |
| `ready` | Listo para recoger o llevar |
| `delivered` | Entregado (fin) |
| `cancelled` | Cancelado por el local, con motivo (fin) |
| `expired` | Nadie lo pagó en 20 min (fin) |

Los estados solo cambian por la máquina de estados del servidor. Un salto inválido, como pasar de Recibido a Entregado sin un paso permitido, se rechaza.

## 6. Reglas automáticas

- **El servidor calcula los precios.** El celular envía productos y cantidades, nunca totales.
- **Vencimiento:** un pedido sin pagar vence a los **20 minutos**. Si el cliente tocó "Ya pagué", espera a la caja hasta **2 horas**.
- **El pago lo confirma una persona del local.** La captura del cliente no confirma nada: solo ayuda a buscar la transferencia en la app del banco.
- **Capturas de pago:** privadas (solo las ve la caja del local), máximo 3 por pedido y 3 "Ya pagué" por pedido, y se **borran a los 30 días**.
- **Topes contra abuso:**
  - Máximo **5 pedidos sin pagar por punto QR** y **50 por local** (después: "demasiados pedidos pendientes").
  - Límite de pedidos por IP.
  - Límite de conexiones en vivo.
  - Límite de subidas de fotos: 30 por minuto por local, máximo 24 megapíxeles.
- **Agotado o local cerrado:** el pedido se rechaza con un mensaje claro para el cliente.
- **Aislamiento entre locales:** un local nunca ve ni toca pedidos, productos ni QR de otro (lo garantiza la base de datos con RLS y está probado).
- **Privacidad:**
  - El enlace de seguimiento deja de funcionar **7 días** después del pedido.
  - Los nombres de los clientes se borran a los **90 días**.
- **Editar el catálogo no cambia pedidos anteriores**: cada pedido guarda una copia del nombre y el precio.
- **Seguridad web ya activa:**
  - Cabeceras de seguridad.
  - Protección contra peticiones de otros sitios (CSRF).
  - Límite por IP real, que no se puede falsear desde el navegador.

## 7. Prueba el flujo completo (15 minutos)

1. `make dev` y `make seed`.
2. En el computador, abre la **Caja** de la pizzería y pulsa **Activar sonido**.
3. En el celular, escanea el QR de la pizzería (o abre su enlace con la IP).
4. Agrega 2 productos (uno con opciones), escribe tu nombre y confirma el pedido.
5. Confirma que el pedido aparece en la Caja **sin recargar**, con su mesa, y que suena.
6. En la Caja, pulsa **Confirmar pago**, luego **Preparar**, **Listo** y **Entregado**. El celular debe avanzar solo en cada paso.
7. **Transferencia:** en **Ajustes → Cómo te pagan**, agrega tu cuenta y activa Transferencia. Pide desde el celular eligiendo Transferencia, transfiere $1.000 a tu propia cuenta, toca **Ya pagué** con la captura y revisa en la Caja la miniatura, **Pago recibido** y **No llegó**.
8. En **Catálogo**, marca un producto como **agotado**. En el celular, recarga: ya no se puede pedir.
9. En **Inicio**, cambia el local a **Cerrado**. El celular muestra el local cerrado.
10. En **Diseño**, cambia el color y sube un logo. El celular lo muestra al recargar.
11. Crea un local nuevo en `/panel` y sigue la guía hasta el QR final; haz un pedido de prueba con él.
12. Opcional: `make smoke` hace todo lo anterior de forma automática, incluido el pago por transferencia.

## 8. Lo que todavía NO existe

| Falta | Cuándo |
|---|---|
| **Inicio de sesión** (dueño y cajero) | Siguiente fase; hoy el panel está abierto solo en desarrollo |
| **Pago en línea con Wompi** | Opcional, más adelante (la transferencia ya cubre el pago desde el celular); el plan está en `docs/WOMPI.md` |
| **Publicar en internet (AWS)** | Después; la base está en `infra/` y `deploy/`, sin aplicar |
| Revisión de seguridad final | Antes de publicar; los hallazgos están en `docs/SEGURIDAD-HALLAZGOS.md` |
| Historial de ventas / reportes | No elegido aún |
| Topes de puntos QR y fotos por local (B2), política de privacidad | Antes de publicar |

### Detalles conocidos, por decidir

- Un pedido **vencido** desaparece de la Caja. El estado "Pago tardío" solo tendrá sentido con Wompi.
- Si un pedido vencido se paga después, el celular del cliente se entera solo al recargar.
- La Caja vacía no avisa si el local está cerrado.
- Al cerrar la hoja de un producto, la pestaña de categoría activa a veces no coincide con la parte visible del catálogo.
- La base de desarrollo tiene **datos de prueba** de los agentes: locales "Smoke…", "Prueba…" y "Prueba visual…". No afectan nada; puedes borrarlos o reiniciar la base.

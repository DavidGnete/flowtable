# Producto

> **Nota (27 de diciembre de 2026):** Wompi y el pago en línea quedaron descartados. El menú digital cobra en caja o por transferencia directa al local, y una persona del local confirma el pago. Las secciones de pasarela y webhooks de este documento son históricas: no se construyen.

## Problema
En horas pico el cliente hace fila para pedir y para pagar. El local pierde ventas y ocupa personal en tomar pedidos y cobrar.

## Visión y enfoque
- **Visión:** cualquier comercio físico vende desde el celular del cliente que está en el local: comida, tiendas, papelerías, belleza, ropa.
- **Demo:** restaurantes y locales pequeños. Un solo sistema, con un tercer local de ejemplo que no vende comida para comprobar que el núcleo es genérico.

## Usuarios
| Rol | Qué hace |
|---|---|
| Cliente | Escanea, pide, paga y sigue su pedido. No crea cuenta ni instala nada |
| Cajero | Ve pedidos con mesa y pago, los acepta y los marca listos o entregados |
| Dueño | Todo lo del cajero, más catálogo, puntos QR, diseño, pagos y equipo |
| Administrador de la plataforma | Crea y suspende locales |

## Recorrido principal (ejemplo: pizzería)
1. El cliente escanea el QR de la Mesa 7 y abre `/m/{token}`.
2. Ve el catálogo con la marca del local y arma el pedido con opciones y notas.
3. Revisa el total, decide si deja propina y escribe su nombre.
4. Paga en la pasarela con la cuenta del local.
5. La pasarela avisa a la API. El pedido entra a la caja con sonido, mesa y estado "Pagado".
6. El cajero lo prepara y lo marca listo. Se lleva a la mesa, o el cliente ve "Pasa por tu pedido".

## Cómo se adapta a cada negocio
La adaptación es configuración, nunca código a medida.

| Configuración | Opciones | Ejemplo |
|---|---|---|
| Tipo de negocio | Restaurante, bar, panadería, café, tienda, otro | Solo elige valores iniciales y textos ("Carta" o "Catálogo") |
| Entrega | A la mesa / recoger | Pizzería / panadería o tienda |
| Punto QR | Mesa, barra, mostrador, local completo | Una tienda usa un solo QR en la entrada |
| Preparación | Con / sin | Sin: el pedido pasa de recibido a entregado |
| Propina | Sí / no | Tienda: no |
| Impuesto | Tarifa del local, ajustable por producto | Tienda con productos de tarifas distintas |
| Pago | En línea / en caja / ambos | Panadería que aún recibe efectivo |
| Vista del catálogo | Con fotos / lista / solo texto | Tienda / café / bar |
| Opciones de producto | Grupos con mínimo y máximo | Adiciones de una pizza; talla de una camiseta |
| Marca | Logo, colores, letra | Ver `DISENO.md` |

## Alcance del MVP
**Incluye:** registro del local, catálogo con categorías, productos y opciones, puntos con QR descargable en PDF, pedido y pago en línea, pago en caja, tablero de caja en tiempo real, seguimiento del cliente, diseño por local, equipo con roles, ventas del día.

**No incluye todavía:** facturación electrónica, inventario con cantidades (solo "disponible" o "agotado"), lectura de código de barras, domicilios, dividir cuenta, reservas, cupones, app nativa, impresión automática de comandas, varias sedes por cuenta.

## Reglas de negocio
- **El pedido en línea llega a preparación solo si está pagado.** Antes, la caja no lo ve.
- **El pago en caja** aparece como "Por cobrar". Pasa a preparación cuando el cajero confirma que recibió el dinero. Esto evita pedidos falsos.
- **Un pedido sin pagar vence** a los 20 minutos.
- **Pago aprobado después del vencimiento:** el pedido se recupera y entra a la caja marcado "Pago tardío". Nunca se pierde un pago en silencio.
- **Producto agotado:** desaparece de la venta al instante. Si ya estaba en un carrito, el servidor rechaza el pedido e indica cuál fue.
- **Local cerrado:** se puede ver el catálogo, pero no pedir.
- **Entrega de productos:** el cliente muestra su número de pedido y el cajero lo marca entregado. La pantalla del celular sola no prueba el pago; manda lo que dice la caja.
- **Productos para mayores de edad:** el catálogo lo advierte y el pedido llega a la caja con el aviso "Verificar edad".
- **Devoluciones:** en el MVP las hace el local desde el panel de su pasarela; aquí el dueño registra el motivo.

## Impuestos y propina (Colombia)
Son reglas de diseño del sistema. Un contador debe validarlas antes de salir a producción.
- El precio publicado incluye impuesto. El detalle del pedido lo muestra por separado.
- Cada local tiene una tarifa por defecto y cada producto puede tener otra. En restaurantes la referencia es el impuesto al consumo del 8 %, y hay locales que no son responsables. En tiendas suele aplicar IVA, con tarifas que varían por producto.
- La propina se activa por local y es voluntaria: arranca en "Sin propina", el cliente elige y nunca entra en la base del impuesto.
- El comprobante de la app dice "Resumen de pedido. No es factura". El local sigue facturando con su sistema actual hasta que exista la integración.

## Modelo de cobro propuesto
Mensualidad fija por local, sin comisión por venta. El dinero va completo a la cuenta del local (menos la tarifa de su pasarela) y la plataforma no tiene que repartir pagos. Los valores se definen con los pilotos.

## Métricas del piloto
- Porcentaje de escaneos que terminan en pedido pagado
- Tiempo entre escaneo y pago
- Pedidos por local por día
- Locales que siguen activos a los 30 días

## Decisiones abiertas
| Decisión | Valor usado mientras tanto |
|---|---|
| Nombre comercial y dominio | Por definir. Que sirva para cualquier comercio, no solo comida |
| Primera pasarela | Wompi |
| Tipo de local para el piloto | Uno con pago anticipado natural: panadería, café o bar |
| Precio mensual | Gratis durante el piloto |

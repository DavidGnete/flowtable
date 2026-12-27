# Plataforma nacional de lugares

Reúne restaurantes, hoteles, sitios turísticos y eventos de cada ciudad y pueblo de Colombia. Empieza por Medellín. Conecta a las personas con los lugares; no vende reservas ni mueve dinero.

Se construye sobre el sistema de pedidos por QR que ya existe (Go, Next.js, PostgreSQL). Ese sistema pasa a ser una herramienta del plan premium. Las reglas de `CLAUDE.md` siguen vigentes.

## Decisiones cerradas

- Backend en Go, sobre el código actual.
- Contacto por chat privado. No hay enlaces de WhatsApp.
- Sin reservas y sin pagos de reservas.
- Primero un mínimo funcional. Lo que incluye premium se define después; por ahora solo existe lo descrito en "Planes".
- El dinero nunca pasa por la plataforma. En la mesa, el restaurante muestra el QR o la cuenta del banco que prefiera, el cliente paga desde su banco y una persona del local confirma.
- Cualquier persona con cuenta puede crear un evento, tenga o no un lugar. Lugares y eventos se publican **sin aprobación previa**; un administrador puede ocultarlos o eliminarlos (decisión del 27 de diciembre de 2026).
- El registro de personas y dueños se construye después del diseño y los lugares, y **siempre antes de publicar en internet**.
- Nombre y dominio por definir. El nombre vive en una sola variable de configuración.

## Planes

**En el mínimo funcional**

- Todos los lugares y eventos: 3 fotos, información, horarios, color de la página, ubicación con mapa, chat privado y visitas.
- Restaurantes con el menú digital activado: carta con precios, QR por mesa, pedidos y caja. El administrador lo activa a mano por restaurante.
- No hay pantalla de planes, cobro de la suscripción ni otras funciones premium.

**Para después**

Precio definitivo (la idea inicial es $20.000 al mes), más fotos, precios de hoteles y cobro automático.

**Reglas**

- El servidor aplica los límites. Ocultar un botón no basta.
- Los límites salen de una configuración por lugar, para poder definir premium sin rehacer el código.
- Al desactivar el menú no se borra la carta: el QR de la mesa lleva a la página del restaurante y los pedidos en curso se terminan.

## Rutas

Las direcciones están pensadas para que la gente encuentre la página en los buscadores ("restaurantes en Guatapé", "eventos en Medellín"): el nombre de la ciudad o el pueblo va en la raíz, sin prefijos.

| Ruta | Qué muestra |
|---|---|
| `/` | Inicio al estilo de la página de eventos de Luma: buscador de ciudades y pueblos, y los botones "Descubrir eventos" y "Descubrir lugares" |
| `/descubrir` | Las ciudades publicadas (por ahora Medellín) y, debajo, los eventos, restaurantes, hoteles y sitios turísticos publicados |
| `/antioquia` | Departamento: sus ciudades y pueblos publicados |
| `/medellin` | Portada de la ciudad, filtros por tipo, eventos próximos y mapa |
| `/medellin/restaurantes`, `/medellin/hoteles`, `/medellin/sitios-turisticos` | Una página por categoría. Los filtros de la ciudad son enlaces a estas páginas. El segmento sale de los datos del tipo de lugar |
| `/medellin/eventos` | Próximos eventos de la ciudad |
| `/medellin/{lugar o evento}` | Página del lugar o del evento (el evento, con estructura inspirada en Luma) |
| `/publicar` | Crear un lugar, con vista previa |
| `/mensajes` | Conversaciones de la persona |
| `/panel` | Panel del dueño (ya existe, se amplía) |
| `/admin` | Administración de la plataforma |

- Si dos municipios comparten nombre, el segundo lleva el departamento: `/la-union-valle`.
- Una ciudad y un departamento no pueden tener la misma ruta. Las rutas de la aplicación y las subrutas de una ciudad (`eventos`, las categorías) son nombres reservados: lo impide la base de datos.
- Los enlaces de los QR ya impresos siguen funcionando.

**Buscadores (SEO):** páginas generadas en el servidor; título, descripción e imagen para compartir en cada página; datos estructurados de schema.org (restaurante, hotel, atracción turística, evento y ciudad); `sitemap.xml` y `robots.txt` automáticos solo con lo publicado; un resumen escrito de cada ciudad. Fuera de producción, el sitio pide no ser indexado.

## Datos que se agregan

Los nombres son una guía. Primero se revisan las migraciones reales y se reutiliza lo que exista.

| Dato | Contenido |
|---|---|
| Ciudades | Departamento, código DANE, nombre, ruta, resumen, portada, coordenadas, publicada o no |
| Lugares | Los locales actuales, más ciudad, tipo, descripción, dirección, coordenadas, color, estado y si tiene el menú digital |
| Tipos | Restaurante, hotel, sitio turístico |
| Eventos | Dueño, ciudad, lugar opcional, inicio, fin y zona horaria. Dejan de listarse al terminar |
| Fotos | Clave del archivo, orden y texto alternativo |
| Horarios | Por día, con varias franjas, y fechas especiales |
| Conversaciones | Una por persona y lugar o evento |
| Mensajes | Autor, texto, fecha y leído |
| Bloqueos y reportes | Quién, a quién, motivo y estado |
| Visitas | Total por lugar y día |

Los lugares públicos sin dueño, como un parque, los administra la plataforma y no tienen chat.

## Estados de un lugar

`borrador` → `en revisión` → `publicado`, y `suspendido`.

El dueño edita con libertad y publica de inmediato, sin aprobación previa. Un administrador puede **ocultar** (suspender) o **eliminar** cualquier lugar o evento. Ningún lugar necesita permisos ni registros para publicarse: la plataforma no los pide ni los verifica. Lo único obligatorio es **al menos una foto** (máximo 3), además del nombre, el tipo y la ciudad.

## Chat

- Solo participan la persona y el equipo del lugar. Un cajero no lee mensajes, salvo que el dueño lo autorice.
- La persona siempre inicia. El dueño no puede escribirle a quien no le ha escrito.
- Solo texto en la primera versión. Los enlaces se muestran como texto, sin vista previa.
- Tiempo real con el mecanismo SSE que ya usa la caja.
- Si un mensaje sigue sin leer a los 5 minutos, se avisa por correo: máximo un aviso por conversación cada hora y sin el texto del mensaje.
- El lugar ve el nombre visible de la persona. Nunca su correo ni su teléfono.
- Hay aviso fijo de que la plataforma no recibe dinero, y botones para bloquear y reportar.
- Límites por cuenta e IP para conversaciones nuevas y mensajes.
- Un administrador solo lee una conversación reportada, y queda registro de quién la abrió.
- La base de datos impide que otro lugar u otra persona lean la conversación.

## Visitas

- Se cuenta una visita por navegador, lugar y día. No se guarda la IP ni quién fue.
- No cuentan el dueño, los administradores ni los robots conocidos.
- El panel muestra visitas por día y conversaciones nuevas. Nunca nombres de visitantes.

## Mapa

- El dueño busca la dirección y corrige el punto a mano.
- El proveedor queda detrás de una interfaz, para poder cambiarlo. Antes de elegirlo, se comparan precios y condiciones vigentes.
- "Abrir en Google Maps" es un enlace normal.
- Si el mapa falla, la dirección escrita sigue visible.

## Diseño

Las imágenes y medidas están en `docs/diseno/`; empieza por `DISENO.md`. La referencia editable es el lienzo "Demo de la plataforma de pueblos", página Medellín. La pantalla de perfil premium muestra la visión futura: en el mínimo, un restaurante tiene 3 fotos y su carta. El bloque de premium del panel no se construye todavía.

- Ilustración plana y colores vivos en la portada de cada ciudad.
- Cada lugar elige un color de una lista cerrada, y ese color cubre toda su página. Todos cumplen el contraste mínimo de lectura.
- Tipografía: Gabarito en títulos y precios, Atkinson Hyperlegible en textos.
- Primero celular. En pantallas anchas, foto a la izquierda e información a la derecha.
- De Luma se toma la idea de página propia y creación con vista previa. No se copian su marca, textos ni componentes.
- Foto principal cuadrada y botón de escribir siempre a la mano.

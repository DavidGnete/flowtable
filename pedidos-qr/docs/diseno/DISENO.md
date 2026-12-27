# Diseño aprobado como base

Las imágenes mandan sobre cualquier descripción. Son una guía visual con datos ficticios: el chat, las fotos y el mapa no funcionan en ellas.

| Pantalla | Imagen | Qué tomar | Qué ignorar en el mínimo funcional |
|---|---|---|---|
| Ciudad | `1-medellin.png` | Ilustración de portada, filtros, lista y mapa | `[Nombre]` es el espacio del nombre |
| Lugar | `2-perfil-gratis.png` | Foto cuadrada, 2 fotos más, horarios, mapa y botón fijo de escribir | |
| Restaurante con menú | `3-perfil-restaurante.png` | Color que cubre la página y bloque de la carta | "1 de 12 fotos": el mínimo tiene 3. "Ver la carta completa" abre la carta en modo consulta |
| Chat | `4-chat.png` | Aviso fijo, burbujas y botón de reportar | |
| Publicar un lugar | `5-publicar-lugar.png` | Nombre grande editable, tipos, colores y página que cambia al instante | |
| Panel del dueño | `6-panel-dueno.png` | Visitas por día y mensajes nuevos | El bloque de premium no se construye todavía |
| Pueblo | `referencia-pueblo.png` | Estilo de ilustración que le gustó a David, para portadas de pueblos | |

`codigo/` tiene el código de cada pantalla. Sirve para copiar medidas, colores e ilustraciones SVG. No se abre solo en el navegador ni se usa como código de la aplicación: se reconstruye con componentes de Next.js.

El menú digital y la caja conservan el diseño del prototipo que ya funciona.

## Colores

| Uso | Color |
|---|---|
| Texto | `#17231F` |
| Texto secundario | `#44534D` |
| Verde principal | `#0B5D4B` |
| Fondo suave | `#E3EEE8` |
| Rojo | `#C8372D` |
| Azul | `#1F4FA3` |
| Amarillo | `#F2B705` |

**Color de cada lugar:** verde `#0B5D4B`, vino `#7A1F2B` y azul `#1F4FA3` con texto blanco; amarillo `#F7D560` y cielo `#BFE0EA` con texto `#17231F`.

## Letra y formas

- Gabarito para títulos y precios: 40 a 46 px en el nombre, 24 a 26 px en las secciones.
- Atkinson Hyperlegible para textos: 16 a 18 px, nunca menos de 15.
- Esquinas de 14 px en botones y campos, 18 px en la foto principal.
- Botones de al menos 44 px de alto; el principal, 58 px.
- Márgenes laterales de 20 px en celular.

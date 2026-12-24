# Diseño

Hay dos interfaces con objetivos distintos:

| | Cliente (celular) | Panel (tablet o computador en caja) |
|---|---|---|
| Objetivo | Que el producto provoque y pagar sea fácil | Leer un pedido en dos segundos, de pie y con ruido |
| Marca | La del local | La de la plataforma, igual para todos |
| Tokens | `--t-*`, vienen del tema | `--p-*`, fijos |

Los valores están en `frontend/styles/tokens.css` y los temas de partida en `frontend/lib/theme/presets.json`.

## Tema por local
El dueño configura esto en Panel → Diseño, con vista previa en vivo:

| Campo | Opciones | Efecto |
|---|---|---|
| `preset` | `horno`, `barra`, `miga`, `grano`, `vitrina` | Punto de partida completo |
| `brand` | Color hexadecimal | Botón principal, categoría activa |
| `background`, `surface`, `text`, `muted`, `border` | Del preset | Avanzado, oculto por defecto |
| `font` | `editorial`, `cercana`, `directa` | Par de letras |
| `radius` | `recto`, `suave`, `redondo` | Esquinas |
| `layout` | `fotos`, `lista`, `carta` | Cómo se ven los productos |
| `logoKey`, `coverKey` | Imágenes | Encabezado |

**Layouts:** `fotos` es una cuadrícula de dos columnas; `lista` pone nombre y precio a la izquierda y miniatura a la derecha; `carta` es solo texto, para bares o locales sin fotos. Un local sin fotos arranca en `carta`, nunca con imágenes grises de relleno.

**Presets**

| Preset | Pensado para | Carácter |
|---|---|---|
| `horno` | Pizzería, asados | Rojo tomate sobre blanco frío, letra directa |
| `barra` | Bar, coctelería | Fondo verde botella oscuro, acento lima, solo texto |
| `miga` | Panadería, pastelería | Azul de empaque sobre celeste muy claro, letra cercana |
| `grano` | Café, brunch | Verde hoja sobre blanco, letra editorial |
| `vitrina` | Tiendas y cualquier otro comercio | Casi negro sobre blanco; el color lo ponen los productos |

### Reglas de seguridad del tema
- El tema se valida en el servidor contra un esquema cerrado. Colores solo `#RRGGBB`. No se acepta CSS libre.
- `onBrand` (texto sobre el color de marca) se calcula: blanco o casi negro, el de mayor contraste.
- Contraste mínimo de 4,5:1 en `text`/`background`, `text`/`surface`, `muted`/`background`, `muted`/`surface` y `onBrand`/`brand`. Si no cumple, no se guarda y se propone el color más cercano que sí.
- `brand` se usa como relleno. Para texto o íconos sobre el fondo se usa `text`.
- Se aplica en el servidor como variables CSS en el contenedor, para evitar parpadeo al cargar.

## Pantallas del cliente
1. **Catálogo.** Encabezado con logo, nombre y punto ("Mesa 7"; se omite si el QR es del local completo). Se llama "Carta" o "Catálogo" según el tipo de negocio. Categorías fijas al desplazar. Barra inferior con cantidad y total cuando hay productos.
2. **Producto.** Hoja que sube desde abajo: foto, descripción, opciones con "Elige 1" o "Hasta 3", nota y cantidad. El botón muestra el precio: "Agregar · $28.000".
3. **Tu pedido.** Productos editables, nombre, propina si el local la activa ("Sin propina" elegido al inicio, 5 %, 10 %, otro valor) y total. Botón: "Pagar $62.000".
4. **Confirmando pago.** "Estamos confirmando tu pago. Puede tardar unos segundos." Sin botón de pagar de nuevo mientras esté pendiente.
5. **Seguimiento.** Número grande del pedido, estado actual y qué sigue: "Te lo llevamos a la Mesa 7" o "Pasa por la barra".

Estados que hay que diseñar: cargando, QR inválido, local cerrado, catálogo vacío, producto agotado, pago rechazado, sin internet.

## Pantallas del panel
1. **Caja.** Columnas: Por cobrar, Nuevos, Preparando, Listos. Cada tarjeta lleva el punto ("Mesa 7") como dato más grande; si no hay mesas, el número de pedido, número, productos con opciones y notas, minutos transcurridos, total y pago. Un botón grande avanza al siguiente estado. Sin preparación, las columnas son Por cobrar, Por entregar y Entregados. Sonido y resalte al entrar un pedido, hasta que alguien lo toque. Si se pierde la conexión, aviso permanente arriba: "Sin conexión. Los pedidos pueden no estar al día".
2. **Catálogo.** Categorías y productos con orden, precio, foto, opciones e interruptor "Disponible".
3. **Puntos QR.** Crear varias mesas a la vez, descargar los QR en PDF, regenerar uno.
4. **Diseño.** Controles a un lado, celular de vista previa al otro.
5. **Pagos.** Asistente paso a paso para conectar la pasarela y probarla.
6. **Equipo** y **Ventas del día.**

El navegador bloquea el sonido hasta que haya un clic: al abrir la caja se muestra "Activar sonido y empezar turno".

## Colores de estado del panel
Siempre con texto o ícono, nunca solo color.

| Estado | Token |
|---|---|
| Por cobrar | `--p-due` |
| Nuevo, pagado | `--p-new` |
| Preparando | `--p-prep` |
| Listo | `--p-ready` |
| Pago tardío, error | `--p-alert` |

## Letras
Se cargan con `next/font/google`.

| Par | Títulos | Texto |
|---|---|---|
| `editorial` | Fraunces | Work Sans |
| `cercana` | Bricolage Grotesque | Figtree |
| `directa` | Archivo | Archivo |

El panel usa Archivo, con números tabulares en precios y tiempos.

## Reglas generales
- Diseñar primero a 360 px de ancho. Botones y controles de mínimo 44 px.
- Texto de lectura mínimo 16 px; en los campos evita el zoom automático de iOS.
- Precios: `$28.000`, con `Intl.NumberFormat('es-CO')` y sin decimales.
- Los botones dicen lo que hacen: "Pagar $62.000", no "Continuar".
- Los errores dicen qué pasó y qué hacer: "Tu banco rechazó el pago. Intenta con otro medio."
- Foco visible, navegación por teclado en el panel y respeto a `prefers-reduced-motion`.
- El catálogo debe cargar en menos de 2,5 segundos (LCP) con 4G normal.

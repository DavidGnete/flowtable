# Sistema visual

Simple, sencillo, bonito y elegante. Pocas piezas, pocas variantes, siempre iguales.
Muestra viva en `/diseno-sistema` (no se indexa).

## Principios
1. **Lo importante se ve primero.** La jerarquía va por tamaño y peso, no por color.
2. **Un solo acento.** En el panel es la tinta (casi negro); en el cliente, el color de marca del local.
3. **Aire.** Mejor una pantalla con espacio que dos cajas apretadas.
4. **El color nunca va solo.** Cada estado lleva texto o ícono.
5. **Los botones dicen lo que hacen.** "Confirmar pago · $62.000", no "Continuar".
6. **Accesible por defecto.** Foco visible, objetivos ≥44 px, contraste AA, `prefers-reduced-motion`.

## Dos ámbitos, mismas piezas
Las piezas de `components/ui` leen variables `--ui-*`. El contenedor dice de dónde salen:

| Ámbito | Clase en el contenedor | Origen | Acento |
|---|---|---|---|
| Panel | `ui-panel` | `--p-*` con neutros cálidos | Tinta `#1c1a17` |
| Cliente | `ui-cliente` (junto al `style={themeStyle(theme)}`) | `--t-*` del local | `--t-brand` |

Sin clase, las piezas usan el panel con la paleta actual (fría). En el cliente el peligro no se pinta de rojo: se dice con texto e ícono, para no romper la marca del local.

## Tokens (`styles/ui.css`)
| Utilidad Tailwind | Para qué |
|---|---|
| `bg-ui-bg`, `bg-ui-surface`, `bg-ui-subtle` | Fondo de página, tarjetas, filas/hover |
| `text-ui-text`, `text-ui-muted` | Texto principal y secundario (ambos AA) |
| `border-ui-border`, `border-ui-field` | Separadores suaves; borde de campos (≥3:1) |
| `bg-ui-accent` + `text-ui-on-accent` | Acción principal |
| `bg-ui-danger` + `text-ui-on-danger` | Acción destructiva |
| `rounded-ui`, `rounded-ui-lg` | Controles (10 px); tarjetas y diálogos (16 px) |
| `shadow-ui`, `shadow-ui-float` | Tarjetas; lo que flota (barra del carrito, diálogos) |
| `font-ui-title` | Títulos (Archivo en panel; letra de títulos del local en cliente) |
| `bg-p-due/10 text-p-due` (y `new`, `prep`, `ready`, `alert`) | Estados del pedido |

Panel cálido: fondo `#f6f4f0`, superficie `#ffffff`, sutil `#efece6`, texto `#1c1a17` (15,8:1), secundario `#5e5850` (6,4:1), borde `#e2ddd4`, borde de campo `#8a8378` (3,75:1).

## Tipografía y espacio
- Panel: Archivo. Título de pantalla `text-3xl font-bold tracking-tight`; sección `text-xl font-bold`; texto `text-base`; ayuda `text-sm text-ui-muted`.
- Caja: el punto (`Mesa 7`) `text-4xl font-bold`; total `text-xl font-bold tabular-nums`.
- Precios, tiempos y números siempre `tabular-nums`.
- Espacio en múltiplos de 4 px: 16 px dentro de tarjetas, 24 px entre bloques, 48 px entre secciones.
- Ancho de lectura: `max-w-5xl` en el panel; 360 px es el diseño base del cliente.

## Piezas (`import { … } from "@/components/ui"`)
| Pieza | Cuándo | API |
|---|---|---|
| `Button` | Toda acción | `variant`: `primary` (una por pantalla), `secondary`, `ghost` (volver, cancelar), `danger` (borrar, cancelar pedido). `size`: `md` 44 px, `lg` 52 px (acción principal en celular), `xl` 72 px (caja). `fullWidth`, `loading`. |
| `buttonClasses()` | Un `<Link>` que se ve como botón | Mismas opciones que `Button`. |
| `Input`, `Textarea`, `Select` | Formularios | `label` (obligatoria), `hint`, `error`, `optional`; `Input` con `prefix="$"` o `suffix="%"`. |
| `ChoiceGroup` | Elegir 1 entre pocas opciones visibles (propina, preset, layout, preparación) | `legend`, `name`, `options[{value,label,hint?}]`, `value`, `onChange`. |
| `Switch` | Encender/apagar algo que se aplica de inmediato ("Disponible", "Local abierto") | `label`, `checked`, `onChange`, `description`, `stateLabels={["Abierto","Cerrado"]}`, `size="lg"`. |
| `Card` | Agrupar contenido | `as`, `padding` (`none`/`md`/`lg`), `highlight` (pedido nuevo: anillo azul que late). |
| `Notice` | Informar sin interrumpir; errores | `tone`: `info`, `success`, `error`, `offline`; `title`, `children`, `action`, `sticky`. |
| `Badge`, `StatusBadge` | Estado corto | `Badge tone` (`neutral`, `due`, `new`, `prep`, `ready`, `alert`); `StatusBadge status="preparing"`. |
| `PageHeader` | Arriba de cada pantalla del panel | `title`, `eyebrow`, `description`, `back={{href,label}}`, `actions`. |
| `EmptyState` | Lista vacía: dice qué falta y lleva a hacerlo | `title`, `description`, `action`, `icon`. |
| `Dialog` | Confirmar o pedir un dato sin salir de la pantalla | `open`, `onClose`, `title`, `description`, `footer`. Hoja en celular, centrado desde 640 px. |

## Textos de ejemplo
- Vacío: "Aún no tienes productos. Agrégalos y tus clientes los verán al escanear el QR."
- Error: "No pudimos guardar el producto. Revisa tu conexión e intenta de nuevo."
- Campo: "Escribe un precio mayor a $0."
- Confirmar: "¿Cancelar el pedido 12? El cliente verá que el local canceló su pedido."
- Sin conexión: "Sin conexión. Los pedidos pueden no estar al día."

## Pantallas de ejemplo

Inicio del panel
```
La Esquina
Inicio                                   [Ver mi carta]
────────────────────────────────────────────────────
┌ Local abierto              Abierto (●━━) ┐
│ Tus clientes pueden pedir.               │
└──────────────────────────────────────────┘
ⓘ Aún no tienes QR. Crea tus mesas…   [Crear QR]
┌ Caja ───────┐ ┌ Catálogo ──┐ ┌ Puntos QR ┐
│ 3 por cobrar│ │ 24 product.│ │ 12 mesas  │
└─────────────┘ └────────────┘ └───────────┘
```

Caja (tarjeta)
```
┌──────────────────────────────┐
│ Mesa 7              ● Por cobrar
│ Pedido 12 · hace 3 min       │
│──────────────────────────────│
│ 2 × Pizza margarita          │
│     Grande, borde de queso   │
│ 1 × Limonada · Nota: sin hielo
│──────────────────────────────│
│ Total                $62.000 │
│ [  Confirmar pago · $62.000 ]│  ← Button size="xl" fullWidth
└──────────────────────────────┘     Cancelar: menú secundario (ghost)
```

Cliente: Tu pedido (con la marca del local)
```
Tu pedido                       ✕
2 × Pizza margarita       $56.000
Tu nombre  [______________]
Propina   (Sin propina) (5 %) (10 %)
Total                     $62.000
[ Pedir y pagar en caja · $62.000 ]
```

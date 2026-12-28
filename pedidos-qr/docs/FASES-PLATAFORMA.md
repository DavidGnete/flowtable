# Fases de la plataforma

Reemplaza el orden del estado del proyecto: la Fase A (login) pasa a N5, la B a N6 y la C a N7. **Nada se publica en internet antes de cerrar N6.**

**Orden acordado (27 de diciembre de 2026):** N1 → N2 → **N4 → N3** → N5 → N6 → N7. El menú digital (N3) es solo para restaurantes premium y no es prioridad; N4 (chat y visitas) va antes porque hace útil la versión gratis.

En cada fase con pantallas, Claude Code mira primero su imagen en `docs/diseno/` y al terminar compara el resultado con ella.

Una fase a la vez, con commit al cerrar. Todas las pruebas actuales deben seguir en verde.

## N1. Ciudades y páginas públicas
```
Lee CLAUDE.md, docs/PLATAFORMA.md, docs/ARQUITECTURA-PLATAFORMA.md,
docs/FASES-PLATAFORMA.md y
docs/diseno/DISENO.md, y mira las imágenes 1, 2 y 3 de docs/diseno/. Antes de escribir
código, revisa las migraciones y el modelo actual y dame un informe corto: qué
tablas reutilizas, qué agregas y qué puede romperse en el flujo de pedidos.
Ignora cualquier archivo de un kit anterior de "pueblos".
Implementa N1: ciudades con Medellín publicada, tipos de lugar, fotos,
horarios, mapa y la página pública de un lugar, con su límite configurable. Carga
4 restaurantes, 3 hoteles y 3 sitios ficticios marcados como "Ejemplo".
Todos los locales actuales deben seguir funcionando y sus QR también.
Prueba: ciudad sin publicar responde 404, un lugar sin publicar no aparece, la
API nunca entrega más de 3 fotos por lugar, y una segunda
ciudad se publica solo con datos.
Preséntame el plan antes de escribir código.
```
**Revisas tú:** Medellín y tres lugares en tu celular, comparados con el diseño.

## N2. Crear y editar lugares y eventos
Decisiones del 27 de diciembre de 2026: los eventos se crean aquí (no en N4), se publica sin aprobación previa, mapa ilustrado sin proveedor (Google Maps al final) y panel inspirado en el de Luma.
```
Mira docs/diseno/5-publicar-lugar.png y 6-panel-dueno.png.
Implementa N2: /publicar con vista previa para restaurante, hotel, sitio
turístico y evento (cualquier persona puede crear un evento en su ciudad):
tipo, nombre, color, fotos (mínimo 1, máximo 3) con orden, descripción,
horario o fecha y hora de inicio y fin con zona horaria, y dirección escrita.
Guardar a medias como borrador; "Publicar" lo publica de inmediato, sin
aprobación. Panel del dueño inspirado en el de Luma: resumen con la vista
previa de la página y "Cuándo y dónde", y un panel lateral para editar
diseño, fotos, descripción, horario o fecha y ubicación.
Reutiliza la subida y validación de imágenes que ya existe. Usa la identidad de
desarrollo actual; el login llega en N5. Sin proveedor de mapas: mapa
ilustrado y "Abrir en Google Maps" por dirección.
Agrega /admin con lo último publicado primero, para ocultar, reactivar o
eliminar lugares y eventos, y activar o desactivar el menú digital de un
restaurante. También agrega updated_at a los lugares y un solo limitador de
peticiones compartido.
Prueba: límite de fotos en el servidor (ni 0 ni 4), archivo que no es imagen,
guardar a medias y volver, publicar sin fotos (se rechaza), un dueño no edita
lo de otro, evento con fin antes del inicio, y lo oculto o eliminado no
aparece en público.
```
**Revisas tú:** creas un hotel, un sitio y un evento desde el navegador sin ayuda, aparecen en `/medellin`, y desde `/admin` ocultas uno.

## N3. Menú digital dentro de la plataforma
```
Implementa N3: la carta, los puntos QR, los pedidos y la caja que ya existen
quedan disponibles solo para restaurantes con el menú activado. La página del restaurante
muestra la misma carta en modo consulta; pedir exige el QR de la mesa.
Aplica las reglas de "Planes" al desactivarlo. No cambies cómo se paga hoy.
Prueba: desactivar con un pedido en curso, volver a activar sin perder la
carta, y pedir sin QR desde la página pública. Corre make smoke completo.
```
**Revisas tú:** escaneas un QR, pides y lo ves en la caja, como antes.

Pendientes que dejó N2 para esta fase:
- Que el QR (`resolve_qr`) y los pedidos exijan `menu_enabled`. Hoy solo excluyen lo
  eliminado. Los locales del menú que ya existen necesitan `menu_enabled=true`.
- "Mis locales" (`/panel/stores`) también lista los lugares de la plataforma: filtrar a
  los que tienen menú.
- Si la página y el menú llegan a compartir fotos, borrar una foto de la página no debe
  borrar la de un producto (hoy ambas usan llaves `stores/<id>/…`).
- El menú se activa solo en tipos con `place_types.supports_menu` (hoy, restaurante).

## N4. Chat y visitas
Crear eventos pasó a N2.
```
Mira docs/diseno/4-chat.png y 6-panel-dueno.png.
Implementa N4 según las secciones Chat y Visitas de docs/PLATAFORMA.md.
Para probar sin login, crea personas de prueba con el mismo bloqueo de
PANEL_DEV_MODE: la app no arranca así en producción.
Prueba: una persona no lee la conversación de otra, un lugar no lee la de otro,
el dueño no puede iniciar un chat, bloqueo, reporte, reconexión sin mensajes
perdidos ni repetidos, texto con HTML, límites de envío, evento terminado que
deja de listarse, y visitas del dueño que no cuentan.
```
**Revisas tú:** dos celulares conversando y el contador de visitas subiendo.

## N5. Registro e inicio de sesión
```
Implementa N5: cuentas para personas y dueños con el mismo registro. Cualquiera
puede escribir, publicar un lugar y crear un evento. Correo y contraseña con verificación de
correo, recuperar contraseña, cerrar sesión en todos los dispositivos, borrar la
cuenta, y Google como opción. Roles dueño y cajero con invitación.
Explorar no exige cuenta; escribir y publicar sí. Al iniciar sesión, la persona
vuelve a donde estaba.
Antes de agregar cualquier librería, dime cuál y por qué, y espera mi aprobación.
Quita PANEL_DEV_MODE y las personas de prueba. Asigna un dueño a los locales que
ya existen.
Prueba: mismo mensaje exista o no el correo, enlaces de un solo uso que vencen,
intentos limitados, unión segura de una cuenta con Google del mismo correo, y un
cajero que no puede cambiar precios, diseño, cuentas ni leer mensajes.
```
**Revisas tú:** creas una cuenta, olvidas la contraseña y la recuperas.

## N6. Seguridad y privacidad
Es la Fase B del proyecto, en una sesión nueva. Agrega al prompt:
```
Incluye chat, visitas, límites por lugar, administración y login con Google. Agrega cuotas
por lugar, política de privacidad, términos de uso, descarga y borrado de datos
de una cuenta, y el tiempo de conservación de mensajes que yo apruebe.
```
**Listo cuando:** no quedan hallazgos altos ni medios, y un abogado revisó los textos y confirmó qué exige la ley a la plataforma por mostrar hoteles y servicios turísticos (por ejemplo, frente al Registro Nacional de Turismo), sin pedirles permisos a los lugares.

## N7. AWS y Medellín
Es la Fase C del proyecto. Agrega al prompt:
```
Incluye correo transaccional, el proveedor de mapas y sus límites de gasto.
Muéstrame el costo mensual de cada servicio antes de crear nada.
```
**Listo cuando:** restauraste una copia, 10 lugares reales publicaron su página y respondieron mensajes durante dos semanas.

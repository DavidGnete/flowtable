# Pruebas de carga y estrés

Cómo comprobar que la app aguanta muchos usuarios a la vez y dónde se rompe. Complementa a `make test` (pruebas unitarias) y a `make smoke` (una persona recorre todo el flujo).

## Qué hace el programa (`backend/cmd/load`)

Simula un día pesado usando solo HTTP, como lo haría un navegador:

- **Clientes virtuales**: cada uno ve el catálogo, arma un pedido con 1 a 3 productos (algunos con opciones), lo envía, sigue el pedido en vivo hasta "Entregado", espera unos segundos y vuelve a pedir.
- **Una caja virtual por local**: tiene la Caja abierta en vivo, confirma el pago y avanza cada pedido (Preparar → Listo → Entregado) con 0,3 s por clic.
- **Etapas**: sube de 10 a 25, 50, 100… usuarios a la vez, 30 s cada una, hasta que una etapa falle.

Además de medir tiempos, revisa que la app **funcione bien bajo presión**:

| Revisión | Cómo |
|---|---|
| Ningún pedido se pierde | Cada pedido creado debe aparecer en la Caja |
| Ningún pedido se duplica | El 5 % de los pedidos se reenvía con la misma llave; debe devolver el mismo pedido |
| Los totales cuadran | El programa calcula el total esperado y lo compara con el del servidor |
| Aislamiento entre locales | Cada caja revisa que todos sus pedidos sean de su local |
| Todo llega a "Entregado" | Cada pedido debe quedar entregado en menos de 90 s |

Una etapa **falla** si:
- más del 1 % de las peticiones fallan (5xx, sin respuesta o error 4xx inesperado);
- más del 1 % de los pedidos se frenan porque la caja no da abasto (`429 TOO_MANY_PENDING`). Los `429 RATE_LIMITED` aparecen en la tabla pero no hacen fallar la etapa: cada usuario virtual pide desde la misma mesa cada pocos segundos, más de las 10 veces por minuto que permite el límite y que una mesa real nunca alcanza;
- crear un pedido tarda más de 2 s (p95);
- un pedido tarda más de 2 s en aparecer en la Caja (p95);
- aparece cualquier error de correctitud.

> **p95** = el 95 % de las veces fue igual o más rápido que ese tiempo.

## Las dos pruebas

### 1. Ataque desde una sola IP: `make load-abuse`

Un atacante con tu IP intenta tumbar la app. Los límites deben frenarlo y la app debe seguir respondiendo:

| # | Ataque | Lo esperado |
|---|---|---|
| A1 | 4 envíos simultáneos del mismo pedido | 1 solo pedido |
| A2 | 120 pedidos de golpe | máx. 10 por minuto por IP |
| A3 | Esos pedidos van a una sola mesa | máx. 5 sin pagar por mesa |
| A4 | 30 pestañas siguiendo el mismo pedido | exactamente 10 abiertas |
| A5 | 40 pantallas de caja del mismo local | exactamente 20 abiertas |
| A6 | 600 peticiones basura (JSON roto, QR falsos, cuerpos enormes) | solo 4xx, nunca 500 |
| A7 | 3.000 lecturas del catálogo, 200 a la vez | todas responden |
| A8 | Durante todo el ataque | la API responde en menos de 1 s |

Corre con la app normal (`make dev`). Después tu IP queda frenada para pedidos durante 1 minuto (es el límite haciendo su trabajo). Si ves `·` en alguna comprobación, espera 1 minuto y repite.

### 2. Capacidad: `make load-capacity`

Todos los usuarios virtuales salen de tu computador, así que con la app normal el límite de 10 pedidos por minuto por IP los frenaría en segundos. Para medir la capacidad real, la API tiene una opción **solo de desarrollo**, `LOAD_TEST=true`. Con ella cada usuario virtual dice su propia IP con el encabezado `X-Load-Test-IP`.

**Esa opción no puede encenderse en producción.** La API se niega a arrancar con `LOAD_TEST=true` si `APP_ENV` no es `development` o si `PUBLIC_BASE_URL` no es local; hay pruebas que lo comprueban.

```powershell
# 1. Detén make dev (Ctrl+C) y vuelve a abrirlo con la opción:
$env:LOAD_TEST="true"; make dev

# 2. En otra terminal:
make load-capacity

# 3. Al terminar, cierra esa terminal de make dev y ábrelo normal en una nueva
#    (o: Remove-Item Env:LOAD_TEST; make dev)
```

Opciones útiles (`make load-capacity ARGS="..."`):

| Opción | Para qué |
|---|---|
| `-stages 25,50,100,200` | Usuarios de cada etapa |
| `-stage 20s` | Duración de cada etapa |
| `-keep-going` | Seguir aunque una etapa falle |
| `-base http://localhost:8080` | Ir directo a la API (como en producción; ver abajo) |
| `-think 6s` | Pausa media de cada cliente entre pedidos |
| `-cashier-delay 300ms` | Lo que tarda la caja en cada clic |

## Cómo leer el informe

Para cada etapa, el informe muestra una tabla con:
- el total de peticiones y cuántas por segundo;
- los tiempos p50, p95 y p99;
- los 429 (límites), los 4xx inesperados y las fallas.

Debajo vienen:
- las respuestas que no fueron 2xx;
- los errores de correctitud;
- la CPU y la memoria de cada contenedor, tomadas en plena carga.

Al final aparecen:
- hasta cuántos usuarios aguantó bien;
- con cuántos se empezó a romper y por qué;
- si se perdió algún pedido.

**Un usuario virtual pide cada ~6 segundos**, mientras que un cliente real pide una vez cada 20–40 minutos. Por eso 100 usuarios virtuales equivalen a muchos cientos de clientes reales en locales llenos.

## `:3000` vs `:8080`, y por qué importa

- **`make load-*` va por `:3000`**: pasa por el servidor de desarrollo de Next (`next dev`), que reenvía `/api` a la API.
- **En producción `/api` NO pasa por Next**: Caddy lo manda directo a la API (`deploy/caddy/Caddyfile`).
- **Para medir la app como quedará en internet, usa `-base http://localhost:8080`.**

En la primera prueba, 200 lecturas a la vez por `:3000` dieron tiempos agotados. Las mismas, directo a `:8080`, salieron sin una falla. El servidor de desarrollo de Next era el cuello de botella; la API no.

Otras diferencias con producción:
- en desarrollo la API escribe logs en modo `debug`;
- la base de datos corre en un contenedor en tu portátil;
- el programa de carga corre en el mismo equipo que la app.

Los números de este equipo son una **referencia hacia abajo**: un servidor real debería dar igual o más.

## Resultados (25 de diciembre de 2026)

Estas pruebas se corrieron en un portátil de 16 núcleos, contra la API directa (`:8080`) y con `LOAD_TEST=true`.

### Capacidad

| Usuarios virtuales | Pedidos/s | Crear pedido (p95) | Pedido → caja (p95) | Fallas | Veredicto |
|---|---|---|---|---|---|
| 25 | 3,6 | 25 ms | 35 ms | 0 | ✓ |
| 50 | 7,5 | 23 ms | 34 ms | 0 | ✓ |
| 100 | 15,0 | 20 ms | 43 ms | 0 | ✓ |
| 200 | 27,2 | 64 ms | 310 ms | 0 | ✓ |
| 400 | 46,8 | 455 ms | 1,2 s | 0 | ✓ |
| 800 | 68,6 | 1,4 s | 1,9 s | 0 | ✓ (al límite) |
| 1.200 | 63,9 | 3,0 s | 4,7 s | 0 | ✗ lento |
| 1.600 | 58,7 | 4,7 s | 7,6 s | 0 | ✗ lento; la caja se atrasa |

Las corridas de 100 y 200 usuarios salieron marcadas ✗ por unos pocos `RATE_LIMITED`: era el criterio anterior, ya corregido. Con el criterio actual pasan.

**Correctitud: perfecta en todas las etapas.**
- 0 pedidos perdidos y 0 duplicados.
- Todos los totales correctos.
- Ningún local vio pedidos de otro.
- Ningún error 500 ni tiempo agotado.

**Dónde se rompe:** entre 800 y 1.200 usuarios virtuales, unos **69 pedidos por segundo** (unos 4.000 por minuto). Desde ahí ya no salen más pedidos; solo aumenta la espera. La app **se pone lenta, pero no se cae ni pierde datos**.

**Por qué:** se acaba la CPU del portátil.
- Postgres usó de 4 a 6,6 núcleos.
- La API usó unos 3 núcleos.
- El equipo estaba al 94 %.
- La consulta más cara es la del tablero de caja: su p95 pasó de 12 ms a 3,9 s.

**Qué significa:** un cliente real pide una vez cada 20–40 minutos, así que 69 pedidos/s equivalen a **decenas de miles de clientes**. Eso son unos 800–2.000 locales en hora pico, y **en un solo portátil**.

### Ataque desde una sola IP

Pasaron las 9 comprobaciones:
- 4 envíos con la misma llave dieron 1 solo pedido.
- El límite de 10 pedidos por minuto por IP aguantó, y el tope de 5 sin pagar por mesa también.
- Se abrieron exactamente 10 seguimientos del mismo pedido y 20 pantallas de caja por local.
- La basura dio solo errores 4xx.
- El catálogo sirvió **1.198 lecturas por segundo** (p95 192 ms).
- La salud de la API respondió en 100 ms durante todo el ataque.

### Mejoras recomendadas, en orden

1. **Índice en `order_events (order_id, to_status, created_at)`.** Verificado: la tabla no tiene ningún índice por `order_id`, y la consulta del tablero la recorre para cada pedido entregado (`db/queries/order/order.sql`, `ListBoardOrders`). Es lo que más se encarece con el tiempo, porque esa tabla crece con todos los locales.
2. **`DB_MAX_CONNS` de 20 a 30 en producción**, según los núcleos de la base (hoy son 10). Está por medir.
3. **`LOG_LEVEL=info` en producción** y no registrar como error cuando el cliente corta la conexión.
4. **Capacidad de conexiones en vivo.** Hoy el tope es de 5.000 seguimientos por instancia y 500 por local. Un cliente real deja abierto el seguimiento 20–40 minutos, así que ese será el límite real antes que la CPU. Para crecer más allá: varias instancias de la API (el tiempo real ya usa `LISTEN/NOTIFY` de Postgres, que sirve para varias).

## 3. Plataforma (N1 y N2): `make load-plataforma`

Simula visitantes anónimos (ciudad, lugares, eventos, páginas, fotos, descubrir y sitemap),
dueños (crear, fotos, editar, horario, publicar, despublicar, intentar tocar lo ajeno) y un
admin (listar, ocultar, reactivar, eliminar). Crea sus propias personas de prueba ("Carga N2…")
y **borra todo al terminar** (`-cleanup-only` limpia restos de una corrida cortada).

```powershell
$env:LOAD_TEST="true"; make dev            # en una terminal
make load-plataforma ARGS="-base http://localhost:8080 -web off -keep-going"
```

Opciones: `-stages`, `-stage`, `-max-users` (1000), `-max-conns` (512), `-max-duration` (20m),
`-owners` (0.2), `-visit-think`, `-owner-think`, `-web on|off|auto`, `-cleanup`, `-cleanup-only`.
Una etapa falla con más de 1 % de errores, lectura pública p95 > 500 ms, escritura p95 > 2 s,
más de 1 % de `503 BUSY` en fotos o cualquier error de correctitud (aislamiento, topes, rutas
únicas, moderación).

### Resultados (28 de diciembre de 2026, API directa, portátil de desarrollo)

| Usuarios | Pet./s | Lectura p95 | Escritura p95 | Fallas |
|---|---|---|---|---|
| 25 | 30 | 16 ms | 51 ms | 0 % |
| 100 | 142 | 14 ms | 64 ms | 0 % |
| 400 | 610 | 32 ms | 211 ms | 0 % |
| 600 | 770 | 328 ms | 645 ms | 0 % |
| 800 | 739 | **980 ms** ✗ | 935 ms | 0 % |

- **Punto de quiebre: entre 600 y 800 usuarios a la vez** (~770 peticiones por segundo). A 800
  las lecturas pasan de 500 ms; no hubo errores, solo lentitud. API y Postgres llegan a ~5 núcleos
  de CPU cada uno; la memoria se queda baja (API ~170 MB, base ~160 MB).
- Cero errores de correctitud en todas las etapas: nadie vio lo de otro, ningún tope se pasó,
  rutas únicas y lo oculto o eliminado nunca salió en público.
- La corrida a 1000 usuarios se detuvo a pedido; queda pendiente medir con Next (`:3000`).

# Bitácora de auditoría de IA

Registro de hallazgos reales durante el desarrollo: qué se propuso, por qué era deficiente, qué se hizo y en qué commit.

## 1. El chat tumbaba todo el dashboard
- Propuesta de la IA: `useEffect(() => ref.current?.scrollIntoView(...))`, con cuerpo de expresión.
- Problema: el efecto devolvía el resultado de `scrollIntoView` (en Chrome actual no es `undefined`) y React lo ejecutaba como limpieza: `TypeError` y pantalla en blanco. Compilación y tipos pasaban.
- Detección: prueba manual en el navegador, leyendo la consola.
- Corrección: cuerpo con llaves. Commit `5765139`.

## 2. El agente inventaba datos sobre la flota
- Propuesta de la IA: bucle clásico en el que el modelo recibe el JSON de las herramientas y redacta la respuesta.
- Problema: con 16 vehículos, llama3.1 afirmó que uno tenía `senalPerdida: true` cuando los 16 tenían `false` (en otra consulta lo dijo de otro vehículo). Además tardaba 27 s con dos llamadas al modelo.
- Detección: comparación de la respuesta contra los datos devueltos por la herramienta.
- Corrección: el modelo solo elige herramienta y filtros; el texto lo genera código determinista y el texto libre del modelo se descarta. Prueba de regresión incluida. Commit `6d6992d`.

## 3. El límite de tiempo al publicar no se cumplía
- Propuesta de la IA: `context.WithTimeout` de 4 s alrededor de `ProduceSync`.
- Problema: con el bus caído cada petición tardaba entre 6,8 y 8,7 s, porque el cliente no abandona los registros en vuelo al vencer el contexto. Con muchos dispositivos, eso acumula conexiones.
- Detección: apagar Redpanda y medir los tiempos de respuesta, no solo el código HTTP.
- Corrección: producir de forma asíncrona y dejar de esperar al vencer el plazo (3,0 s medidos). Una entrega tardía es un duplicado que los consumidores ignoran. Commit `a9fe196`.

## 4. La app dejó de sincronizar tras volver la red (iPhone físico)
- Propuesta de la IA: límite de envío basado solo en `AbortController`, un candado para no sincronizar en paralelo e indicador de red tomado del sistema.
- Problema observado: tras el modo avión, "Pendientes" subió (41 o más) con la red ya activa y no llegó ninguna petición al servidor hasta reiniciar la app. Después, el indicador siguió en "Con red" estando sin conexión. Las pruebas unitarias pasaban.
- Causa probable (no reproducida de forma aislada): una petición que nunca terminaba dejaba el candado tomado.
- Corrección: plazo propio que no depende de `fetch` (commit `2973219`, con prueba) e indicador según el resultado del envío (commit `b2fbebd`).
- Verificación: en la base, los puntos retenidos llegaron sin huecos ni duplicados, y en la repetición del modo avión se entregaron todos.

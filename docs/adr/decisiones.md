# Decisiones de arquitectura

## ADR 1. Go y cuatro servicios
Ingesta, procesador, API y agente escalan y fallan por separado: un modelo lento no frena la ingesta. Comparten un solo módulo para no duplicar el dominio. Contra: más piezas que un monolito.

## ADR 2. Kafka, con Redpanda en local y MSK en AWS
Desacopla la recepción del procesamiento y permite reprocesar. La clave es el vehículo: orden por vehículo y paralelismo entre vehículos (12 particiones). Redpanda habla el mismo protocolo y consume menos memoria.

## ADR 3. TimescaleDB
Frente a Cassandra: la carga necesita series de tiempo y además transacciones (deduplicar y actualizar el estado a la vez), con SQL y un solo motor. Hipertabla por día, compresión a los 7 días y retención de 90. Cassandra convendría con escrituras muy por encima de un nodo primario y consultas conocidas de antemano; Druid, para analítica histórica sobre miles de millones de filas. Ninguno se justifica en este alcance.

## ADR 4. Idempotencia y datos atrasados
La entrega es "al menos una vez". La clave `(vehículo, hora GPS, id de evento)` descarta repetidos. El estado solo avanza con la hora del GPS; si llega un dato atrasado, se reconstruye desde el historial, porque puede revelar movimiento dentro de lo que parecía una sola parada.

## ADR 5. SSE en lugar de WebSockets
El tablero solo recibe. SSE es HTTP normal y reconecta solo; al reconectar se recarga la foto completa. Cada instancia de la API lee todo el tópico de actualizaciones.

## ADR 6. Zonas circulares evaluadas en el dominio
Se prueban sin base de datos. Con polígonos o miles de zonas, pasar a PostGIS.

## ADR 7. Agente con modelo local y respuestas deterministas
Ollama con llama3.1: sin costo y sin sacar datos de la flota. El modelo solo elige una herramienta tipada de lectura y sus filtros; el texto lo genera el código. No hay SQL generado por el modelo. Contra: respuestas menos conversacionales. Otro proveedor se agrega implementando la interfaz `app.LLM`.

## ADR 8. Circuit breakers
En ingesta→bus, API→agente y agente→modelo: abren tras 5 fallos seguidos y prueban de nuevo a los 10 o 15 s. Las cancelaciones del cliente no cuentan como fallo.

## ADR 9. Móvil: todo pasa por la cola local
Cada punto se escribe en SQLite y se envía desde ahí, así que con y sin red se sigue el mismo camino. Solo se borra lo que el servidor confirma.

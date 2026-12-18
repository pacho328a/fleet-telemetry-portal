# Contexto para el agente de desarrollo

Portal de monitoreo de flotas: ingesta por eventos, tiempo real, agente de IA y app móvil offline-first.

## Arquitectura (obligatorio)
- Backend en Go, Clean Architecture: `domain` <- `app` <- `adapters` <- `cmd`.
- `domain` solo usa la librería estándar. `app` define los puertos (interfaces) que necesita.
- SQL, Kafka, HTTP y LLM viven en `adapters`. `cmd` solo arma dependencias.

## Invariantes
- La ingesta es "al menos una vez": todo consumidor es idempotente.
- El estado de un vehículo se rige por la hora del GPS (`recordedAt`), nunca por la de llegada.
- Un dato atrasado no puede hacer retroceder el estado.
- Toda llamada entre servicios lleva timeout y circuit breaker.
- El agente de IA solo lee, mediante herramientas tipadas. Nunca SQL generado por el modelo.

## Trabajo
- Pruebas antes de dar algo por hecho: `cd backend && go test ./...`.
- Commits pequeños, formato Conventional Commits.
- Sin secretos en el repo. Configuración por variables de entorno.
- Cada corrección a una propuesta deficiente de la IA se anota en `docs/ai-audit-log.md`, con su commit. Solo hechos reales.

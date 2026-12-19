# Portal de flotas y telemetría

Monitoreo de flotas en tiempo real: ingesta por eventos, tablero con mapa y alertas, agente en lenguaje natural y app del conductor que funciona sin red.

```mermaid
flowchart LR
  M[App del conductor<br/>cola SQLite] -->|HTTP en bloque| I[ingest]
  I -->|telemetry.positions| K[(Kafka / Redpanda)]
  K --> P[processor]
  P -->|inválidos| D[telemetry.dlq]
  P --> T[(TimescaleDB)]
  P -->|fleet.updates| K
  K --> A[api]
  T --> A
  A -->|SSE| W[Tablero Next.js]
  A -->|circuit breaker| G[agent]
  G --> T
  G -->|circuit breaker| O[Ollama]
```

El backend en Go sigue Clean Architecture: `domain` (reglas) ← `app` (casos de uso y puertos) ← `adapters` ← `cmd`. Las decisiones están en [docs/adr](docs/adr/decisiones.md).

## Ejecutar en local
Requisitos: Docker y [Ollama](https://ollama.com) con `ollama pull llama3.1`.

```bash
docker compose up -d --build
open http://localhost:3000
```

| Servicio | Puerto |
|---|---|
| Tablero | 3000 |
| Ingesta (accesible desde la red local, para el teléfono) | 8090 |
| API | 8091 |

La clave de dispositivos por defecto, `dev-local-key`, es solo para desarrollo (`INGEST_API_KEY` la cambia).

El tablero lista los conductores en línea (reportaron en el último minuto). Al abrir uno, muestra sus últimos 100 datos recibidos, actualizados cada 2 s, con la hora del GPS, la de llegada y el atraso cuando se sincronizan después de estar sin red.

La pestaña **Ruta** indica desde y hasta cuándo hay datos del conductor y dibuja el recorrido del rango elegido (máximo 7 días), con la distancia. La línea se corta donde hubo más de 5 minutos sin datos.

## App del conductor
Con el teléfono en la misma red Wi-Fi que el computador e instalada Expo Go:

```bash
cd mobile && npm install
npx expo login   # cuenta gratuita de Expo
npx expo start
```

Inicia sesión en Expo Go con la misma cuenta, escanea el código QR, permite la ubicación y pulsa **Iniciar recorrido**. Para probar el modo sin red, activa el modo avión: sube "Pendientes"; al reconectar, se envía en bloques de 200.

El seguimiento funciona con la app abierta (la pantalla se mantiene encendida). El seguimiento en segundo plano requiere una compilación propia y queda fuera de este MVP.

## Pruebas

```bash
cd backend && go test ./...
cd mobile && npm test
./load/run.sh            # requiere k6 y el stack arriba
```

`load/run.sh` simula 300 vehículos con cerca de 10 % de peticiones duplicadas y 5 % con errores (JSON roto, clave incorrecta, datos inválidos) y luego verifica en la base que las filas guardadas sean exactamente los puntos únicos aceptados.

Medición local (MacBook, 16 GB, 60 s): 12.134 peticiones, p95 de 3 ms en la ingesta, 10.391 puntos únicos aceptados y 10.391 filas.

## Resiliencia
- `docker compose stop agent`: el chat responde 503 de inmediato; mapa y alertas siguen.
- `docker compose stop redpanda`: la ingesta responde 503 en unos 3 s y, tras 5 fallos, al instante. El móvil conserva su cola.
- El consumidor confirma el avance solo después de guardar; los mensajes ilegibles van a `telemetry.dlq`.

## Infraestructura como código
`infra/terraform` define en una cuenta de carga de trabajo (bajo Control Tower): VPC en 3 zonas, MSK, ECS Fargate, ALB con HTTPS, ECR, secretos y autoescalado de la ingesta. **Está validado, no desplegado**, para no generar costos.

```bash
cd infra/terraform && terraform init && terraform validate
terraform plan -var certificate_arn=... -var database_url_secret_arn=... \
  -var ingest_api_key_secret_arn=... -var ollama_url=... -var public_url=https://...
```

TimescaleDB va fuera de RDS (no ofrece la extensión): Timescale Cloud. Las imágenes se suben a ECR antes del despliegue; la de la web se compila con `NEXT_PUBLIC_API_URL` igual a la URL pública.

## CI/CD
- `ci.yml`: formato, vet y pruebas de Go; build de la web; `terraform validate`; prueba de carga de extremo a extremo.
- `mobile.yml`: pruebas, APK de Android con Fastlane y, manualmente, TestFlight. El carril de iOS **no se ha ejecutado**: requiere cuenta de Apple Developer.

## Entorno de trabajo agéntico
- Herramienta: Claude Code.
- [CLAUDE.md](CLAUDE.md) fija arquitectura, invariantes y reglas de trabajo antes de generar código.
- Flujo: plan aprobado → capa por capa (dominio primero) → pruebas → verificación contra el sistema corriendo → commit.
- La [bitácora](docs/ai-audit-log.md) registra los errores encontrados.

## Auditoría de IA
Los cinco casos pasaban la compilación. Los cuatro primeros aparecieron al ejecutar el sistema y contrastar lo observado con lo esperado; el quinto, al releer el código.

| Propuesta de la IA | Problema | Corrección |
|---|---|---|
| El modelo redacta la respuesta a partir del JSON de las herramientas | Inventó que un vehículo había perdido la señal | El modelo solo elige la herramienta; el texto sale del código, con prueba de regresión |
| Plazo de 4 s con `context` alrededor de `ProduceSync` | Con el bus caído, las peticiones tardaban de 6,8 a 8,7 s | Producción asíncrona que respeta el plazo (3,0 s) |
| Envío móvil limitado solo con `AbortController` y candado de sincronización | En el iPhone, la cola dejó de enviarse tras el modo avión | Plazo independiente de `fetch`, con prueba |
| `useEffect` con cuerpo de expresión | Pantalla en blanco al usar el chat | Cuerpo con llaves |
| Muestrear la última posición conocida con la hora del teléfono | Sin señal GPS se podía reportar un vehículo detenido que no lo estaba | Hora del GPS; las lecturas viejas no se registran, con pruebas |

Detalle y commits en la [bitácora](docs/ai-audit-log.md).

## Límites conocidos
- El tablero y la API de lectura no autentican usuarios; en producción, OIDC en el balanceador.
- Una sola clave compartida por los dispositivos; lo correcto es una credencial por dispositivo.
- Kafka sin TLS ni autenticación dentro de la red privada.
- Una parada que ocurre y termina mientras el teléfono está sin red queda en el historial, pero no genera alerta.
- El evaluador de alertas recorre todos los estados cada 10 s; con decenas de miles de vehículos habría que filtrarlo en SQL.

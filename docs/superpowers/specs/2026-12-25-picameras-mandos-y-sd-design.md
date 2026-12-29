# PiCameras: mandos de movimiento y tarjeta SD

**Fecha:** 25-dic-2026 · **Pedido por:** Lucas · **Estado:** hecho

## Objetivo

Mover desde PiCameras las cámaras motorizadas y saber cuánto espacio queda en su tarjeta SD, sin abrir la web de la
cámara (la de las Foscam antiguas pide un plugin que los navegadores ya no admiten).

## Cómo estaba

PiCameras v1 solo enseñaba vídeo. El PTZ figuraba como pendiente en el diseño de la v1.

## Decisiones

| Decisión | Por qué |
|---|---|
| **API CGI de Foscam**, no ONVIF | ONVIF mueve la cámara pero no informa de la SD. Con la CGI basta una sola vía |
| **Solo HTTPS (puerto 443), sin caer a HTTP** | Esa API lleva la contraseña en la URL. Se admite TLS 1.0 porque las cámaras de referencia no llegan a más |
| **Se reconoce una Foscam por su ruta de vídeo** (`/videoMain`, `/videoSub`) | No se mandan credenciales de otra marca a una API ajena. No añade campos al alta |
| **Lista cerrada de movimientos** | El navegador manda `left`; el servidor lo traduce. Nunca llega a la cámara un comando escrito fuera |
| **Mover mientras se pulsa, y parar al soltar** | Es lo que se espera de un mando. Las órdenes van en fila: un «para» no adelanta a su «muévete» |
| **Parada automática a los 8 s en el servidor** | Si se cierra el navegador con el botón pulsado, el «para» no llega. Mientras se pulsa, se renueva cada 4 s |
| **Los errores no llevan la URL** | Los de `net/http` la incluyen entera, con la contraseña |
| **Tamaños en GB decimales** | Es como se venden las tarjetas |

## Cambios

- `internal/foscam/`: cliente (`Move`, `Status`, `Supports`).
- `internal/server/control.go`: las dos rutas nuevas y la parada automática.
- `internal/server/web/`: panel al lado del vídeo (debajo en el móvil) y espacio libre en el mosaico.

| Ruta (con sesión) | Para qué |
|---|---|
| `GET /api/cameras/{id}/status` | `{ptz, recording, sd: {state, total, free}}`, en bytes |
| `POST /api/cameras/{id}/ptz` | `{"action": "up" … "down-right", "center" o "stop"}` |

`GET /api/cameras` añade `controls`, que dice si la cámara tiene mandos.

## Casos límite

- **Sin tarjeta, protegida o con datos que no cuadran:** cada caso tiene su texto; nunca se inventa una cifra.
- **Cámara sin motor:** se ve la SD y no las flechas.
- **Cámara apagada o contraseña mala:** el motivo sale en el panel; el vídeo sigue por su cuenta.
- **Cambiar de ventana, soltar fuera del botón o cerrar el visor en marcha:** la cámara para.

## Criterios de aceptación (comprobados)

- [x] `go vet` y `go test ./...` en verde: rutas con sesión y anti-CSRF, lista cerrada, sin HTTP, sin contraseñas en los
  errores, parada automática.
- [x] En el navegador, con una cámara falsa: ratón, teclado, soltar fuera, cerrar en marcha y parada automática. A
  1440, 1280, 844 y 390 px.
- [x] Con dos cámaras Foscam reales.

## Pendiente

- Posiciones guardadas y velocidad.
- Movimiento por ONVIF para otras marcas.
- Ver, descargar o borrar lo que hay en la tarjeta.

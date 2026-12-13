# Kaboom — Guía de Diseño Frontend (Cassette Futurism)

Este documento define el sistema de diseño, la arquitectura visual y las reglas de UX para **todo el frontend de Kaboom** (`/frontend`), de modo que cada vista (autenticación, tablero, modales, drawer de detalle y métricas) mantenga una identidad coherente.

> **Fuente de verdad de datos:** [docs/api.md](./api.md).  
> **Idioma de la interfaz:** **Español obligatorio** en todos los textos visibles para el usuario final (etiquetas, botones, mensajes de error, *toasts* y *placeholders*).

---

## 1. Identidad Visual: Cassette Futurism / Hardware Ops

Inspirado en hardware industrial y sintetizadores portátiles (estilo *Teenage Engineering OP-1 / TP-7*, *Braun*):
- **Superficies táctiles mate** con textura sutil de grilla de puntos (`16px × 16px`).
- **Micro-relieve mecánico:** bisel superior luminoso (`inset 0 1px 0`) y sombra sólida inferior (`0 2px 0`) estilo *keycap*.
- **Indicadores tipo LED y vúmetro** para comunicar el estado WIP sin ruido visual.
- **Un único color de marca:** Naranja seguridad (`--brand-kaboom`) reservado para la identidad, la acción principal y el foco de teclado.

---

## 2. Tokens de Diseño (Variables CSS Semánticas)

Todo componente debe consumir estas variables y evitar colores *hardcodeados*.

### 2.1 Paleta — Modo Oscuro (`data-theme="dark"`, por defecto — *Field Black*)
| Token | Valor | Uso |
|---|---|---|
| `--bg-canvas` | `#141517` | Fondo principal con grilla de puntos |
| `--bg-surface` | `#1b1d20` | Topbar, modales y drawer lateral |
| `--bg-column` | `#191b1e` | Carriles de columnas y paneles |
| `--bg-card` | `#23262a` | Tarjetas y botones *keycap* |
| `--bg-card-hover` | `#2a2e33` | Hover en tarjetas y botones |
| `--border-subtle` | `#2e3238` | Divisores, bordes de columnas |
| `--border-card` | `#363b42` | Contorno de tarjetas y botones |
| `--text-high` | `#eeede8` | Títulos y texto principal |
| `--text-mid` | `#c5c4be` | Texto secundario |
| `--text-muted` | `#84858a` | Metadatos, IDs, placeholders |
| `--brand-kaboom` | `#ff5520` | Marca, CTA primario, `:focus-visible` |
| `--brand-kaboom-hover` | `#ff6b3d` | Hover de CTA primario |
| `--shadow-card` | `0 2px 0 #0b0c0d` | Sombra sólida mecánica inferior |
| `--card-highlight` | `inset 0 1px 0 rgba(255,255,255,0.07)` | Bisel superior sutil |

### 2.2 Paleta — Modo Claro (`data-theme="light"` — *OP-1 Stone*)
| Token | Valor | Uso |
|---|---|---|
| `--bg-canvas` | `#e4e2dc` | Fondo piedra cálida con grilla de puntos |
| `--bg-surface` | `#eceae4` | Topbar, modales y drawer |
| `--bg-column` | `#dad8d0` | Carriles de columnas |
| `--bg-card` | `#f5f4f0` | Tarjetas tipo plástico mate |
| `--bg-card-hover` | `#ffffff` | Hover en tarjetas |
| `--border-subtle` | `#c5c2b8` | Divisores |
| `--border-card` | `#bdbab0` | Contorno de tarjetas |
| `--text-high` | `#181816` | Texto principal |
| `--text-mid` | `#3a3a35` | Texto secundario |
| `--text-muted` | `#6e6d66` | Metadatos |
| `--brand-kaboom` | `#ff4814` | Naranja seguridad |
| `--shadow-card` | `0 2px 0 #b8b5ab` | Sombra sólida mecánica |
| `--card-highlight` | `inset 0 1px 0 rgba(255,255,255,0.85)` | Bisel superior |

### 2.3 Semántica de Estado (Compartida)
- `--wip-ok`: `#22c55e` (holgura)
- `--wip-warn`: `#f59e0b` (a 1 tarjeta del límite o *aging* moderado)
- `--wip-full`: `#ef4444` (límite alcanzado, bloqueo `409 Conflict` o error)
- `--prio-high`: `#ef4444` | `--prio-mid`: `#f59e0b` | `--prio-low`: `#38bdf8`

### 2.4 Tipografía y Geometría
- **`--font-sans`:** `"Inter", "Plus Jakarta Sans", system-ui, sans-serif` — títulos de tarjetas, descripciones y cuerpo de texto.
- **`--font-mono`:** `"JetBrains Mono", "Fira Code", ui-monospace, monospace` — IDs (`#42`), contadores WIP (`2/3`), cabeceras en mayúsculas (`letter-spacing: 0.07em`), botones, etiquetas y KPIs.
- **Radios:** `--radius-sm: 4px`, `--radius-md: 5px`, `--radius-lg: 6px`. Evitar esquinas muy redondeadas (*pill* solo en elementos mínimos si aplica).

---

## 3. Componentes Base

1. **Botones (*Keycaps*):**
   - Bordes definidos, fuente monospace (`11.5px`, `font-weight: 600`), sombra mecánica `--shadow-card`.
   - Al presionar (`:active`): `transform: translateY(1px); box-shadow: none;`.
2. **LED de Columna:**
   - Círculo de `7px` junto al título de la columna con brillo sutil (`box-shadow: 0 0 6px currentColor`) según estado WIP (`ok`, `warn`, `full`, o neutro si es ilimitada).
3. **Vúmetro WIP Segmentado:**
   - Según `docs/api.md`, `wip_limit = 0` significa **ilimitado**: no renderiza vúmetro y el badge muestra solo el conteo.
   - Si `wip_limit > 0`, renderiza exactamente `wip_limit` bloques LED en fila (`grid-template-columns: repeat(N, 1fr)`), encendiendo los ocupados en verde, ámbar o rojo.
4. **Tarjeta Kanban:**
   - Borde izquierdo de `3px` codificado por prioridad.
   - **Máximo 3 niveles de información:**
     1. Arriba: `#id` + *Cycle Time / Aging* (`⏱`) + botón rápido `→` en hover.
     2. Centro: Título legible (máx. 2–3 líneas).
     3. Pie: Etiqueta(s) + asignado (iniciales o username) + prioridad.
   - Las tarjetas en la última columna (`MAX(position)`, *Hecho*) se atenúan al `72%` de opacidad (`100%` en hover) para destacar el flujo activo.
5. **Notificaciones (*Toasts*):**
   - Esquina inferior derecha, borde izquierdo de `4px` (`--wip-full` para errores, `--wip-ok` para confirmaciones).
   - Duración ~4s.

---

## 4. Arquitectura de Vistas y Flujos

### 4.1 Autenticación (`/auth/login` y `/auth/register`)
- **Composición:** Pantalla limpia sobre el fondo `--bg-canvas` con grilla de puntos; sin topbar del tablero.
- **Módulo central:** Contenedor único (`max-width: 400px`) estilo consola hardware (`--bg-surface`, `--border-subtle`, `--card-highlight`) con:
  - Cabecera: `💣 KABOOM` + subtítulo técnico (`CONTROL DE FLUJO KANBAN`).
  - Selector de modo tipo tabs: `Iniciar sesión` | `Crear cuenta`.
  - Campos con `<label>` en monospace mayúsculas (`CORREO`, `USUARIO`, `CONTRASEÑA`).
  - Errores inline claros en español (`"Credenciales inválidas"`, `"El correo ya está registrado"`).
  - CTA ancho completo `.btn-primary` (`Entrar` / `Crear cuenta`).
- **Sesión:** El JWT (`24h`) se guarda en `localStorage`. Al recibir `401 Unauthorized` en cualquier petición, se limpia el token y se muestra esta vista con aviso de sesión expirada.

### 4.2 Shell Principal (Topbar Única de `56px`)
Una sola barra superior para maximizar el área vertical del tablero:
- **Izquierda:** Logo `💣 KABOOM` + selector de tablero (`GET /boards`, con opción `+ Nuevo tablero`) + tabs `Tablero | Métricas`.
- **Centro:** Pill KPIs compactos en monospace (`WIP`, `CT PROM`, `HECHO`).
- **Derecha:** Buscador rápido (`/`), toggle de tema (`🌓`), botón `+ Nueva` (`N`) y badge del usuario autenticado (`/auth/me`) con botón `Salir`.

### 4.3 Tablero Kanban (`GET /boards/{id}`)
- Columnas ordenadas por `position`.
- **Columnas colapsables:** La primera (*Backlog*) y la última (*Hecho*, `MAX(position)`) pueden plegarse a una tira vertical de `46px` con su contador.
- **Acciones por columna:** Botón `+` para crear tarjeta directo en esa columna y edición rápida del `wip_limit` (`PUT /stages/{id}`).
- **Movimiento de tarjetas:** Drag & drop nativo + botón `→` en hover (accesible sin ratón). Ambos llaman a `POST /tasks/{id}/move`.
- **Regla `409 Conflict`:** Al intentar mover/crear en una columna llena (o bajar `wip_limit` por debajo del conteo actual), la tarjeta/columna ejecuta la animación `shake` y muestra un *toast* explicando el límite WIP alcanzado.

### 4.4 Drawer Lateral de Tarjeta (`GET/PUT/DELETE /tasks/{id}`)
- Panel deslizable desde la derecha (`max-width: 420px`) para no sacar al usuario del contexto del tablero.
- Permite editar título, descripción, etapa (`POST /tasks/{id}/move` si cambia), prioridad (`GET /priorities`), asignado (`GET /users`) y etiquetas (`PUT /tasks/{id}/labels`), además de consultar el historial de movimientos (`GET /tasks/{id}/movements`) y eliminar la tarjeta (`DELETE /tasks/{id}`).

### 4.5 Vista de Métricas y Auditoría (`GET /boards/{id}/metrics` y `/activity`)
- Tarjetas KPI superiores: *Cycle Time* promedio (`cycle_time.average_hours`), tarjetas activas, porcentaje de completitud promedio y bloqueos/transiciones.
- Gráfica de barras horizontal en CSS puro mostrando **tarjetas actuales vs. `wip_limit`** por columna.
- Lista cronológica de actividad del tablero (`GET /boards/{id}/activity` y `GET /boards/{id}/movements`).

---

## 5. Accesibilidad y Atajos de Teclado
- `/`: Enfocar el buscador del tablero.
- `N`: Abrir el modal de nueva tarjeta.
- `Esc`: Cerrar modales, drawers o limpiar foco activo.
- `:focus-visible`: Contorno sólido de `2px` en `--brand-kaboom` en todos los elementos interactivos.
- Toda acción crítica (mover tarjeta, crear, editar) debe ser operable mediante teclado/clic sin depender exclusivamente de drag & drop.

---

## 6. Arquitectura Modular, Clean Code y Seguridad

Para evitar archivos monolíticos y mantener el código fácil de revisar por todo el equipo:

- **Responsabilidad Única (SRP) y límite de tamaño:** Ningún archivo JS o CSS debe superar **250–300 líneas**. Si crece, se divide por dominio/componente.
- **Estructura modular en `frontend/`:**
  ```text
  frontend/
  ├── index.html
  ├── styles/
  │   ├── tokens.css      # Variables CSS (oscuro, claro, semántica WIP)
  │   └── base.css        # Reset, topbar, botones keycap, LEDs, toasts
  └── js/
      ├── api.js          # Cliente HTTP (fetch, Bearer token, errores tipados)
      ├── theme.js        # Persistencia y cambio de tema
      ├── toast.js        # Notificaciones (409, errores, confirmaciones)
      └── app.js          # Orquestador principal (sin lógica de red directa)
  ```
  *(Cada hito agregará módulos pequeños como `board.js`, `stage.js`, `card.js`, `drawer.js`, `ws.js`.)*
- **Seguridad (XSS y secretos):** Nunca interpolar datos de usuario o de la API dentro de `innerHTML`; construir nodos con `document.createElement` y `textContent`. No incluir credenciales ni secretos en el cliente.
- **DRY:** Reutilizar utilidades compartidas para estados WIP, formato de tiempo y manejo de errores HTTP.


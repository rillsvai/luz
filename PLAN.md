# luz — bot de cortes de luz (Lviv, grupo 1.1)

Bot de Telegram que avisa en nuestro grupo cuando Lvivoblenergo publica o cambia
el horario de cortes del **grupo 1.1**.

## Alcance (versión 1)

Un único tipo de aviso:

> 📅 Завтра (30.11), група 1.1: світла не буде з 18:00 до 21:00

Se envía cuando:
- aparece el horario de un día nuevo (normalmente el de mañana, por la noche), o
- cambia el horario ya publicado del grupo 1.1 para hoy o mañana.

No se envía nada si cambian solo otros grupos o solo la hora de
"Інформація станом на …".

Fuera de alcance por ahora (ver «Más adelante»): avisos X minutos antes del
corte, aviso de vuelta de la luz, comandos del bot.

## Fuente de datos

API pública de Lvivoblenergo (sin clave, sin registro):

```
GET https://api.loe.lviv.ua/api/menus?page=1&type=photo-grafic
```

Estructura relevante (simplificada):

```json
{
  "hydra:member": [
    {
      "menuItems": [
        { "name": "Today",    "rawHtml": "<p><b>Графік погодинних відключень на 29.11.2026</b></p>...", "imageUrl": "/media/...png" },
        { "name": "Arhiv",    "rawHtml": "" },
        { "name": "Tomorrow", "rawHtml": "" }
      ]
    }
  ]
}
```

Formato del texto dentro de `rawHtml`:

```
Графік погодинних відключень на 29.11.2026
Інформація станом на 21:43 28.11.2026
Група 1.1. Електроенергії немає з 18:00 до 21:00.
Група 3.1. Електроенергія є.
```

Notas:
- La API no está documentada oficialmente y puede cambiar de formato.
- Devuelve dos envoltorios distintos según el servidor/caché: `{"hydra:member": [...]}`
  o directamente `[...]`. El código acepta ambos.
- "Tomorrow" está vacío hasta que se publica el horario del día siguiente.
- La fecha se lee del texto («… на 29.11.2026»), no de las etiquetas Today/Tomorrow.
- Puede haber varios intervalos en una línea; se extraen todos con
  `з (\d\d:\d\d) до (\d\d:\d\d)`.

## Decisiones técnicas

| Tema | Decisión |
|---|---|
| Lenguaje | Go, solo librería estándar (`net/http`, `encoding/json`, `regexp`) |
| Hosting | GitHub Actions, cron cada 10 min (gratis con repo público) |
| Estado | `state.json` en el repo; el workflow hace commit si cambia |
| Secretos | `TELEGRAM_TOKEN` y `TELEGRAM_CHAT_ID` en GitHub Secrets / variables de entorno |
| Zona horaria | `Europe/Kyiv` con `time/tzdata` embebido (los runners de GitHub van en UTC) |
| API rota | Si no se encuentra «Група 1.1» en un horario no vacío, avisar **una sola vez** |
| Coste | 0 € |
| Nombre | Proyecto y módulo Go: `luz` |
| Idioma | Mensajes al grupo en ucraniano |

## Lógica

Cada ejecución:

1. Descargar el JSON de la API.
2. Para cada elemento con `rawHtml` no vacío: extraer fecha y línea del grupo 1.1
   → `Schedule{Date, HasPower, Outages[]}`.
3. Comparar con `state.json` (`fecha → horario del 1.1 ya avisado`).
4. Si la fecha es nueva o el horario es distinto → enviar mensaje y actualizar el estado.
5. Borrar del estado las fechas pasadas.
6. Guardar `state.json`.

Primera ejecución (estado vacío): avisa del horario actual de hoy/mañana. Es
aceptable y sirve como prueba.

Ejemplo de `state.json`:

```json
{
  "schedules": {
    "2026-11-29": "18:00-21:00",
    "2026-11-30": "power"
  },
  "format_error": false
}
```

## Estructura del proyecto

```
luz/
├── PLAN.md
├── main.go            # fetch → parse → comparar → enviar → guardar
├── loe.go             # llamada a la API + parseo del horario
├── loe_test.go        # tests del parseo con textos reales
├── telegram.go        # sendMessage
├── state.go           # leer/guardar state.json
├── state.json
├── go.mod
└── .github/workflows/bot.yml
```

## Pasos

- [x] **1. Parseo** — `loe.go` + `loe_test.go`: JSON → `Schedule`. Se prueba con `go test`.
- [x] **2. Telegram** — crear el bot con @BotFather, añadirlo al grupo, obtener
      `chat_id` (`/getUpdates`), enviar un «hola» desde Go.
- [x] **3. Estado y comparación** — `state.go`: detectar horario nuevo/cambiado. Tests.
- [ ] **4. Prueba local** — `TELEGRAM_TOKEN=... TELEGRAM_CHAT_ID=... go run .`
- [ ] **5. GitHub Actions** — repo público, secrets, workflow con cron `*/10 * * * *`
      que ejecuta el bot y hace commit de `state.json`.

## Riesgos

- **Cambio de formato de la API** → aviso de error una vez (ver decisiones).
- **Retrasos del cron de GitHub** (varios minutos) → irrelevante para este tipo de aviso.
- **GitHub desactiva crons tras 60 días sin actividad** → los commits de `state.json`
  lo evitan en general; si se desactiva, se reactiva con un clic.
- **Cortes que cruzan medianoche** (22:00–24:00 + 00:00–02:00) → cada día se avisa
  por separado; cubrir en tests.

## Pendiente de decidir

- (nada por ahora)

## Más adelante (ideas)

- Aviso 30 min antes de cada corte.
- Aviso de «vuelve la luz».
- Enviar la imagen del horario (`imageUrl`).
- Comando `/grafik` para consultar el horario actual.
- Resumen diario por la mañana.

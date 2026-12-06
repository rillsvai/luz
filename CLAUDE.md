# luz

Bot personal de Telegram que avisa al grupo de amigos y familia de los cortes
de luz de Lvivoblenergo (Малиняки 1.1, Муроване 2.1).

## Reglas

- Habla conmigo en español. Los mensajes del bot al grupo, en ucraniano.
- Git es cosa mía: nunca hagas commit ni push, no sugieras comandos de git y no
  enumeres qué archivos cambiaste.
- Nunca leas ni muestres `.env` ni tokens. Los comandos con secretos los
  ejecuto yo.
- **Propón siempre simplificaciones de diseño y de código, de forma muy
  agresiva**: menos archivos, menos abstracciones, menos líneas. Si algo sobra,
  dilo y propón quitarlo.
- No escribas comentarios de documentación en los constructores `New(...)`.
- No escribas comentarios obvios que repiten el nombre o el código; comenta
  solo el porqué o lo que no se ve leyendo el código.
- No crees funciones envoltorio de un solo uso (p. ej. `mustLoadLocation`):
  escribe el código en línea.
- Evita fakes y mocks todo lo posible: separa la E/S de la lógica y prueba
  funciones puras con datos reales. Usa un doble solo en la frontera (red,
  Telegram) cuando no haya otra forma de probar algo importante.
- En los tests no uses constantes para los datos de prueba: escribe cada valor
  en línea, en el caso que lo usa.
- Escribe Go moderno (ver `go.mod`).
- En los tests, prefiere testify (`assert`/`require`) a `t.Errorf`/`t.Fatalf`.
- Antes de terminar: `gofmt`, `go vet ./...`, `go test -race ./...` y
  `golangci-lint run ./...` en verde.

## Cómo funciona

Cada 10 min cron-job.org lanza el workflow (`.github/workflows/bot.yml`, job
`check`, vía `workflow_dispatch`). El bot descarga el horario de LOE, lo compara
con `state.json`, avisa a cada chat solo de lo que ha cambiado en sus grupos y
el workflow sube `state.json` a `master`. 

Todo es un `package main` en la raíz:

- `main.go`: configuración (`names`, `chats`), `run` con toda la lógica de
  avisos, los mensajes y el envío a Telegram.
- `loe.go`: descarga y parseo. Cada página de LOE es un día.
- `state.go`: `state.json`, por fecha → chat → grupo → franjas avisadas.

Si LOE publica algo que no se entiende (HTML o JSON distinto, sin páginas, dos
páginas del mismo día) o la API da 404, es `errFormat`: se avisa una vez a todos
los chats y el job queda en rojo hasta que se arregle. Los errores de red se
reintentan sin avisar.

`go run . -dry-run` usa la API real y el `state.json` local, imprime lo que
enviaría y no guarda nada. Es la forma de probar un arreglo del parser.

`PLAN.md` es solo local (excluido de git).

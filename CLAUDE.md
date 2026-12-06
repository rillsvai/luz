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
- Go solo con la librería estándar, en Go moderno (ver `go.mod`). Antes de
  terminar: `gofmt`, `go vet ./...`, `go test -race ./...` y
  `golangci-lint run ./...` en verde.

## Contexto

- Lo ejecuta GitHub Actions (`.github/workflows/bot.yml`, job `check`), lanzado
  cada 10 min por cron-job.org vía `workflow_dispatch`.
- El bot guarda lo ya avisado en `state.json` y lo sube él mismo a `master`.
- `PLAN.md` es solo local (excluido de git).

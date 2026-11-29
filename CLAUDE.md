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
- Go solo con la librería estándar, en Go moderno (ver `go.mod`). Antes de
  terminar: `gofmt`, `go vet ./...`, `go test -race ./...` y
  `golangci-lint run ./...` en verde.

## Contexto

- Lo ejecuta GitHub Actions (`.github/workflows/bot.yml`, job `check`), lanzado
  cada 10 min por cron-job.org vía `workflow_dispatch`. El `schedule` de GitHub
  se quitó por poco fiable.
- El bot guarda lo ya avisado en `state.json` y lo sube él mismo a `master`.
- `PLAN.md` es solo local (excluido de git).

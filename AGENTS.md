# ESCROW: convenciones para agentes

Juego de estrategia espacial para terminal (Go + Bubble Tea). Cyberpunk corporativo. Lore en `docs/LORE.md`.

## Reglas de arquitectura (no negociables)
- `engine/` contiene las reglas puras: sin I/O, sin UI, sin `time.Now()` y sin `math/rand` global. El tiempo y la semilla llegan como parámetros.
- La UI (`tui/`) **solo** envía `engine.Command` y lee el estado. Nunca modifica el estado directamente.
- La IA (`ai/`) usa los mismos `Command` que el jugador.
- Los datos de balance (costes, tiempos, stats) viven en `engine/data/*.json` (embed), no en el código.
- Determinismo: el mismo estado, los mismos comandos y la misma semilla deben dar el mismo resultado. Hay tests que lo comprueban.

## Estilo
- Go estándar: `gofmt`, nombres cortos, sin interfaces de una sola implementación ni capas "por si acaso".
- Las dependencias permitidas son las de Charm (bubbletea, lipgloss, bubbles, harmonica). Cualquier otra hay que pedirla.
- Los comentarios y los textos del juego van en español. Los identificadores, en inglés.

## Antes de terminar una tarea
1. `go vet ./...` y `go test ./...` en verde.
2. La lógica no trivial lleva un test de tabla.
3. Trabaja en tu rama o worktree y abre un PR con un resumen de 3 líneas. Opus revisa antes del merge.
4. Toca solo lo que pide la tarea. Si algo no está claro, pregúntalo por Orca (`ask`) en vez de inventar.

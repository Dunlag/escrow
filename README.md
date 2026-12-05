# ESCROW

**English** · [Español](#español)

Space strategy game for the terminal, written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea). Corporate cyberpunk: the galaxy's former owner went bankrupt, its assets were frozen in escrow, and now megacorporations bid for franchises to exploit them. You run one of those franchises, starting with a single mining concession and a second-hand accounting AI.

- Pure rules engine (`engine/`) with no I/O, clock or global randomness: time and seed come in as parameters, so the game is deterministic and testable.
- The UI (`tui/`) only sends commands to the engine and reads its state. Rival corporations are driven by their own AI (`ai/`).
- **Status:** playable, still being polished.

```sh
go run ./cmd/escrow    # requires Go 1.27+
go test ./...
```

License: MIT.

## Español

Juego de estrategia espacial para terminal, en Go con [Bubble Tea](https://github.com/charmbracelet/bubbletea). Cyberpunk corporativo: el antiguo dueño de la galaxia quebró, sus activos quedaron congelados en un depósito en garantía y ahora las megacorporaciones pujan por franquicias para explotarlos. Tú diriges una de ellas, empezando con una sola concesión minera y una IA contable de segunda mano.

- Motor de reglas puro (`engine/`), sin E/S, sin reloj y sin azar global: el tiempo y la semilla llegan como parámetros, así que el juego es determinista y se puede probar.
- La interfaz (`tui/`) solo manda órdenes al motor y lee su estado. Las corporaciones rivales las mueve su propia IA (`ai/`).
- **Estado:** jugable, todavía en pulido.

```sh
go run ./cmd/escrow    # necesita Go 1.27 o superior
go test ./...
```

El lore completo está en [`docs/LORE.md`](docs/LORE.md).

Licencia: MIT.

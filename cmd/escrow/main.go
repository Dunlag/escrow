package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/save"
	"github.com/Dunlag/escrow/tui"
)

func main() {
	calm := flag.Bool("calm", false, "animaciones reducidas")
	fresh := flag.Bool("new", false, "ignorar la partida guardada y empezar otra")
	speed := flag.Float64("speed", 1, "velocidad del universo para partidas nuevas (1, 10, 100...)")
	flag.Parse()

	path, err := save.DefaultPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "escrow:", err)
		os.Exit(1)
	}
	var u *engine.Universe
	if !*fresh {
		var loaded engine.Universe
		switch err := save.Load(path, &loaded); {
		case err == nil && loaded.Version == engine.SaveVersion:
			u = &loaded
		case err == nil:
			// Partida de una versión anterior (sin galaxia): no se puede continuar.
			// El menú ofrecerá solo "Nueva partida"; aún no hay versión publicada.
			fmt.Fprintf(os.Stderr, "escrow: la partida guardada es de una versión anterior (v%d) y se ignorará.\n", loaded.Version)
		case !errors.Is(err, fs.ErrNotExist):
			// No seguir: una partida nueva sobrescribiría la dañada al autoguardar.
			fmt.Fprintf(os.Stderr, "escrow: no se pudo leer %s: %v\nUsa --new para empezar otra (se perderá la anterior).\n", path, err)
			os.Exit(1)
		}
	}
	cfg := tui.LoadConfig(path)
	if *calm {
		cfg.Calm = true
	}
	m := tui.New(tui.Options{Universe: u, SavePath: path, Speed: *speed, Config: cfg})
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "escrow:", err)
		os.Exit(1)
	}
}

package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
)

// fits comprueba que la vista cabe en w×h celdas.
func fits(t *testing.T, s string, w, h int) {
	t.Helper()
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		t.Errorf("%d×%d: %d líneas", w, h, len(lines))
	}
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			t.Errorf("%d×%d: línea %d mide %d celdas", w, h, i, lipgloss.Width(l))
		}
	}
}

func TestOverviewShowsResourcesAndIdleQueue(t *testing.T) {
	m, _ := game(t)
	m.Cfg.Calm = true
	s := (&overviewScreen{}).view(m, 80, 22)
	for _, want := range []string{m.Planet().Name, "Ferrita", "Silicio cuántico", "Plasma", "capacidad ociosa", num(m.Planet().Res[0])} {
		if !strings.Contains(s, want) {
			t.Errorf("RESUMEN sin %q:\n%s", want, s)
		}
	}
}

func TestOverviewShowsBuildInProgress(t *testing.T) {
	m, _ := game(t)
	m.Cfg.Calm = true
	if err := m.apply(engine.CmdBuild, "ferrite_mine"); err != nil {
		t.Fatal(err)
	}
	s := (&overviewScreen{}).view(m, 80, 22)
	if !strings.Contains(s, "Mina de Ferrita") || !strings.Contains(s, "restante") {
		t.Errorf("sin la obra en curso:\n%s", s)
	}
	if strings.Contains(s, "capacidad ociosa") {
		t.Error("dice capacidad ociosa con una obra en marcha")
	}
}

func TestOverviewFitsAnySize(t *testing.T) {
	m, _ := game(t)
	m.apply(engine.CmdBuild, "ferrite_mine")
	for _, size := range [][2]int{{MinW, MinH}, {100, 30}, {160, 50}, {20, 6}} {
		fits(t, (&overviewScreen{}).view(m, size[0]-2, size[1]-2), size[0]-2, size[1]-2)
	}
}

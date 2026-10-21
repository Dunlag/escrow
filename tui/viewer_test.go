package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/tui/art"
)

func TestViewerOnlyOnWidePanels(t *testing.T) {
	m, _ := game(t)
	sc := &overviewScreen{}
	if s := sc.view(m, 140, 30); !strings.Contains(s, "‹") || !strings.Contains(s, "run.filial(") {
		t.Errorf("panel ancho sin visor:\n%s", s)
	}
	if s := sc.view(m, 64, 20); strings.Contains(s, "‹") {
		t.Error("panel estrecho con visor")
	}
	fits(t, sc.view(m, 140, 30), 140, 30)
}

// TestDumpHUD dibuja cada pantalla a 160×45 sin color para revisarla a ojo:
// TUI_DUMP=1 go test -run DumpHUD -v ./tui
func TestDumpHUD(t *testing.T) {
	if os.Getenv("TUI_DUMP") == "" {
		t.Skip("TUI_DUMP=1 para ver el HUD")
	}
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	for i := range m.screens {
		m.cur = i
		m.animT = 2
		t.Logf("pantalla %d\n%s", i, ansi.Strip(m.View().Content))
	}
}

func TestViewerSwapCollapses(t *testing.T) {
	m, _ := game(t)
	var v viewer
	a := art.Planet(art.PlanetState{})
	b := a
	b.Name = "otro"
	v.view(m, a, 40, 16, "run.a()")
	m.frame += 2
	v.view(m, b, 40, 16, "run.b()")
	if !v.swapping(m) {
		t.Fatal("cambiar de modelo no inicia la transición")
	}
	m.frame += swapFrames
	if out := v.view(m, b, 40, 16, "run.b()"); v.swapping(m) || !strings.Contains(out, "run.b()") {
		t.Fatal("la transición no termina en el modelo nuevo")
	}
}

// BenchmarkFrame mide un fotograma completo (tick + View) del RESUMEN a 160×45:
// lo que hace el juego 30 veces por segundo.
func BenchmarkFrame(b *testing.B) {
	m, clock := game(&testing.T{})
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	for b.Loop() {
		m.Update(tickMsg(*clock))
		_ = m.View()
	}
}

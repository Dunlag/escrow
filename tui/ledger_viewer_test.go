package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// wide abre el juego con un terminal lo bastante ancho para que las pantallas
// muestren su visor 3D.
func wide(t *testing.T) *Model {
	t.Helper()
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	return m
}

func TestSettingsShowsLedgerViewer(t *testing.T) {
	m := wide(t)
	m.Update(key("7"))
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	s := m.screens[scrSettings].view(m, in.w, in.h)
	if !strings.Contains(s, "‹") || !strings.Contains(s, "run.ledger7(online)") {
		t.Errorf("AJUSTES sin el visor de LEDGER-7:\n%s", s)
	}
	fits(t, s, in.w, in.h)
}

func TestResearchShowsItsArtifact(t *testing.T) {
	m := wide(t)
	m.Update(key("3"))
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	s := m.screens[scrResearch].view(m, in.w, in.h)
	if !strings.Contains(s, "‹") || !strings.Contains(s, "run.grid_tech(nv0)") {
		t.Errorf("I+D sin el artefacto:\n%s", s)
	}
	fits(t, s, in.w, in.h)
}

// Un clic sobre el visor de AJUSTES no cambia ninguna opción; uno en los datos sí.
func TestSettingsClickOnViewerChangesNothing(t *testing.T) {
	m := wide(t)
	m.Update(key("7"))
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, vw := splitViewer(in.w)
	if vw == 0 {
		t.Fatal("el panel no tiene visor")
	}
	before := m.Cfg
	m.Update(click(in.x+lw+vw/2, in.y+optRow+1)) // paleta, pero sobre el visor
	if m.Cfg != before {
		t.Fatalf("un clic en el visor cambió la config: %+v", m.Cfg)
	}
	m.Update(click(in.x+2, in.y+optRow+1)) // control: la paleta, en los datos
	if m.Cfg.Palette != 1 {
		t.Fatalf("el clic en los datos no cambió la paleta: %d", m.Cfg.Palette)
	}
}

func TestLedgerTalk(t *testing.T) {
	const line = "0123456789" // 10 caracteres: 40 cps a 30 fps → 7 fotogramas y medio
	tests := []struct {
		name  string
		calm  bool
		empty bool
		ago   int // fotogramas desde que empezó a escribirse la línea (7 = terminada)
		want  float64
	}{
		{name: "sin líneas", empty: true, want: 0},
		{name: "reducidas", calm: true, ago: 1, want: 0},
		{name: "escribiendo", ago: 3, want: 1},
		{name: "recién escrita", ago: 7, want: 1},
		{name: "cayendo", ago: 7 + 15, want: 0.5},
		{name: "en silencio", ago: 7 + 30, want: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := wide(t)
			m.Cfg.Calm = tc.calm
			m.led.lines = nil
			if !tc.empty {
				m.led.lines = []tickerLine{{text: line}}
			}
			m.led.since = m.frame
			m.frame += tc.ago
			if got := ledgerTalk(m); got != tc.want {
				t.Errorf("ledgerTalk = %v, quiero %v", got, tc.want)
			}
		})
	}
}

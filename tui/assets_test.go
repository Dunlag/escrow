package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
)

func TestEnterBuildsInAssets(t *testing.T) {
	m, _ := game(t)
	m.Update(key("2"))
	m.Update(key("enter")) // cursor en la primera fila: Mina de Ferrita
	if j := m.Planet().Build; j == nil || j.Item != "ferrite_mine" {
		t.Fatalf("cola de obra: %+v", j)
	}
}

func TestCancelRefundsAssets(t *testing.T) {
	m, _ := game(t)
	m.Update(key("2"))
	before := m.Planet().Res
	m.Update(key("enter"))
	m.Update(key("x"))
	if m.Planet().Build != nil {
		t.Fatal("la obra sigue en cola")
	}
	if m.Planet().Res != before {
		t.Fatalf("reembolso: %v, quiero %v", m.Planet().Res, before)
	}
}

func TestClickSelectsThenBuilds(t *testing.T) {
	m, _ := game(t)
	m.Update(key("2"))
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	m.Update(click(in.x+2, in.y+1)) // segunda fila: Mina de Silicio cuántico
	if m.Planet().Build != nil {
		t.Fatal("el primer clic construyó en vez de seleccionar")
	}
	m.Update(click(in.x+2, in.y+1))
	if j := m.Planet().Build; j == nil || j.Item != "silicon_mine" {
		t.Fatalf("el segundo clic no construyó: %+v", j)
	}
}

func TestResearchNeedsLab(t *testing.T) {
	m, _ := game(t)
	m.Update(key("3"))
	m.Update(key("enter"))
	if m.U.Player(PlayerID).Lab != nil {
		t.Fatal("investigó sin laboratorio")
	}
	if out := m.screens[2].view(m, 80, 22); !strings.Contains(out, "faltan 1") || !strings.Contains(out, "Requiere: Laboratorio") {
		t.Fatalf("sin aviso de requisitos:\n%s", out)
	}
}

func TestViewFitsPanel(t *testing.T) {
	m, _ := game(t)
	m.apply(engine.CmdBuild, "ferrite_mine") // para que haya una barra de cola
	for _, sc := range []screen{&assetsScreen{}, &researchScreen{}} {
		for _, size := range [][2]int{{80, 22}, {60, 12}, {20, 4}, {1, 1}} {
			out := sc.view(m, size[0], size[1])
			lines := strings.Split(out, "\n")
			if len(lines) > size[1] {
				t.Errorf("%s %v: %d líneas", sc.title(), size, len(lines))
			}
			for _, l := range lines {
				if lipgloss.Width(l) > size[0] {
					t.Errorf("%s %v: línea de %d celdas: %q", sc.title(), size, lipgloss.Width(l), l)
				}
			}
		}
	}
}

func TestCursorStaysVisible(t *testing.T) {
	m, _ := game(t)
	s := &assetsScreen{}
	s.list.cur = len(engine.Data.Buildings) - 1
	out := s.view(m, 60, 12) // 7 filas caben: la última debe verse, con su ▸
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "▸") && strings.Contains(l, "Tanque") {
			return
		}
	}
	t.Fatalf("el cursor no está visible:\n%s", out)
}

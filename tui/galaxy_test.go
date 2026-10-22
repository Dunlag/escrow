package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
)

// galaxyKey es una tecla de control (flechas, PgUp/PgDn, Esc…), que key no sabe dar.
func galaxyKey(c rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: c} }

// openGalaxy abre GALAXIA con la partida de game y devuelve su pantalla.
func openGalaxy(t *testing.T) (*Model, *galaxyScreen) {
	t.Helper()
	m, _ := game(t)
	m.Update(key("4"))
	m.View() // el primer dibujo sitúa la pantalla en la filial
	return m, m.screens[scrGalaxy].(*galaxyScreen)
}

// foreignPlanet busca una filial de una corporación rival (no de la ACU).
func foreignPlanet(t *testing.T, m *Model) *engine.Planet {
	t.Helper()
	for _, p := range m.U.Planets {
		if p.Owner != PlayerID && p.Owner != "acu" {
			return p
		}
	}
	t.Fatal("no hay filiales rivales en la galaxia")
	return nil
}

// emptyPosition busca una posición libre en la galaxia de la filial.
func emptyPosition(m *Model) engine.Coords {
	g := m.Planet().Coords.G
	for s := 1; s <= engine.Data.Galaxy.Systems; s++ {
		for p := 1; p <= engine.Data.Galaxy.Positions; p++ {
			if c := (engine.Coords{G: g, S: s, P: p}); m.U.PlanetAt(c) == nil {
				return c
			}
		}
	}
	return engine.Coords{}
}

func TestGalaxyStartsOnHomePlanet(t *testing.T) {
	m, s := openGalaxy(t)
	if got, want := s.coords(), m.Planet().Coords; got != want {
		t.Fatalf("arranca en %v, la filial está en %v", got, want)
	}
}

func TestGalaxyArrowsWrapAroundSystems(t *testing.T) {
	m, s := openGalaxy(t)
	s.s = 1
	m.Update(galaxyKey(tea.KeyLeft))
	if n := engine.Data.Galaxy.Systems; s.s != n {
		t.Fatalf("← desde el 1 da el sistema %d, debía dar la vuelta a %d", s.s, n)
	}
	m.Update(galaxyKey(tea.KeyRight))
	if s.s != 1 {
		t.Fatalf("→ desde el último da el sistema %d, debía dar la vuelta a 1", s.s)
	}
	m.Update(galaxyKey(tea.KeyRight))
	if s.s != 2 {
		t.Fatalf("→ da el sistema %d", s.s)
	}
}

func TestGalaxyPgUpDnChangeGalaxyWithWrap(t *testing.T) {
	m, s := openGalaxy(t)
	s.g = 1
	m.Update(galaxyKey(tea.KeyPgUp))
	if n := engine.Data.Galaxy.Galaxies; s.g != n {
		t.Fatalf("PgUp desde la 1 da la galaxia %d, debía ser %d", s.g, n)
	}
	m.Update(galaxyKey(tea.KeyPgDown))
	if s.g != 1 {
		t.Fatalf("PgDn desde la última da la galaxia %d", s.g)
	}
}

func TestGalaxyRowMovesAndClamps(t *testing.T) {
	m, s := openGalaxy(t)
	s.row = 0
	m.Update(key("k"))
	if s.row != 0 {
		t.Fatalf("↑ en la primera fila: %d", s.row)
	}
	for range engine.Data.Galaxy.Positions + 3 {
		m.Update(key("j"))
	}
	if want := engine.Data.Galaxy.Positions - 1; s.row != want {
		t.Fatalf("j sin salirse: fila %d, debía ser %d", s.row, want)
	}
}

func TestGalaxySlashJumpsToSystem(t *testing.T) {
	m, s := openGalaxy(t)
	m.Update(key("/"))
	if !s.capturing(m) {
		t.Fatal("/ no abre el campo G:S")
	}
	for _, k := range []string{"2", ":", "3", "0"} {
		m.Update(key(k))
	}
	if m.cur != scrGalaxy {
		t.Fatalf("escribir en el campo cambió de pantalla: %d", m.cur)
	}
	m.Update(key("enter"))
	if s.g != 2 || s.s != 30 || s.capturing(m) {
		t.Fatalf("/2:30 + Enter: galaxia %d, sistema %d", s.g, s.s)
	}
}

func TestGalaxySlashEscCancels(t *testing.T) {
	m, s := openGalaxy(t)
	before := s.coords()
	m.Update(key("/"))
	m.Update(key("9"))
	m.Update(galaxyKey(tea.KeyEscape))
	if s.capturing(m) || s.coords() != before {
		t.Fatal("Esc no cancela el salto")
	}
}

func TestGalaxySlashRejectsBadCoords(t *testing.T) {
	m, s := openGalaxy(t)
	before := s.coords()
	m.Update(key("/"))
	for _, k := range []string{"9", "9", ":", "9", "9"} {
		m.Update(key(k))
	}
	m.Update(key("enter"))
	if s.coords() != before || !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "no existen") {
		t.Fatalf("G:S inexistente: %q", m.led.lines)
	}
}

func TestGalaxyHomeKeyReturnsToPlanet(t *testing.T) {
	m, s := openGalaxy(t)
	s.s = 1
	m.Update(key("h"))
	if s.coords() != m.Planet().Coords {
		t.Fatalf("h: %v, la filial está en %v", s.coords(), m.Planet().Coords)
	}
}

func TestGalaxySpyOnRivalOpensFleet(t *testing.T) {
	m, s := openGalaxy(t)
	p := foreignPlanet(t, m)
	s.goTo(p.Coords)
	m.Update(key("e"))
	if m.cur != scrFleet || m.draft == nil {
		t.Fatalf("e sobre un rival: pantalla %d, draft %v", m.cur, m.draft)
	}
	if m.draft.To != p.Coords || m.draft.Mission != engine.MissionSpy {
		t.Fatalf("draft %+v", m.draft)
	}
}

func TestGalaxySpyOnOwnPlanetSaysWhy(t *testing.T) {
	m, s := openGalaxy(t)
	s.goTo(m.Planet().Coords)
	m.Update(key("e"))
	if m.cur != scrGalaxy || m.draft != nil {
		t.Fatal("espiar una filial propia abrió FLOTA")
	}
	if !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "tuya") {
		t.Fatalf("sin explicación: %q", m.led.lines)
	}
}

func TestGalaxyColonizeOccupiedDoesNothing(t *testing.T) {
	m, s := openGalaxy(t)
	s.goTo(foreignPlanet(t, m).Coords)
	m.Update(key("c"))
	if m.cur != scrGalaxy || m.draft != nil {
		t.Fatal("colonizar una posición ocupada abrió FLOTA")
	}
	if !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "Posición ocupada") {
		t.Fatalf("sin explicación: %q", m.led.lines)
	}
}

func TestGalaxyColonizeFreeOpensFleet(t *testing.T) {
	m, s := openGalaxy(t)
	c := emptyPosition(m)
	s.goTo(c)
	m.Update(key("c"))
	if m.cur != scrFleet || m.draft == nil || m.draft.To != c || m.draft.Mission != engine.MissionColonize {
		t.Fatalf("colonizar libre: pantalla %d, draft %+v", m.cur, m.draft)
	}
}

func TestGalaxyTransportOnlyToOtherOwnPlanet(t *testing.T) {
	m, s := openGalaxy(t)
	s.goTo(foreignPlanet(t, m).Coords)
	m.Update(key("t"))
	if m.cur != scrGalaxy {
		t.Fatal("transporte a un rival abrió FLOTA")
	}
	s.goTo(m.Planet().Coords)
	m.Update(key("t"))
	if m.cur != scrGalaxy {
		t.Fatal("transporte a la filial seleccionada abrió FLOTA")
	}
}

func TestGalaxyRecycleNeedsDebris(t *testing.T) {
	m, s := openGalaxy(t)
	s.goTo(emptyPosition(m))
	m.Update(key("r"))
	if m.cur != scrGalaxy {
		t.Fatal("reciclar sin pecios abrió FLOTA")
	}
	for c := range m.U.Debris {
		s.goTo(c)
		break
	}
	m.Update(key("r"))
	if m.cur != scrFleet || m.draft.Mission != engine.MissionRecycle {
		t.Fatalf("reciclar con pecios: pantalla %d", m.cur)
	}
}

func TestGalaxyClickSelectsRow(t *testing.T) {
	m, s := openGalaxy(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _ := splitViewer(in.w)
	v := s.compose(m, lw, in.h)
	m.Update(click(in.x+10, in.y+v.rowY+2))
	if s.row != v.top+2 {
		t.Fatalf("clic en la tercera fila: fila %d, debía ser %d", s.row, v.top+2)
	}
}

func TestGalaxyClickActionOpensFleet(t *testing.T) {
	m, s := openGalaxy(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s.goTo(foreignPlanet(t, m).Coords)
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _ := splitViewer(in.w)
	v := s.compose(m, lw, in.h)
	m.Update(click(in.x+v.acts[0].x0+1, in.y+v.actY))
	if m.cur != scrFleet || m.draft == nil || m.draft.Mission != engine.MissionSpy {
		t.Fatalf("clic en [e]: pantalla %d", m.cur)
	}
}

func TestGalaxyClickOnViewerIsNotAction(t *testing.T) {
	m, s := openGalaxy(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _ := splitViewer(in.w)
	v := s.compose(m, lw, in.h)
	before := s.row
	m.Update(click(in.x+lw+5, in.y+v.rowY+2))
	if s.row != before {
		t.Fatal("un clic en el visor cambió la fila")
	}
}

func TestGalaxyShowsViewerWhenWide(t *testing.T) {
	m, _ := openGalaxy(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	v := m.View().Content
	if !strings.Contains(v, "‹") || !strings.Contains(v, "run.galaxia(") {
		t.Fatal("sin visor de la galaxia en un panel ancho")
	}
}

func TestGalaxyFitsAnySize(t *testing.T) {
	m, s := openGalaxy(t)
	for _, size := range [][2]int{{MinW, MinH}, {160, 45}, {100, 30}, {30, 12}} {
		// El panel es la pantalla menos el menú (14), los bordes (2) y las barras (8).
		w, h := size[0]-16, size[1]-8
		fits(t, s.view(m, w, h), w, h)
	}
}

func TestGalaxyAttackOpensFleetWithAttack(t *testing.T) {
	m, s := openGalaxy(t)
	s.goTo(foreignPlanet(t, m).Coords)
	m.Update(key("a"))
	if m.cur != scrFleet || m.draft == nil || m.draft.Mission != engine.MissionAttack {
		t.Fatalf("[a] sobre una filial rival: pantalla %d, borrador %+v", m.cur, m.draft)
	}
}

func TestGalaxyActionBarShowsAttackAtEightyColumns(t *testing.T) {
	m, s := openGalaxy(t)
	s.goTo(foreignPlanet(t, m).Coords)
	if v := s.compose(m, 64, 24); !strings.Contains(strings.Join(v.lines, "\n"), "[a] atacar") {
		t.Fatalf("la barra de 64 columnas no muestra [a] atacar:\n%s", strings.Join(v.lines, "\n"))
	}
}

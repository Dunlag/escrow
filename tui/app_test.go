package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/save"
)

var t0 = time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)

// game crea un Model ya en el HUD, con reloj falso y terminal de 100×30.
func game(t *testing.T) (*Model, *time.Time) {
	t.Helper()
	clock := t0
	m := New(Options{SavePath: filepath.Join(t.TempDir(), "p.json.gz"), Speed: 1})
	m.now = func() time.Time { return clock }
	t.Cleanup(func() { m.checkSave(true) }) // antes de borrar TempDir: un autoguardado puede estar escribiendo
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(key("enter")) // salta la animación del arranque
	m.Update(key("enter")) // sin partida guardada, la opción marcada es Nueva partida
	if m.phase != phaseGame {
		t.Fatal("no salió del arranque")
	}
	return m, &clock
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

func click(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func TestScreenSwitchKeysAndMouse(t *testing.T) {
	m, _ := game(t)
	m.Update(key("3"))
	if m.cur != 2 {
		t.Fatalf("tecla 3: pantalla %d", m.cur)
	}
	m.Update(key("tab"))
	if m.cur != 3 {
		t.Fatalf("tab: pantalla %d", m.cur)
	}
	_, menu, _, _ := layout(m.w, m.h)
	in := menu.inner()
	m.Update(click(in.x+2, in.y+1)) // segunda línea del menú
	if m.cur != 1 {
		t.Fatalf("clic en menú: pantalla %d", m.cur)
	}
}

func TestHUDFitsTerminal(t *testing.T) {
	m, _ := game(t)
	for _, size := range [][2]int{{MinW, MinH}, {100, 30}, {160, 50}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for i := range m.screens {
			m.cur = i
			v := m.View().Content
			if lines := strings.Split(v, "\n"); len(lines) != size[1] {
				t.Errorf("%v pantalla %d: %d líneas", size, i, len(lines))
			}
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if !strings.Contains(m.View().Content, "insuficiente") {
		t.Error("sin aviso de terminal pequeña")
	}
}

func TestApplyErrorGoesToLedger(t *testing.T) {
	m, _ := game(t)
	m.apply(engine.CmdBuild, "lab") // 200/400/200: sin Plasma inicial → sin fondos
	if len(m.led.lines) == 0 {
		t.Fatal("LEDGER-7 no dijo nada")
	}
}

func TestBuildDoneIsAnnounced(t *testing.T) {
	m, clock := game(t)
	if err := m.apply(engine.CmdBuild, "ferrite_mine"); err != nil {
		t.Fatal(err)
	}
	n := len(m.led.lines)
	*clock = m.Planet().Build.End.Add(time.Second)
	m.Update(tickMsg(*clock))
	// Puede haber más avisos (sin Nodo de la Red, la mina nueva deja la Red en déficit).
	if len(m.led.lines) <= n || !strings.Contains(m.led.lines[n].text, "Mina de Ferrita") {
		t.Fatalf("anuncio de obra: %q", m.led.lines)
	}
}

func TestQuitDoesNotLoseFailedSave(t *testing.T) {
	m, _ := game(t)
	blocker := filepath.Join(t.TempDir(), "archivo")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m.opts.SavePath = filepath.Join(blocker, "p.json.gz") // su "directorio" es un archivo
	if _, cmd := m.Update(key("q")); cmd != nil {
		t.Fatal("salió aunque el guardado falló")
	}
	if !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "otra vez") {
		t.Fatalf("sin aviso: %q", m.led.lines)
	}
	if _, cmd := m.Update(key("q")); cmd == nil {
		t.Fatal("la segunda q no sale")
	}
}

func TestQuitSavesAndResumes(t *testing.T) {
	m, _ := game(t)
	m.apply(engine.CmdBuild, "ferrite_mine")
	_, cmd := m.Update(key("q"))
	if cmd == nil {
		t.Fatal("q no sale")
	}
	var u engine.Universe
	if err := save.Load(m.opts.SavePath, &u); err != nil {
		t.Fatal(err)
	}
	if u.Planet(PlayerID+"-home").Build == nil {
		t.Fatal("la obra en curso no se guardó")
	}
}

// El reloj de animación es el real: un segundo de ticks son 30 fotogramas (la
// unidad de las animaciones) y artSpeed segundos de arte 3D, lleguen los ticks a
// tiempo o tarde. Una pausa larga cuenta como mucho 0,1 s.
func TestGameClockIsRealTime(t *testing.T) {
	cases := []struct {
		name   string
		ticks  int
		gap    time.Duration
		frames int
		art    float64
	}{
		{"60 ticks a tiempo", 60, time.Second / 60, 30, artSpeed},
		{"25 ticks tardíos (40 ms)", 25, 40 * time.Millisecond, 30, artSpeed},
		{"una pausa de 2 s", 1, 2 * time.Second, 3, 0.1 * artSpeed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, clock := game(t)
			m.Update(tickMsg(*clock)) // primer tick: fija el instante de partida
			f0, a0 := m.frame, m.animT
			for range c.ticks {
				*clock = clock.Add(c.gap)
				m.Update(tickMsg(*clock))
			}
			if got := m.frame - f0; got != c.frames {
				t.Errorf("avanzó %d fotogramas, quiero %d", got, c.frames)
			}
			if got := m.animT - a0; got < c.art-1e-6 || got > c.art+1e-6 { // 1 s / 60 no es exacto
				t.Errorf("avanzó %.3f s de arte, quiero %v", got, c.art)
			}
		})
	}
}

func TestCyclePlanet(t *testing.T) {
	m, _ := game(t)
	home := m.Planet()
	second := &engine.Planet{ID: "p1-b", Owner: PlayerID, Name: "Segunda", Buildings: map[string]int{}}
	m.U.Planets = append(m.U.Planets, second)
	m.Update(key("]"))
	if m.Planet() != second {
		t.Fatalf("] no cambió de filial: %s", m.Planet().ID)
	}
	m.Update(key("]")) // vuelta al principio
	if m.Planet() != home {
		t.Fatalf("] no dio la vuelta: %s", m.Planet().ID)
	}
	m.Update(key("["))
	if m.Planet() != second {
		t.Fatalf("[ no retrocedió: %s", m.Planet().ID)
	}
}

// Los eventos del motor (aquí, un informe de espionaje) llegan al ticker.
func TestEngineEventsReachLedger(t *testing.T) {
	m, clock := game(t)
	p := m.Planet()
	p.Ships = map[string]int{"probe": 1}
	p.Res = engine.Resources{0, 0, 1000}
	var target engine.Coords
	for _, q := range m.U.Planets {
		if q.Owner == "acu" { // sin naves: no derriban el satélite
			target = q.Coords
			break
		}
	}
	err := m.U.Apply(engine.Command{Kind: engine.CmdSendFleet, Player: PlayerID, Planet: p.ID, To: target,
		Mission: engine.MissionSpy, Ships: map[string]int{"probe": 1}, Speed: 100}, *clock)
	if err != nil {
		t.Fatal(err)
	}
	*clock = m.U.Fleets[0].Arrive.Add(time.Second)
	m.Update(tickMsg(*clock))
	if last := m.led.lines[len(m.led.lines)-1].text; !strings.Contains(last, target.String()) {
		t.Fatalf("LEDGER-7 no comentó el informe: %q", m.led.lines)
	}
}

// capturer es una pantalla de prueba que pide todas las teclas.
type capturer struct {
	overviewScreen
	got []string
}

func (*capturer) capturing(*Model) bool { return true }
func (c *capturer) update(m *Model, msg tea.Msg) tea.Cmd {
	c.got = append(c.got, msg.(tea.KeyPressMsg).String())
	return nil
}

func TestKeyCapturerGetsGlobalKeys(t *testing.T) {
	m, _ := game(t)
	c := &capturer{}
	m.screens[m.cur] = c
	for _, k := range []string{"3", "q", "]"} {
		if _, cmd := m.Update(key(k)); cmd != nil {
			t.Fatalf("%q se trató como atajo global", k)
		}
	}
	if m.cur != scrOverview || len(c.got) != 3 {
		t.Fatalf("la pantalla no recibió las teclas: cur=%d got=%v", m.cur, c.got)
	}
}

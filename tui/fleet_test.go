package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
)

var down = tea.KeyPressMsg{Code: tea.KeyDown}

// fleetGame deja la filial con recursos, astillero y propulsión para naves.
func fleetGame(t *testing.T) (*Model, *time.Time) {
	t.Helper()
	m, clock := game(t)
	p := m.Planet()
	p.Res = engine.Resources{1e6, 1e6, 1e6}
	p.Buildings["shipyard"] = 4
	m.U.Player(PlayerID).Research["chem_drive"] = 6
	return m, clock
}

// rival devuelve una filial de la IA (OBS, HTM…) para espiarla.
func rival(t *testing.T, m *Model) *engine.Planet {
	t.Helper()
	for _, q := range m.U.Planets {
		if q.Owner != PlayerID && q.Owner != "acu" {
			return q
		}
	}
	t.Fatal("no hay rivales")
	return nil
}

// sendSpy manda un satélite a espiar con el borrador de GALAXIA ya abierto: pone
// la cantidad máxima de la primera nave y baja hasta Confirmar.
func sendSpy(m *Model) {
	m.Update(key("m"))
	for range 20 { // se detiene en "Confirmar"
		m.Update(down)
	}
	m.Update(key("enter"))
}

func TestBuildTwoProbesInYard(t *testing.T) {
	m, clock := fleetGame(t)
	p := m.Planet()
	m.U.Player(PlayerID).Research["chem_drive"] = 3
	p.Buildings["shipyard"] = 3
	m.Update(key("5"))
	for range 4 { // del Carguero ligero a la Satélite espía
		m.Update(down)
	}
	m.Update(key("2"))
	m.Update(key("enter"))
	if p.Yard == nil || p.Yard.Item != "probe" || p.Yard.Count != 2 {
		t.Fatalf("cola del astillero: %+v", p.Yard)
	}
	*clock = t0.Add(time.Hour)
	m.Update(tickMsg(*clock))
	if p.Ships["probe"] != 2 {
		t.Fatalf("satélites entregados: %d, quiero 2", p.Ships["probe"])
	}
}

func TestDraftSpyCreatesFleet(t *testing.T) {
	m, _ := fleetGame(t)
	p := m.Planet()
	p.Ships = map[string]int{"probe": 1}
	target := rival(t, m)
	m.openFleet(target.Coords, engine.MissionSpy)
	m.View() // el borrador se consume al dibujar FLOTA
	if m.draft != nil || m.cur != scrFleet {
		t.Fatalf("borrador sin consumir o pantalla %d", m.cur)
	}
	if sc := m.screens[scrFleet].(*fleetScreen); sc.sec != secSend || sc.send.mission != engine.MissionSpy {
		t.Fatalf("no abrió ENVIAR con la misión: sección %d, misión %q", sc.sec, sc.send.mission)
	}
	sendSpy(m)
	if len(m.U.Fleets) != 1 || m.U.Fleets[0].Mission != engine.MissionSpy {
		t.Fatalf("flotas: %+v", m.U.Fleets)
	}
	if sc := m.screens[scrFleet].(*fleetScreen); sc.sec != secFlight {
		t.Fatalf("tras enviar debería estar en EN VUELO, está en %d", sc.sec)
	}
}

func TestCancelOutboundFleetOnlyOnce(t *testing.T) {
	m, _ := fleetGame(t)
	m.Planet().Ships = map[string]int{"probe": 1}
	m.openFleet(rival(t, m).Coords, engine.MissionSpy)
	sendSpy(m)
	m.Update(key("x"))
	if len(m.U.Fleets) != 1 || !m.U.Fleets[0].Back {
		t.Fatalf("x no hizo volver la flota: %+v", m.U.Fleets)
	}
	n := len(m.led.lines)
	m.Update(key("x")) // ya vuelve: no se cancela, LEDGER-7 lo explica
	if len(m.led.lines) == n || !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "vuelve") {
		t.Fatalf("sin explicación al cancelar el regreso: %q", m.led.lines)
	}
}

func TestSendWithoutPlasmaReportsError(t *testing.T) {
	m, _ := fleetGame(t)
	p := m.Planet()
	p.Ships = map[string]int{"probe": 1}
	p.Res[engine.Plasma] = 0
	m.openFleet(rival(t, m).Coords, engine.MissionSpy)
	n := len(m.led.lines)
	sendSpy(m)
	if len(m.U.Fleets) != 0 {
		t.Fatal("se creó la flota sin Plasma")
	}
	if len(m.led.lines) == n {
		t.Fatal("el error no llegó al ticker")
	}
}

func TestClicksSwitchSectionsAndSelectShip(t *testing.T) {
	m, _ := fleetGame(t)
	m.Update(key("5"))
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	m.Update(click(in.x+tabX(secSend)+2, in.y)) // pestaña ENVIAR
	if sc := m.screens[scrFleet].(*fleetScreen); sc.sec != secSend {
		t.Fatalf("clic en ENVIAR: sección %d", sc.sec)
	}
	m.Update(key("a"))
	m.Update(click(in.x+2, in.y+1+4+2)) // segunda nave del astillero
	if sc := m.screens[scrFleet].(*fleetScreen); sc.yard.cur != 1 {
		t.Fatalf("clic en la fila: cursor %d", sc.yard.cur)
	}
}

func TestCapturingKeepsDigitsInFleet(t *testing.T) {
	m, _ := fleetGame(t)
	m.Update(key("5"))
	m.View()
	sc := m.screens[scrFleet].(*fleetScreen)
	if !sc.capturing(m) {
		t.Fatal("el astillero no captura los dígitos")
	}
	m.Update(key("3"))
	if m.cur != scrFleet || sc.yard.count != 3 {
		t.Fatalf("el 3 cambió de pantalla o no fijó la cantidad: cur=%d cantidad=%d", m.cur, sc.yard.count)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.View()
	if sc.capturing(m) {
		t.Fatal("esc no suelta el foco")
	}
	m.Update(key("2"))
	if m.cur != scrAssets {
		t.Fatalf("tras esc, 2 debería cambiar a ACTIVOS: cur=%d", m.cur)
	}
}

// fleetAt devuelve la pantalla FLOTA del modelo.
func fleetAt(m *Model) *fleetScreen { return m.screens[scrFleet].(*fleetScreen) }

func TestFleetFitsAtTwoSizes(t *testing.T) {
	m, _ := fleetGame(t)
	m.Planet().Ships = map[string]int{"probe": 2}
	m.openFleet(rival(t, m).Coords, engine.MissionSpy)
	m.View()
	sendSpy(m) // deja una flota en vuelo para EN VUELO
	if len(m.U.Fleets) != 1 {
		t.Fatal("sin flota en vuelo: EN VUELO no se prueba")
	}
	// Terminales reales (el panel interior de cada una) y tamaños sueltos.
	var sizes [][2]int
	for _, term := range [][2]int{{MinW, MinH}, {160, 45}} {
		m.Update(tea.WindowSizeMsg{Width: term[0], Height: term[1]})
		_, _, panel, _ := layout(m.w, m.h)
		sizes = append(sizes, [2]int{panel.inner().w, panel.inner().h})
	}
	sizes = append(sizes, [2]int{20, 4}, [2]int{1, 1})
	for _, size := range sizes {
		for sec := range secNames {
			fleetAt(m).sec = sec
			fits(t, fleetAt(m).view(m, size[0], size[1]), size[0], size[1])
		}
	}
}

func TestMissionsFollowTarget(t *testing.T) {
	own := &engine.Planet{Owner: PlayerID}
	other := &engine.Planet{Owner: "obs"}
	cases := []struct {
		name string
		t    *engine.Planet
		want []string
	}{
		{"posición vacía", nil, []string{engine.MissionColonize, engine.MissionRecycle}},
		{"filial propia", own, []string{engine.MissionTransport, engine.MissionDeploy, engine.MissionRecycle}},
		{"filial rival", other, []string{engine.MissionSpy, engine.MissionAttack, engine.MissionRecycle}},
	}
	for _, c := range cases {
		if got := missionsFor(c.t); strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: %v, quiero %v", c.name, got, c.want)
		}
	}
}

func TestTypeDigit(t *testing.T) {
	cases := []struct {
		v, d, lo, hi int
		cont         bool
		want         int
	}{
		{1, 5, 1, 9999, false, 5},   // el primer dígito reemplaza
		{5, 3, 1, 9999, true, 53},   // los siguientes amplían
		{53, 9, 1, 50, true, 9},     // fuera de rango: empieza de nuevo
		{3, 0, 1, 9999, false, 1},   // nunca baja del mínimo
		{0, 4, 10, 100, true, 10},   // velocidad: 4 se queda en 10
		{10, 0, 10, 100, true, 100}, // y 10 amplía a 100
	}
	for _, c := range cases {
		if got := typeDigit(c.v, c.d, c.lo, c.hi, c.cont); got != c.want {
			t.Errorf("typeDigit(%d,%d,%d,%d,%t) = %d, quiero %d", c.v, c.d, c.lo, c.hi, c.cont, got, c.want)
		}
	}
}

func TestMissionCycleWraps(t *testing.T) {
	valid := []string{engine.MissionColonize, engine.MissionRecycle}
	if got := cycleMission(valid, engine.MissionColonize, -1); got != engine.MissionRecycle {
		t.Errorf("hacia atrás desde la primera: %q", got)
	}
	if got := cycleMission(valid, engine.MissionRecycle, 1); got != engine.MissionColonize {
		t.Errorf("hacia delante desde la última: %q", got)
	}
}

// Bubble Tea v2 no llama a View tras cada Update: el primer dígito tras abrir FLOTA
// desde GALAXIA (sin dibujar entre medias) debe ir al formulario, no al menú.
func TestFirstDigitAfterOpenFleetIsCaptured(t *testing.T) {
	m, _ := game(t)
	m.Planet().Ships = map[string]int{"probe": 5}
	m.cur = scrGalaxy
	m.openFleet(engine.Coords{G: 1, S: 1, P: 1}, engine.MissionSpy)
	m.Update(key("3")) // sin m.View() antes
	if m.cur != scrFleet {
		t.Fatalf("el dígito cambió de pantalla: cur=%d", m.cur)
	}
}

// tabX es la columna donde empieza la pestaña i de FLOTA.
func tabX(i int) int {
	x := 0
	for j := range i {
		x += lipgloss.Width(tabLabel(j)) + 1
	}
	return x
}

func TestDefenseBuildsTurret(t *testing.T) {
	m, _ := fleetGame(t)
	p := m.Planet()
	m.Update(key("5"))
	m.Update(key("d"))
	m.Update(key("enter"))
	if p.Yard == nil || p.Yard.Item != "laser_turret" {
		t.Fatalf("cola del astillero: %+v", p.Yard)
	}
}

func TestShieldDomeRefusesSecond(t *testing.T) {
	m, _ := fleetGame(t)
	p := m.Planet()
	m.U.Player(PlayerID).Research["shield_tech"] = 2
	p.Defense = map[string]int{"shield_dome": 1}
	m.Update(key("5"))
	m.Update(key("d"))
	for range 4 { // de la torreta láser a la cúpula
		m.Update(down)
	}
	n := len(m.led.lines)
	m.Update(key("enter"))
	if p.Yard != nil {
		t.Fatalf("encargó una segunda cúpula: %+v", p.Yard)
	}
	if len(m.led.lines) == n || !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "límite") {
		t.Fatalf("sin aviso del límite: %q", m.led.lines)
	}
}

func TestDefenseSectionShowsMaxAndSharedQueue(t *testing.T) {
	m, _ := fleetGame(t)
	m.Update(key("5"))
	m.Update(key("d"))
	out := m.View().Content
	for _, want := range []string{"DEFENSA", "compartida con ASTILLERO", "máx. 1", "Cúpula de escudo"} {
		if !strings.Contains(out, want) {
			t.Errorf("DEFENSA sin %q", want)
		}
	}
}

func TestAttackSummaryShowsLootAndNoIntel(t *testing.T) {
	m, _ := fleetGame(t)
	m.Planet().Ships = map[string]int{"light_fighter": 2}
	m.openFleet(rival(t, m).Coords, engine.MissionAttack)
	out := m.View().Content
	for _, want := range []string{"Botín máx.", "Sin due diligence previa: compra a ciegas"} {
		if !strings.Contains(out, want) {
			t.Errorf("ENVIAR de adquisición sin %q", want)
		}
	}
}

func TestRaidShowsInFlightsAndCannotBeCancelled(t *testing.T) {
	m, _ := fleetGame(t)
	p := m.Planet()
	m.U.Fleets = append(m.U.Fleets, &engine.Fleet{Owner: "acu", Mission: engine.MissionAttack, To: p.Coords,
		Ships: map[string]int{"acu_drone": 2}, Arrive: m.U.Now.Add(time.Hour)})
	m.Update(key("5"))
	m.Update(key("v"))
	out := m.View().Content
	if want := "INCURSIÓN ACU → " + p.Name + ", llega en 01:00:00"; !strings.Contains(out, want) {
		t.Fatalf("EN VUELO sin %q", want)
	}
	m.Update(key("x"))
	if len(m.U.Fleets) != 1 || m.U.Fleets[0].Owner != "acu" {
		t.Fatalf("la incursión se canceló: %+v", m.U.Fleets)
	}
}

func TestRaidAlertInTopBarFitsEightyColumns(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: MinW, Height: MinH})
	p := m.Planet()
	m.U.Fleets = append(m.U.Fleets, &engine.Fleet{Owner: "acu", Mission: engine.MissionAttack, To: p.Coords,
		Arrive: m.U.Now.Add(3*time.Minute + 12*time.Second)})
	fits(t, m.View().Content, MinW, MinH)
	bar := m.viewTopBar()
	if !strings.Contains(bar, "INCURSIÓN 00:03:12") || lipgloss.Width(bar) > MinW-2 {
		t.Fatalf("la barra no muestra la incursión entera (%d celdas): %q", lipgloss.Width(bar), bar)
	}
}

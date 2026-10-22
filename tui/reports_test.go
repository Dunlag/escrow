package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// spyObs prepara un satélite y Plasma, espía a una filial de Obsidian Mutual y
// avanza el tiempo hasta que llega el informe.
func spyObs(t *testing.T, m *Model, clock *time.Time) engine.Coords {
	t.Helper()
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
	return target
}

// reportsPanel devuelve el panel de INFORMES sin color, y su zona útil.
func reportsPanel(m *Model) (string, rect) {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	return ansi.Strip(m.screens[scrReports].view(m, in.w, in.h)), in
}

func TestReportFromEngineIsListedWithResources(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	spyObs(t, m, clock)
	m.cur = scrReports
	pl := m.U.Player(PlayerID)
	if len(pl.Reports) != 1 {
		t.Fatalf("%d informes, quiero 1", len(pl.Reports))
	}
	r := pl.Reports[0]
	s, _ := reportsPanel(m)
	for _, want := range []string{loreDate(r.At), r.Coords.String(), r.Target, "RECURSOS",
		"FE " + num(r.Res[0]), "SQ " + num(r.Res[1]), "PL " + num(r.Res[2]), "LEDGER-7"} {
		if !strings.Contains(s, want) {
			t.Errorf("INFORMES sin %q:\n%s", want, s)
		}
	}
}

func TestReportSpyAgainOpensFleetDraft(t *testing.T) {
	m, clock := game(t)
	target := spyObs(t, m, clock)
	m.cur = scrReports
	m.Update(key("e"))
	if m.cur != scrFleet || m.draft == nil || m.draft.To != target || m.draft.Mission != engine.MissionSpy {
		t.Fatalf("e: pantalla %d, borrador %+v", m.cur, m.draft)
	}
}

func TestReportActionsByClick(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	spyObs(t, m, clock)
	m.cur = scrReports
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	// La línea de acciones es la última del panel: "e" al principio, "g" después de "c".
	m.Update(click(in.x+1, in.y+in.h-1))
	if m.cur != scrFleet || m.draft == nil || m.draft.Mission != engine.MissionSpy {
		t.Fatalf("clic en e: pantalla %d", m.cur)
	}
	m.cur = scrReports
	m.Update(click(in.x+38, in.y+in.h-1))
	if m.cur != scrGalaxy {
		t.Fatalf("clic en g: pantalla %d", m.cur)
	}
}

func TestReportColonizeOnlyEmptyPosition(t *testing.T) {
	m, _ := game(t)
	pl := m.U.Player(PlayerID)
	pl.Reports = []engine.Report{{At: t0, Coords: engine.Coords{G: 1, S: 2, P: 3}, Target: "Rival"}}
	m.cur = scrReports
	m.Update(key("c"))
	if m.cur != scrReports || !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "dueño") {
		t.Fatalf("c sobre una posición ocupada: pantalla %d, %q", m.cur, m.led.lines)
	}
	pl.Reports[0].Target = ""
	m.Update(key("c"))
	if m.cur != scrFleet || m.draft == nil || m.draft.Mission != engine.MissionColonize {
		t.Fatalf("c sobre una posición vacía: pantalla %d, borrador %+v", m.cur, m.draft)
	}
}

func TestReportsEmptyShowsHelp(t *testing.T) {
	m, _ := game(t)
	m.cur = scrReports
	s, _ := reportsPanel(m)
	for _, want := range []string{"Sin informes", "Astillero orbital", "Satélite espía", "Due diligence", "LEDGER-7"} {
		if !strings.Contains(s, want) {
			t.Errorf("sin ayuda (%q):\n%s", want, s)
		}
	}
}

func TestReportsNewestFirstAndClickSelects(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	pl := m.U.Player(PlayerID)
	pl.Reports = []engine.Report{
		{At: t0, Coords: engine.Coords{G: 1, S: 2, P: 3}, Target: "Primero", Res: engine.Resources{1, 2, 3}},
		{At: t0.Add(time.Hour), Coords: engine.Coords{G: 1, S: 2, P: 4}, Target: "Segundo", Res: engine.Resources{4, 5, 6}},
	}
	m.cur = scrReports
	s, in := reportsPanel(m)
	if strings.Index(s, "Segundo") > strings.Index(s, "Primero") {
		t.Fatalf("el más antiguo sale primero:\n%s", s)
	}
	if !strings.Contains(s, "Objetivo  Segundo") {
		t.Fatalf("el detalle no muestra el más reciente:\n%s", s)
	}
	m.Update(click(in.x+3, in.y+1)) // segunda fila: el más antiguo
	if s, _ := reportsPanel(m); !strings.Contains(s, "Objetivo  Primero") {
		t.Fatalf("clic en la fila 2 no la selecciona:\n%s", s)
	}
}

// fullReport trae todas las secciones (edificios, naves, I+D y pecios).
func fullReport() engine.Report {
	r := engine.Report{At: t0, Coords: engine.Coords{G: 1, S: 2, P: 5}, Target: "Filial de prueba",
		Owner: "Obsidian Mutual", Fields: 40, Temp: 120, Detail: 6, Res: engine.Resources{9000, 8000, 7000},
		Debris: engine.Resources{100, 200, 0}, Buildings: map[string]int{}, Ships: map[string]int{}, Research: map[string]int{}}
	for _, d := range engine.Data.Buildings {
		r.Buildings[d.ID] = 3
	}
	for _, d := range engine.Data.Ships {
		r.Ships[d.ID] = 2
	}
	for _, d := range engine.Data.Research {
		r.Research[d.ID] = 1
	}
	return r
}

func TestReportsFitPanel(t *testing.T) {
	m, clock := game(t)
	spyObs(t, m, clock)
	m.cur = scrReports
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	m.U.Player(PlayerID).Reports = append(m.U.Player(PlayerID).Reports, fullReport())
	for _, size := range [][2]int{{MinW, MinH}, {100, 30}, {160, 45}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		_, in := reportsPanel(m)
		fits(t, m.screens[scrReports].view(m, in.w, in.h), in.w, in.h)
	}
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s, _ := reportsPanel(m)
	for _, want := range []string{"ACTIVOS", "FLOTA", "I+D", "PECIOS", "VALORACIÓN"} {
		if !strings.Contains(s, want) {
			t.Errorf("sin %s con el informe completo:\n%s", want, s)
		}
	}
}

func TestReportsClassifiedWithoutDetail(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	m.U.Player(PlayerID).Reports = []engine.Report{{At: t0, Coords: engine.Coords{G: 1, S: 2, P: 3},
		Target: "Rival", Res: engine.Resources{1, 1, 1}, Detail: 0}}
	m.cur = scrReports
	s, _ := reportsPanel(m)
	if n := strings.Count(s, "Clasificado. Mejore Contrainteligencia o envíe más satélites."); n != 3 {
		t.Errorf("%d secciones clasificadas, quiero 3:\n%s", n, s)
	}
}

func TestTopBarShowsFranchiseAndCountFitsEighty(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	home := m.Planet()
	bar := ansi.Strip(m.viewTopBar())
	if !strings.Contains(bar, "◎ "+home.Coords.String()) || strings.Contains(bar, "[ ]") {
		t.Fatalf("barra con una sola filial: %q", bar)
	}
	second := &engine.Planet{ID: "p1-b", Owner: PlayerID, Name: "Concesión Franquicia 2",
		Coords: engine.Coords{G: 1, S: 5, P: 9}, Buildings: map[string]int{}}
	m.U.Planets = append(m.U.Planets, second)
	m.planet = second.ID
	bar = ansi.Strip(m.viewTopBar())
	for _, want := range []string{"◎ " + second.Coords.String(), "[2/2]", "[ ]"} {
		if !strings.Contains(bar, want) {
			t.Errorf("barra de 80 columnas sin %q: %q", want, bar)
		}
	}
	if w := lipgloss.Width(m.viewTopBar()); w > m.w-2 {
		t.Errorf("barra de %d celdas en %d columnas", w, m.w)
	}
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	if wide := ansi.Strip(m.viewTopBar()); !strings.Contains(wide, "◎ "+second.Name+" "+second.Coords.String()) {
		t.Errorf("barra de 160 columnas sin el nombre: %q", wide)
	}
}

func TestOverviewHeaderShowsCoordsFieldsTemp(t *testing.T) {
	m, _ := game(t)
	m.Cfg.Calm = true
	p := m.Planet()
	s := ansi.Strip((&overviewScreen{}).view(m, 80, 22))
	for _, want := range []string{p.Coords.String(), fmt.Sprintf("campos 0/%d", p.Fields), fmt.Sprintf("temperatura %d °C", p.Temp)} {
		if !strings.Contains(s, want) {
			t.Errorf("RESUMEN sin %q:\n%s", want, s)
		}
	}
}

// TestDumpReports dibuja INFORMES con un informe de verdad: TUI_DUMP=1 go test -run DumpReports -v ./tui
func TestDumpReports(t *testing.T) {
	if os.Getenv("TUI_DUMP") == "" {
		t.Skip("TUI_DUMP=1 para ver INFORMES")
	}
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	spyObs(t, m, clock)
	m.cur = scrReports
	s, _ := reportsPanel(m)
	t.Logf("INFORMES\n%s", s)
}

// battleReport manda acorazados a una colonia de la ACU, la deja llegar y devuelve el
// informe de combate que recibe el jugador.
func battleReport(t *testing.T, m *Model, clock *time.Time) engine.Report {
	t.Helper()
	p := m.Planet()
	p.Ships = map[string]int{"battleship": 10}
	p.Res = engine.Resources{0, 0, 100000}
	var target *engine.Planet
	for _, q := range m.U.Planets {
		if q.Owner == "acu" {
			target = q
			break
		}
	}
	target.Defense = map[string]int{"laser_turret": 12}
	target.Res = engine.Resources{40000, 20000, 0}
	err := m.U.Apply(engine.Command{Kind: engine.CmdSendFleet, Player: PlayerID, Planet: p.ID, To: target.Coords,
		Mission: engine.MissionAttack, Ships: map[string]int{"battleship": 10}, Speed: 100}, *clock)
	if err != nil {
		t.Fatal(err)
	}
	*clock = m.U.Fleets[len(m.U.Fleets)-1].Arrive.Add(time.Second)
	m.Update(tickMsg(*clock))
	rs := m.U.Player(PlayerID).Reports
	if len(rs) == 0 || rs[len(rs)-1].Kind != engine.ReportCombat {
		t.Fatalf("sin informe de combate: %+v", rs)
	}
	return rs[len(rs)-1]
}

func TestBattleReportListedWithSwordIcon(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	r := battleReport(t, m, clock)
	m.cur = scrReports
	s, _ := reportsPanel(m)
	want := "VICTORIA"
	if r.Battle.Winner != engine.WinAttacker {
		want = "DERROTA"
	}
	for _, w := range []string{"⚔", "vs ", want} {
		if !strings.Contains(s, w) {
			t.Errorf("INFORMES sin %q:\n%s", w, s)
		}
	}
}

func TestBattleDetailShowsRoundsAndLoot(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	r := battleReport(t, m, clock)
	if sumRes(r.Battle.Loot) == 0 {
		t.Fatalf("la batalla no deja botín: %+v", r.Battle)
	}
	m.cur = scrReports
	s, _ := reportsPanel(m)
	for _, want := range []string{"RONDA 0/", "PÉRDIDAS", "BOTÍN", "VALORACIÓN LEDGER-7", "run.battle("} {
		if !strings.Contains(s, want) {
			t.Errorf("detalle de combate sin %q:\n%s", want, s)
		}
	}
}

func TestBattleReplayKeysAndReset(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	r := battleReport(t, m, clock)
	if len(r.Battle.Rounds) < 3 {
		t.Fatalf("batalla de %d rondas: hace falta una de 2 o más", len(r.Battle.Rounds)-1)
	}
	m.cur = scrReports
	reportsPanel(m) // primera vista: arranca la reproducción
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if s, _ := reportsPanel(m); !strings.Contains(s, "RONDA 1/") {
		t.Fatalf("→ no avanza a la ronda 1:\n%s", s)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if s, _ := reportsPanel(m); !strings.Contains(s, "RONDA 0/") {
		t.Fatalf("← desde la ronda 1 no vuelve al despliegue:\n%s", s)
	}
	m.Update(key("r"))
	m.frame += 2 * reportRoundFrames
	if s, _ := reportsPanel(m); !strings.Contains(s, "RONDA 2/") {
		t.Fatalf("r y dos rondas de reloj: no se ve la ronda 2:\n%s", s)
	}
}

func TestBattleReplayAdvancesWithFramesAndPauses(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	battleReport(t, m, clock)
	m.cur = scrReports
	reportsPanel(m)
	m.frame += reportRoundFrames
	if s, _ := reportsPanel(m); !strings.Contains(s, "RONDA 1/") {
		t.Fatalf("un intervalo de ronda sin avanzar:\n%s", s)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	m.frame += 5 * reportRoundFrames
	if s, _ := reportsPanel(m); !strings.Contains(s, "RONDA 1/") {
		t.Fatalf("pausada y la ronda sigue avanzando:\n%s", s)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	m.frame += reportRoundFrames
	if s, _ := reportsPanel(m); !strings.Contains(s, "RONDA 2/") {
		t.Fatalf("reanudada y no avanza:\n%s", s)
	}
}

func TestBattleActionsApplyOnly(t *testing.T) {
	m, clock := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	battleReport(t, m, clock)
	m.cur = scrReports
	reportsPanel(m)
	rs := reportList(m)
	var keys []string
	for _, k := range (&reportsScreen{}).acts(m, rs) {
		keys = append(keys, k.key)
	}
	if got := strings.Join(keys, ""); got != "ea" && got != "eag" && got != "eax" && got != "eaxg" {
		t.Fatalf("acciones de combate %q", got)
	}
	m.Update(key("c")) // colonizar no aplica a un combate
	if m.cur != scrReports || m.draft != nil {
		t.Fatalf("c sobre un combate: pantalla %d, borrador %+v", m.cur, m.draft)
	}
	m.Update(key("a"))
	if m.cur != scrFleet || m.draft == nil || m.draft.Mission != engine.MissionAttack {
		t.Fatalf("a sobre un combate propio: pantalla %d, borrador %+v", m.cur, m.draft)
	}
}

func TestBattleReportFitsPanel(t *testing.T) {
	m, clock := game(t)
	battleReport(t, m, clock)
	rs := m.U.Player(PlayerID).Reports
	rs[len(rs)-1].Debris = engine.Resources{1000, 1000, 0} // con escombros salen las cuatro acciones
	m.cur = scrReports
	for _, size := range [][2]int{{80, 24}, {160, 45}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		_, in := reportsPanel(m)
		fits(t, m.screens[scrReports].view(m, in.w, in.h), in.w, in.h)
	}
}

func TestOldSpyReportKeepsItsLook(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	m.U.Player(PlayerID).Reports = []engine.Report{{At: t0, Coords: engine.Coords{G: 1, S: 2, P: 3}, Target: "Rival",
		Owner: "Obsidian Mutual", Res: engine.Resources{1, 2, 3}}}
	m.cur = scrReports
	s, _ := reportsPanel(m)
	for _, want := range []string{"◉", "Rival", "Obsidian Mutual", "RECURSOS", "espiar de nuevo"} {
		if !strings.Contains(s, want) {
			t.Errorf("espionaje antiguo sin %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "⚔") || strings.Contains(s, "RONDA") {
		t.Errorf("espionaje antiguo con parte de combate:\n%s", s)
	}
}

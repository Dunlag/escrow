package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// setBuild pone niveles de edificios en la filial (el estado, no un comando: los
// tests de la guía no dependen de los tiempos de obra).
func setBuild(m *Model, levels map[string]int) {
	for id, lv := range levels {
		m.Planet().Buildings[id] = lv
	}
}

// count cuenta las líneas del ticker cuyo texto está en texts.
func count(m *Model, texts []string) int {
	n := 0
	for _, l := range m.led.lines {
		for _, t := range texts {
			if l.text == t {
				n++
			}
		}
	}
	return n
}

func overviewOf(m *Model) *overviewScreen { return m.screens[scrOverview].(*overviewScreen) }

func TestGuideStartsAtFirstStep(t *testing.T) {
	m, _ := game(t)
	if got := currentStep(m); got != 0 {
		t.Fatalf("paso actual %d, quería 0", got)
	}
}

func TestGuideAdvancesWithGridAndMines(t *testing.T) {
	m, _ := game(t)
	setBuild(m, map[string]int{"grid_plant": 1})
	if got := currentStep(m); got != 1 {
		t.Fatalf("con el Nodo nv 1: paso %d, quería 1", got)
	}
	setBuild(m, map[string]int{"ferrite_mine": 3, "silicon_mine": 2})
	if got := currentStep(m); got != 2 {
		t.Fatalf("con las minas: paso %d, quería 2 (Red sin déficit)", got)
	}
	// Nodo nv 4 da 117 de Red frente a los 64 que consumen las minas.
	setBuild(m, map[string]int{"grid_plant": 4})
	if got := currentStep(m); got != 3 {
		t.Fatalf("con la Red cubriendo el consumo: paso %d, quería 3", got)
	}
}

func TestGuideDeficitCaseShowsWarning(t *testing.T) {
	m, _ := game(t)
	m.Cfg.Calm = true
	setBuild(m, map[string]int{"plasma_extractor": 3}) // el caso del usuario: sin Nodo de la Red
	if got := currentStep(m); got != 0 {
		t.Fatalf("paso actual %d, quería 0 (Nodo de la Red)", got)
	}
	s := overviewOf(m).view(m, 160-14-2, 45-6-2)
	for _, want := range []string{"Déficit de Red: producción al 0 %", "Nodo de la Red nv 1", "no producen nada"} {
		if !strings.Contains(ansi.Strip(s), want) {
			t.Errorf("RESUMEN sin %q", want)
		}
	}
}

func TestGuideSaysEachStepOnce(t *testing.T) {
	m, _ := game(t)
	m.observe()
	if n := count(m, []string{guideSteps[0].said}); n != 0 {
		t.Fatalf("anuncia un paso no cumplido: %d veces", n)
	}
	setBuild(m, map[string]int{"grid_plant": 1})
	for range 3 {
		m.observe()
	}
	if n := count(m, []string{guideSteps[0].said}); n != 1 {
		t.Fatalf("paso 1 comentado %d veces, quería 1", n)
	}
}

func TestGuideDoesNotAnnounceDoneStepsOnStart(t *testing.T) {
	m, _ := game(t)
	setBuild(m, map[string]int{"grid_plant": 1})
	m.startGame(m.U) // partida reanudada con el Nodo ya construido
	m.observe()
	if n := count(m, []string{guideSteps[0].said}); n != 0 {
		t.Fatalf("al empezar anuncia un paso ya cumplido: %d veces", n)
	}
}

func TestGridDeficitRepeatsEveryFiveMinutes(t *testing.T) {
	m, clock := game(t)
	setBuild(m, map[string]int{"plasma_extractor": 3})
	warns := phrases["grid_negative"]
	m.observe()
	if n := count(m, warns); n != 1 {
		t.Fatalf("al empezar el déficit: %d avisos, quería 1", n)
	}
	*clock = clock.Add(4 * time.Minute)
	m.observe()
	if n := count(m, warns); n != 1 {
		t.Fatalf("a los 4 min: %d avisos, quería 1", n)
	}
	*clock = clock.Add(time.Minute)
	m.observe()
	if n := count(m, warns); n != 2 {
		t.Fatalf("a los 5 min: %d avisos, quería 2", n)
	}
	setBuild(m, map[string]int{"grid_plant": 4}) // se cubre el déficit: se calla
	*clock = clock.Add(10 * time.Minute)
	m.observe()
	if n := count(m, warns); n != 2 {
		t.Fatalf("sin déficit repite el aviso: %d", n)
	}
}

// fullGame deja la filial y el jugador con todos los objetivos cumplidos.
func fullGame(m *Model) {
	setBuild(m, map[string]int{"grid_plant": 4, "ferrite_mine": 3, "silicon_mine": 2,
		"plasma_extractor": 1, "lab": 1, "factory": 2, "shipyard": 1})
	pl := m.U.Player(PlayerID)
	pl.Research["computing"] = 1
	m.Planet().Defense = map[string]int{"laser_turret": 5}
	pl.Reports = append(pl.Reports, engine.Report{Kind: engine.ReportSpy, Owner: acuName})
}

func TestGuideShowsHistoryWhenAllDone(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	fullGame(m)
	if got := currentStep(m); got != len(guideSteps) {
		t.Fatalf("paso actual %d con todo cumplido", got)
	}
	m.say("Última línea de prueba.")
	in := inner(m)
	s := ansi.Strip(overviewOf(m).view(m, in.w, in.h))
	if !strings.Contains(s, "HISTORIAL DE LEDGER-7") || !strings.Contains(s, "Última línea de prueba.") {
		t.Errorf("sin el historial:\n%s", s)
	}
	if strings.Contains(s, "OBJETIVOS DE LEDGER-7") {
		t.Error("sigue mostrando objetivos con todo cumplido")
	}
}

func TestGuideEnterGoesToCurrentStepScreen(t *testing.T) {
	m := wide(t)
	m.cur = scrOverview
	m.Update(key("enter"))
	if m.cur != guideSteps[0].scr {
		t.Fatalf("↵: pantalla %d, quería %d", m.cur, guideSteps[0].scr)
	}
	m.cur = scrOverview
	fullGame(m)
	m.Update(key("enter"))
	if m.cur != scrOverview {
		t.Errorf("↵ con todo cumplido salta a la pantalla %d", m.cur)
	}
}

func TestGuideClickOnCurrentStepGoesThere(t *testing.T) {
	m := wide(t)
	m.cur = scrOverview
	_, cur := overviewOf(m).column(m, splitW(m), inner(m).h, m.Planet().Res)
	if cur < 0 {
		t.Fatal("no hay fila del paso actual")
	}
	clickAt(m, 1, cur)
	if m.cur != guideSteps[0].scr {
		t.Errorf("clic en el paso actual: pantalla %d", m.cur)
	}
}

func splitW(m *Model) int {
	lw, _ := splitViewer(inner(m).w)
	return lw
}

func TestGuideBelowViewerShowsProduction(t *testing.T) {
	m := wide(t)
	in := inner(m)
	s := ansi.Strip(overviewOf(m).view(m, in.w, in.h))
	for _, want := range []string{"PRODUCCIÓN REAL Y ALMACENES", "llena en", "eficiencia"} {
		if !strings.Contains(s, want) {
			t.Errorf("panel bajo el visor sin %q", want)
		}
	}
}

// emptyRuns devuelve la racha más larga de filas vacías de la columna.
func emptyRuns(lines []string) int {
	best, run := 0, 0
	for _, l := range lines {
		if strings.TrimSpace(ansi.Strip(l)) == "" {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}

func TestGuideColumnHasNoBigGaps(t *testing.T) {
	m := wide(t)
	in := inner(m)
	lw := splitW(m)
	col, _ := overviewOf(m).column(m, lw, in.h, m.Planet().Res)
	if n := emptyRuns(col); n > 3 {
		t.Errorf("la columna de datos deja %d filas vacías seguidas:\n%s", n, strings.Join(col, "\n"))
	}
}

func TestGuideFitsAnySize(t *testing.T) {
	for _, size := range [][2]int{{MinW, MinH}, {160, 45}} {
		for _, done := range []bool{false, true} {
			m, _ := game(t)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			m.Cfg.Calm = true
			if done {
				fullGame(m)
			}
			m.apply(engine.CmdBuild, "ferrite_mine")
			in := inner(m)
			fits(t, overviewOf(m).view(m, in.w, in.h), in.w, in.h)
			fits(t, overviewOf(m).view(m, size[0]-14-2, size[1]-6-2), size[0]-14-2, size[1]-6-2)
		}
	}
}

func TestDeficitLineWraps(t *testing.T) {
	m, _ := game(t)
	for _, l := range wrapText(deficitLine(m, 0, 1), 30) {
		if lipgloss.Width(l) > 30 {
			t.Errorf("línea de %d celdas: %q", lipgloss.Width(l), l)
		}
	}
}

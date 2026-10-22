package tui

import (
	"math"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// TestBalanceEntriesHaveDesc: todo lo que el jugador compra, investiga o construye
// tiene una descripción corta que dice para qué sirve.
func TestBalanceEntriesHaveDesc(t *testing.T) {
	lists := []struct {
		name  string
		items []engine.ItemDef
	}{
		{"buildings", engine.Data.Buildings},
		{"research", engine.Data.Research},
		{"ships", engine.Data.Ships},
		{"npc_ships", engine.Data.NPCShips},
		{"defenses", engine.Data.Defenses},
	}
	for _, l := range lists {
		for _, d := range l.items {
			if n := utf8.RuneCountInString(d.Desc); n == 0 || n > 160 {
				t.Errorf("%s/%s: desc de %d caracteres (quiero 1–160)", l.name, d.ID, n)
			}
		}
	}
}

// emptyRun es la racha más larga de líneas vacías (sin texto) entre lines.
func emptyRun(lines []string) int {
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

// corpsColumn es la columna de datos de CORPORACIONES para la franquicia id, sin
// color, como la dibuja View (ranking y ficha).
func corpsColumn(m *Model, s *corpsScreen, id string) []string {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _ := splitViewer(in.w)
	s.sel = id
	rows := corpsRank(m)
	lines := append(s.rankLines(m, rows, id), s.ficha(m, rows, s.selected(rows), lw, in.h-corpsRankH)...)
	return lines
}

// TestCorpsFichaLeavesNoLongGaps: a 160×45 ninguna ficha deja más de 3 filas vacías
// seguidas, ni con la partida recién empezada ni con filiales y choques conocidos.
func TestCorpsFichaLeavesNoLongGaps(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	for _, id := range corpsIDs {
		if run := emptyRun(corpsColumn(m, s, id)); run > 3 {
			t.Errorf("%s: %d filas vacías seguidas en la ficha", id, run)
		}
	}
}

// TestCorpsPanelShowsPointsAndColonies: el panel bajo el visor a 160×45 da los puntos
// por categoría, las filiales y las colonias recientes.
func TestCorpsPanelShowsPointsAndColonies(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	s.sel = "htm"
	view, _ := corpsPanel(m)
	for _, want := range []string{"PUNTOS", "Economía", "Investigación", "Flota", "Defensa", "Filiales:", "colonias en 7 días"} {
		if !strings.Contains(view, want) {
			t.Errorf("CORPORACIONES sin %q en el panel:\n%s", want, view)
		}
	}
}

// TestCorpsPanelBarsFollowLeader: la barra de cada categoría va frente al líder de
// esa categoría: el líder la llena y la mitad de puntos, a mitad.
func TestCorpsPanelBarsFollowLeader(t *testing.T) {
	m, _ := game(t)
	s := &corpsScreen{}
	rows := []rankRow{{"htm", engine.Points{Economy: 100}}, {"obs", engine.Points{Economy: 50}}}
	economy := func(sel rankRow) int {
		return strings.Count(ansi.Strip(s.panel(m, rows, sel, 56)[1]), "█")
	}
	full, half := economy(rows[0]), economy(rows[1])
	if full == 0 || half < full/2-1 || half > full/2+1 {
		t.Errorf("barras: líder %d, mitad %d (quiero mitad de la llena)", full, half)
	}
}

// TestRecentColonies: cuenta las colonias de los últimos 7 días que el jugador conoce.
func TestRecentColonies(t *testing.T) {
	m, _ := game(t)
	now := m.U.Now
	pl := m.U.Player(PlayerID)
	htm := m.U.Player("htm").Name
	pl.Events = []engine.Event{
		{Kind: engine.EvColonized, At: now.AddDate(0, 0, -1), Detail: "nueva"},
		{Kind: engine.EvColonized, At: now.AddDate(0, 0, -8), Detail: "vieja"},
		{Kind: engine.EvNewsColony, At: now.AddDate(0, 0, -2), Detail: htm},
		{Kind: engine.EvNewsColony, At: now.AddDate(0, 0, -2), Detail: "Otra Corp"},
		{Kind: engine.EvNewsColony, At: now.AddDate(0, 0, -9), Detail: htm},
	}
	for _, tc := range []struct {
		id   string
		want int
	}{
		{PlayerID, 1},
		{"htm", 1},
		{"obs", 0},
	} {
		if got := recentColonies(m, tc.id); got != tc.want {
			t.Errorf("colonias de %s: %d, quiero %d", tc.id, got, tc.want)
		}
	}
}

// TestCorpsPanelAndMarketPanelShowAt160: el panel aparece en CORPORACIONES y en MERCADO
// a 160×45, y no aparece a 80×24, donde no hay visor.
func TestCorpsPanelAndMarketPanelShowAt160(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	in := inner(m)
	if view := ansi.Strip(f.view(m, in.w, in.h)); !strings.Contains(view, "EXISTENCIAS DE KIRU") {
		t.Errorf("MERCADO sin panel de existencias a 160×45:\n%s", view)
	}
	m, f = openMarket(t, 80, 24)
	in = inner(m)
	if view := ansi.Strip(f.view(m, in.w, in.h)); strings.Contains(view, "EXISTENCIAS DE KIRU") {
		t.Errorf("MERCADO a 80×24 no debería tener panel")
	}
}

// TestMarketColumnLeavesNoLongGaps: a 160×45 la columna del mercado no deja más de 3
// filas vacías seguidas.
func TestMarketColumnLeavesNoLongGaps(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	in := inner(m)
	lw, _ := splitViewer(in.w)
	lines := f.body(m, lw, in.h)
	if run := emptyRun(lines); run > 3 {
		t.Errorf("%d filas vacías seguidas en el mercado", run)
	}
}

// TestMarketReceiveLadderMatchesEngine: "CUÁNTO RECIBO" da lo mismo que el motor.
func TestMarketReceiveLadderMatchesEngine(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	value, fee, _ := m.U.Market(m.U.Player(PlayerID))
	g, tt := f.pair()
	want := num(math.Floor(1000 * value[g] / value[tt] * (1 - fee)))
	in := inner(m)
	lw, _ := splitViewer(in.w)
	for _, l := range f.body(m, lw, in.h) {
		l = ansi.Strip(l)
		if strings.Contains(l, num(1000)+" "+resAbbr[g]) {
			if !strings.Contains(l, "→ "+want+" "+resAbbr[tt]) {
				t.Errorf("1.000 %s no da %s %s según el motor: %q", resAbbr[g], want, resAbbr[tt], l)
			}
			return
		}
	}
	t.Errorf("CUÁNTO RECIBO sin la fila de 1.000 %s", resAbbr[g])
}

// TestPanelsDoNotTakeClicks: los clics en el panel de bajo el visor no cambian nada
// ni en CORPORACIONES ni en MERCADO.
func TestPanelsDoNotTakeClicks(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	s.sel = "htm"
	in := inner(m)
	lw, _ := splitViewer(in.w)
	clickAt(m, lw+2, 32) // zona del panel, bajo el visor
	if s.sel != "htm" {
		t.Errorf("un clic en el panel de CORPORACIONES cambió la franquicia a %q", s.sel)
	}

	m, f := openMarket(t, 160, 45)
	clickAt(m, lw+2, 5)
	if f.focus != fAmount || f.set {
		t.Errorf("un clic en el panel del mercado cambió el formulario (foco %d)", f.focus)
	}
}

// TestCorpsAndMarketFitAtTwoSizes: CORPORACIONES y MERCADO caben en 80×24 y 160×45 y
// ocupan toda la altura sin pasarse.
func TestCorpsAndMarketFitAtTwoSizes(t *testing.T) {
	for _, sz := range [][2]int{{MinW, MinH}, {160, 45}} {
		m, _ := game(t)
		m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		s := corpsOf(t, m)
		_, _, panel, _ := layout(m.w, m.h)
		in := panel.inner()
		for _, id := range corpsIDs {
			s.sel = id
			fits(t, s.view(m, in.w, in.h), in.w, in.h)
		}
		_, f := openMarket(t, sz[0], sz[1])
		in = inner(m)
		fits(t, f.view(m, in.w, in.h), in.w, in.h)
	}
}

// TestDumpCorpsAndMarket dibuja CORPORACIONES y MERCADO a 160×45 sin color para
// revisarlos a ojo: TUI_DUMP=1 go test -run DumpCorpsAndMarket -v ./tui
func TestDumpCorpsAndMarket(t *testing.T) {
	if os.Getenv("TUI_DUMP") == "" {
		t.Skip("TUI_DUMP=1 para ver CORPORACIONES y MERCADO")
	}
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m).sel = "htm"
	m.cur = len(m.screens) - 1
	t.Logf("CORPORACIONES\n%s", ansi.Strip(m.View().Content))
	m, _ = openMarket(t, 160, 45)
	typeDigits(m, "1500")
	t.Logf("MERCADO\n%s", ansi.Strip(m.View().Content))
}

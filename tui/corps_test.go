package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// corpsOf devuelve la pantalla CORPORACIONES y la deja en primer plano.
func corpsOf(t *testing.T, m *Model) *corpsScreen {
	t.Helper()
	for i, sc := range m.screens {
		if s, ok := sc.(*corpsScreen); ok {
			m.cur = i
			return s
		}
	}
	t.Fatal("no hay pantalla CORPORACIONES")
	return nil
}

// corpsPanel devuelve el panel de CORPORACIONES sin color y su zona útil.
func corpsPanel(m *Model) (string, rect) {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	for _, sc := range m.screens {
		if s, ok := sc.(*corpsScreen); ok {
			return ansi.Strip(s.view(m, in.w, in.h)), in
		}
	}
	return "", in
}

// rankLines son las líneas del ranking (las 7 primeras del panel).
func rankLines(s string) []string {
	lines := strings.Split(s, "\n")
	return append(lines, make([]string, max(0, 7-len(lines)))...)
}

// rowIndex dice en qué fila del ranking está la franquicia con ese nombre, o -1.
func rowIndex(lines []string, name string) int {
	for i, l := range lines[2:6] {
		if strings.Contains(l, name) {
			return i
		}
	}
	return -1
}

func TestCorpsRankingListsFourFranchisesWithoutACU(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m)
	s, in := corpsPanel(m)
	if in.h < 20 {
		t.Fatalf("panel demasiado bajo: %d", in.h)
	}
	lines := rankLines(s)
	for _, name := range []string{m.U.Player(PlayerID).Name, "Halvorsen-Tessaly Mining", "Obsidian Mutual", "Kiru Logistics"} {
		if rowIndex(lines, name) < 0 {
			t.Errorf("el ranking no lista %q:\n%s", name, strings.Join(lines, "\n"))
		}
	}
	if strings.Contains(strings.Join(lines, "\n"), "ACU") || strings.Contains(strings.Join(lines, "\n"), "Autoridad Colonial") {
		t.Errorf("el ranking lista la ACU:\n%s", strings.Join(lines, "\n"))
	}
}

func TestCorpsRankingFollowsPoints(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m)
	// Subimos mucho los edificios de la última corporación del ranking.
	last := ""
	worst := 1e18
	for _, id := range []string{"htm", "obs", "kiru"} {
		if s := engine.Score(m.U, id).Total; s < worst {
			worst, last = s, id
		}
	}
	p := m.U.PlanetsOf(last)[0]
	p.Buildings["ferrite_mine"] += 30
	s, _ := corpsPanel(m)
	lines := rankLines(s)
	name := m.U.Player(last).Name
	if rowIndex(lines, name) != 0 {
		t.Errorf("%s con más edificios no es primera:\n%s", name, strings.Join(lines, "\n"))
	}
}

func TestCorpsTrendArrowsFromScoreHistory(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m)
	m.U.Player("obs").Score = []float64{100, 150}
	m.U.Player("htm").Score = []float64{200, 100}
	m.U.Player("kiru").Score = []float64{5}
	s, _ := corpsPanel(m)
	lines := rankLines(s)
	rowOf := func(name string) string {
		i := rowIndex(lines, name)
		if i < 0 {
			t.Fatalf("sin fila %q", name)
		}
		return lines[2+i]
	}
	if r := rowOf("Obsidian Mutual"); !strings.Contains(r, "▲") {
		t.Errorf("obs sube y no muestra ▲: %q", r)
	}
	if r := rowOf("Halvorsen-Tessaly Mining"); !strings.Contains(r, "▼") {
		t.Errorf("htm baja y no muestra ▼: %q", r)
	}
	if r := rowOf("Kiru Logistics"); !strings.Contains(r, "—") {
		t.Errorf("kiru con un solo dato no muestra —: %q", r)
	}
}

func TestCorpsHostilityBarFollowsPlayerHostility(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m)
	m.U.Player("obs").Hostility = map[string]float64{PlayerID: 75}
	s, _ := corpsPanel(m)
	lines := rankLines(s)
	i := rowIndex(lines, "Obsidian Mutual")
	if i < 0 {
		t.Fatal("sin fila de obs")
	}
	if r := lines[2+i]; !strings.Contains(r, " 75") || !strings.Contains(r, "█") {
		t.Errorf("la barra de hostilidad no refleja 75: %q", r)
	}
	pi := rowIndex(lines, m.U.Player(PlayerID).Name)
	if r := lines[2+pi]; !strings.Contains(r, "—") {
		t.Errorf("el jugador no debe tener hostilidad: %q", r)
	}
}

func TestCorpsCursorMovesWithKeysAndSwitchesFicha(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m).sel = PlayerID // punto de partida conocido, sin depender del orden
	s, _ := corpsPanel(m)
	if strings.Contains(s, obsProfile()) {
		t.Fatal("la ficha de obs aparece sin seleccionarla")
	}
	// Subimos desde el jugador (último con 0 puntos) hasta obs (primera).
	for range 4 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		s, _ = corpsPanel(m)
		if strings.Contains(s, obsProfile()) {
			break
		}
	}
	if !strings.Contains(s, obsProfile()) {
		t.Fatalf("↓ no llega a la ficha de obs:\n%s", s)
	}
	m.Update(key("j")) // una fila más abajo: ya no es obs
	if s, _ = corpsPanel(m); strings.Contains(s, obsProfile()) {
		t.Errorf("j no mueve el cursor")
	}
	m.Update(key("k")) // y vuelve
	if s, _ = corpsPanel(m); !strings.Contains(s, obsProfile()) {
		t.Errorf("k no vuelve a la fila de obs")
	}
}

func TestCorpsCursorFollowsFranchiseWhenOrderChanges(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m)
	m.U.Player("obs").Hostility = nil
	s, in := corpsPanel(m)
	// Seleccionamos obs con clic en su fila.
	lines := rankLines(s)
	i := rowIndex(lines, "Obsidian Mutual")
	m.Update(click(in.x+4, in.y+2+i))
	// Ahora una corporación sube por encima de obs.
	for _, p := range m.U.PlanetsOf("htm") {
		p.Buildings["ferrite_mine"] += 50
	}
	s, _ = corpsPanel(m)
	if !strings.Contains(s, obsProfile()) {
		t.Errorf("el cursor no sigue a obs cuando cambia el orden:\n%s", s)
	}
	lines = rankLines(s)
	if r := lines[2+rowIndex(lines, "Obsidian Mutual")]; !strings.Contains(r, "▸") {
		t.Errorf("la fila de obs no está marcada: %q", r)
	}
}

func TestCorpsClickOnRowSelectsAndIgnoresViewer(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	corpsOf(t, m)
	_, in := corpsPanel(m)
	lw, _ := splitViewer(in.w)
	s, _ := corpsPanel(m)
	lines := rankLines(s)
	i := rowIndex(lines, "Kiru Logistics")
	// Clic en el visor (a la derecha de lw): no cambia la selección.
	m.Update(click(in.x+lw+2, in.y+2+i))
	if s2, _ := corpsPanel(m); strings.Contains(s2, kiruProfile()) {
		t.Fatal("un clic en el visor cambió la ficha")
	}
	m.Update(click(in.x+4, in.y+2+i))
	if s2, _ := corpsPanel(m); !strings.Contains(s2, kiruProfile()) {
		t.Errorf("el clic en la fila de Kiru no muestra su ficha")
	}
}

func TestCorpsCKeyOpensMarketOnlyForKiru(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	s.sel = "obs"
	m.Update(key("c"))
	if s.market.open {
		t.Fatal("c abrió el mercado con obs seleccionada")
	}
	if len(m.led.lines) == 0 {
		t.Error("c sin Kiru no avisa al jugador")
	}
	s.sel = "kiru"
	m.Update(key("c"))
	if !s.market.open {
		t.Fatal("c no abre el mercado con Kiru seleccionada")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if s.market.open {
		t.Error("esc no cierra el mercado")
	}
}

func TestCorpsGKeyGoesToFirstKnownFiliale(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	obs := m.U.Player("obs")
	c := m.U.PlanetsOf("obs")[0].Coords
	pl := m.U.Player(PlayerID)
	pl.Reports = append(pl.Reports, engine.Report{Kind: engine.ReportSpy, Owner: obs.Name, Coords: c, Target: "Filial"})
	s.sel = "obs"
	m.Update(key("g"))
	if m.cur != scrGalaxyIndex(m) {
		t.Fatalf("g no lleva a GALAXIA: pantalla %d", m.cur)
	}
	if got := m.screens[scrGalaxyIndex(m)].(*galaxyScreen).coords(); got != c {
		t.Errorf("galaxia en %v, quiero %v", got, c)
	}
}

func TestCorpsGWithoutKnownFilialeSaysSo(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	s.sel = "htm"
	before := m.cur
	m.Update(key("g"))
	if m.cur != before {
		t.Error("g sin filiales conocidas cambió de pantalla")
	}
	if len(m.led.lines) == 0 {
		t.Error("g sin filiales conocidas no avisa")
	}
}

func TestCorpsShowsKiruEmbargoAndIncomingAttack(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	m.U.Player("kiru").Hostility = map[string]float64{PlayerID: 85}
	s.sel = "kiru"
	view, _ := corpsPanel(m)
	if !strings.Contains(view, "EMBARGO") {
		t.Errorf("Kiru a 85 sin EMBARGO:\n%s", view)
	}
	target := m.Planet()
	m.U.Fleets = append(m.U.Fleets, &engine.Fleet{Owner: "obs", Origin: "obs-home", To: target.Coords,
		Mission: engine.MissionAttack, Ships: map[string]int{"light_fighter": 3},
		Depart: m.U.Now, Arrive: m.U.Now.Add(3600e9), Return: m.U.Now.Add(7200e9)})
	s.sel = "obs"
	view, _ = corpsPanel(m)
	if !strings.Contains(view, "ATAQUE EN CAMINO") {
		t.Errorf("sin ataque en camino de obs:\n%s", view)
	}
}

func TestCorpsShowsRecentBattles(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	pl := m.U.Player(PlayerID)
	c := m.Planet().Coords
	pl.Reports = append(pl.Reports, engine.Report{Kind: engine.ReportCombat, Coords: c, At: t0,
		Battle: &engine.BattleResult{Attacker: "Obsidian Mutual", Defender: pl.Name, Winner: engine.WinAttacker}})
	s.sel = "obs"
	view, _ := corpsPanel(m)
	for _, want := range []string{loreDate(t0), c.String(), "DERROTA"} {
		if !strings.Contains(view, want) {
			t.Errorf("sin %q en los choques de obs:\n%s", want, view)
		}
	}
}

func TestCorpsPlayerSummaryShowsCounts(t *testing.T) {
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	s := corpsOf(t, m)
	s.sel = PlayerID
	view, _ := corpsPanel(m)
	if !strings.Contains(view, "Filiales:") || !strings.Contains(view, "hostiles") {
		t.Errorf("el resumen del jugador no muestra filiales ni hostiles:\n%s", view)
	}
}

func TestCorpsFitsAtTwoSizes(t *testing.T) {
	for _, size := range [][2]int{{MinW, MinH}, {160, 45}} {
		m, _ := game(t)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		s := corpsOf(t, m)
		m.U.Player("obs").Hostility = map[string]float64{PlayerID: 90}
		_, _, panel, _ := layout(m.w, m.h)
		in := panel.inner()
		for _, id := range []string{"kiru", "obs", "htm", PlayerID} {
			s.sel = id
			out := s.view(m, in.w, in.h)
			fits(t, out, in.w, in.h)
			if n := len(strings.Split(out, "\n")); n != in.h {
				t.Errorf("%dx%d (%s): %d líneas, quiero %d (hueco)", size[0], size[1], id, n, in.h)
			}
		}
	}
}

// Textos de la ficha que identifican a cada corporación en los tests.
func obsProfile() string  { return "Aseguradora con ejército privado" }
func kiruProfile() string { return "Comerciante" }

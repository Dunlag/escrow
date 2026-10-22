package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// plainView dibuja la pantalla actual sin color.
func plainView(m *Model) string {
	in := inner(m)
	return ansi.Strip(m.screens[m.cur].view(m, in.w, in.h))
}

// sizeWindow cambia el tamaño de la terminal de la partida.
func sizeWindow(m *Model, w, h int) { m.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

// ---- AJUSTES: Fluidez ----

func TestFpsOptionCyclesWithKeys(t *testing.T) {
	m := settings(t)
	m.Update(key("j"))
	m.Update(key("j")) // Fluidez
	if m.Cfg.FPS != 0 || fpsChoice(m) != defaultFPS {
		t.Fatalf("sin elegir, la cadencia debe ser la de por defecto: %+v", m.Cfg)
	}
	steps := []struct {
		k    string
		want int
	}{{"enter", 120}, {"enter", 30}, {"enter", 60}, {"enter", 120}}
	for _, st := range steps {
		m.Update(key(st.k))
		if m.Cfg.FPS != st.want || m.fps() != st.want {
			t.Fatalf("tras %s: Cfg.FPS=%d fps()=%d, quiero %d", st.k, m.Cfg.FPS, m.fps(), st.want)
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.Cfg.FPS != 60 {
		t.Fatalf("← desde 120: %d", m.Cfg.FPS)
	}
	if got := LoadConfig(m.opts.SavePath); got.FPS != 60 {
		t.Fatalf("la cadencia no se guarda: %+v", got)
	}
}

func TestFpsOptionByClick(t *testing.T) {
	m := settings(t)
	in := inner(m)
	m.Update(click(in.x+2, in.y+optRow+optFPS))
	if m.Cfg.FPS != 120 {
		t.Fatalf("clic en Fluidez: %d fps", m.Cfg.FPS)
	}
	if got := LoadConfig(m.opts.SavePath); got.FPS != 120 {
		t.Fatalf("clic sin guardar: %+v", got)
	}
}

func TestFpsHintDependsOnCalm(t *testing.T) {
	m := settings(t)
	s := plainView(m)
	if !strings.Contains(s, "Fluidez: 60 fps") || !strings.Contains(s, "pruebe 60") {
		t.Errorf("sin la ayuda de Fluidez:\n%s", s)
	}
	m.Cfg.Calm = true
	if s := plainView(m); !strings.Contains(s, "en calma: 10 fps") {
		t.Errorf("en calma no se ve la cadencia:\n%s", s)
	}
}

func TestLoadConfigDropsUnknownFPS(t *testing.T) {
	m := settings(t)
	m.Cfg.FPS = 45
	m.saveConfig()
	if got := LoadConfig(m.opts.SavePath); got.FPS != 0 {
		t.Fatalf("una cadencia que no existe se conserva: %d", got.FPS)
	}
}

// ---- AJUSTES: historial de LEDGER-7 ----

func TestSettingsHistoryShowsSaidLinesNewestFirst(t *testing.T) {
	m := wide(t)
	m.Update(key("7"))
	m.say("primera orden de prueba")
	m.say("segunda orden de prueba")
	in := inner(m)
	s := ansi.Strip(m.screens[scrSettings].view(m, in.w, in.h))
	a, b := strings.Index(s, "primera orden"), strings.Index(s, "segunda orden")
	if a < 0 || b < 0 {
		t.Fatalf("el historial no muestra lo dicho:\n%s", s)
	}
	if b > a {
		t.Errorf("la más reciente debe ir arriba:\n%s", s)
	}
	fits(t, s, in.w, in.h)
}

func TestLedgerLinesStyles(t *testing.T) {
	m := wide(t)
	m.add(tickerLine{text: "noticia de prueba", style: styleNews})
	m.add(tickerLine{text: "peligro de prueba", style: styleDanger})
	got := ledgerLines(m, 60)
	if len(got) < 2 {
		t.Fatalf("pocas líneas: %q", got)
	}
	if s := ansi.Strip(got[0]); s != "peligro de prueba" {
		t.Errorf("la más reciente va primera: %q", s)
	}
	if s := ansi.Strip(got[1]); s != "▪ noticia de prueba" {
		t.Errorf("noticia sin ▪: %q", s)
	}
}

func TestSettingsLongPathWrapsWithoutCutting(t *testing.T) {
	m := settings(t)
	m.opts.SavePath = `C:\Users\ferna\AppData\Local\Temp\partidas\muy\largas\escrow-prueba\p.json.gz`
	for _, w := range []int{40, 64} {
		s := ansi.Strip((&settingsScreen{}).view(m, w, 30))
		fits(t, s, w, 30)
		flat := strings.Join(strings.Fields(s), "")
		if !strings.Contains(flat, strings.ReplaceAll(m.opts.SavePath, " ", "")) {
			t.Errorf("%d columnas: la ruta aparece cortada:\n%s", w, s)
		}
	}
}

func TestSettingsFitsAtBothSizes(t *testing.T) {
	m := wide(t)
	m.say("una línea bastante larga para el historial de LEDGER-7 en pantalla pequeña")
	for _, size := range [][2]int{{MinW, MinH}, {160, 45}} {
		sizeWindow(m, size[0], size[1])
		m.Update(key("7"))
		in := inner(m)
		fits(t, (&settingsScreen{}).view(m, in.w, in.h), in.w, in.h)
	}
}

// ---- FLOTA ----

func TestFleetYardCursorStaysVisibleAt80x24(t *testing.T) {
	m, _ := game(t)
	sizeWindow(m, MinW, MinH)
	m.Update(key("5"))
	last := engine.Data.Ships[len(engine.Data.Ships)-1]
	for range len(engine.Data.Ships) - 1 {
		m.Update(key("j"))
	}
	s := plainView(m)
	if !strings.Contains(s, last.Name) {
		t.Fatalf("el último de ASTILLERO no se ve con el cursor en él:\n%s", s)
	}
	in := inner(m)
	fits(t, s, in.w, in.h)
}

func TestFleetStatsInColumnAt80x24AndPanelAt160x45(t *testing.T) {
	m, _ := game(t)
	sizeWindow(m, MinW, MinH)
	m.Update(key("5"))
	if s := plainView(m); !strings.Contains(s, "ATQ") || !strings.Contains(s, "CASCO") {
		t.Errorf("a 80×24 faltan las stats del seleccionado:\n%s", s)
	}
	m = wide(t)
	m.Update(key("5"))
	s := plainView(m)
	if !strings.Contains(s, "ATQ") || !strings.Contains(s, "Sirve para") {
		t.Errorf("a 160×45 el panel no muestra la ficha:\n%s", s)
	}
}

func TestFleetFitsBothSizesInEverySection(t *testing.T) {
	for _, size := range [][2]int{{MinW, MinH}, {160, 45}} {
		m, _ := game(t)
		sizeWindow(m, size[0], size[1])
		m.Update(key("5"))
		for _, k := range []string{"a", "d", "s", "v"} {
			m.Update(key(k))
			in := inner(m)
			fits(t, m.screens[scrFleet].view(m, in.w, in.h), in.w, in.h)
		}
	}
}

func TestFleetFlightPanelShowsSelectedFleet(t *testing.T) {
	m, _ := fleetGame(t)
	m.Planet().Ships = map[string]int{"probe": 1}
	m.openFleet(rival(t, m).Coords, engine.MissionSpy)
	m.View() // consume el borrador
	sendSpy(m)
	if len(m.U.Fleets) != 1 {
		t.Fatalf("no sale la flota: %d", len(m.U.Fleets))
	}
	m.Update(key("v"))
	sizeWindow(m, 160, 45)
	s := plainView(m)
	for _, want := range []string{"Naves", "Llegada", "Carga", "Ruta"} {
		if !strings.Contains(s, want) {
			t.Errorf("EN VUELO sin %q bajo el visor:\n%s", want, s)
		}
	}
}

func TestFleetSendPanelShowsManifest(t *testing.T) {
	m, _ := fleetGame(t)
	p := m.Planet()
	p.Ships = map[string]int{"probe": 2}
	m.Update(key("5"))
	m.Update(key("s"))
	sizeWindow(m, 160, 45)
	sc := m.screens[scrFleet].(*fleetScreen)
	sc.send.ships = map[string]int{"probe": 2}
	sc.send.to = rival(t, m).Coords
	in := inner(m)
	s := ansi.Strip(sc.view(m, in.w, in.h))
	if !strings.Contains(s, "MANIFIESTO") || !strings.Contains(s, "Combustible") {
		t.Errorf("ENVIAR sin manifiesto bajo el visor:\n%s", s)
	}
	fits(t, s, in.w, in.h)
}

func TestItemPurposes(t *testing.T) {
	tests := []struct {
		id   string
		want []string
	}{
		{"light_fighter", []string{"fuego rápido contra", "carga 50"}},
		{"shield_dome", []string{"máx. 1 por filial"}},
		{"probe", []string{"carga"}},
	}
	for _, tt := range tests {
		d, ok := engine.Def(tt.id)
		if !ok {
			t.Fatalf("no existe %s", tt.id)
		}
		got := strings.Join(itemPurposes(d, false), " | ")
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q no tiene %q", tt.id, got, w)
			}
		}
	}
}

func TestItemInfoNeverCutsWords(t *testing.T) {
	m, _ := game(t)
	for _, d := range engine.Data.Ships {
		lines := itemInfo(m, d, 30, 1<<30, true)
		for _, l := range lines {
			if w := lipgloss.Width(ansi.Strip(l)); w > 30 {
				t.Errorf("%s: línea de %d celdas: %q", d.ID, w, ansi.Strip(l))
			}
		}
		if d.Desc == "" {
			continue
		}
		var got []string
		for _, l := range lines {
			got = append(got, strings.Fields(ansi.Strip(l))...)
		}
		if !strings.Contains(strings.Join(got, " "), strings.Join(strings.Fields(d.Desc), " ")) {
			t.Errorf("%s: la descripción llega partida: %q", d.ID, got)
		}
	}
}

func TestFleetPanelStatsCountAsItemInfo(t *testing.T) {
	m := wide(t)
	m.Update(key("5"))
	m.Update(key("d")) // DEFENSA
	s := plainView(m)
	if !strings.Contains(s, "ATQ") {
		t.Errorf("DEFENSA sin stats en el panel:\n%s", s)
	}
}

// ---- GALAXIA ----

func TestGalaxyFichaShowsSelectedPosition(t *testing.T) {
	m := wide(t)
	m.Update(key("4"))
	in := inner(m)
	s := ansi.Strip(m.screens[scrGalaxy].view(m, in.w, in.h))
	for _, want := range []string{"Dueño", "Campos", "Escombros", "Informe"} {
		if !strings.Contains(s, want) {
			t.Errorf("GALAXIA sin la ficha (%s):\n%s", want, s)
		}
	}
	fits(t, s, in.w, in.h)
}

func TestGalaxyFichaShowsReportAfterSpy(t *testing.T) {
	m, clock := fleetGame(t)
	target := spyObs(t, m, clock)
	sizeWindow(m, 160, 45)
	m.Update(key("4"))
	m.screens[scrGalaxy].(*galaxyScreen).goTo(target)
	in := inner(m)
	s := ansi.Strip(m.screens[scrGalaxy].view(m, in.w, in.h))
	if !strings.Contains(s, "del ") || strings.Contains(s, "ninguno: envíe") {
		t.Errorf("la ficha no reconoce el informe:\n%s", s)
	}
}

// ---- INFORMES ----

func TestReportsSummaryUnderViewer(t *testing.T) {
	m, clock := fleetGame(t)
	spyObs(t, m, clock)
	sizeWindow(m, 160, 45)
	m.Update(key("6"))
	s, in := reportsPanel(m)
	if !strings.Contains(s, "Recursos") || !strings.Contains(s, "Posición") {
		t.Errorf("INFORMES sin resumen bajo el visor:\n%s", s)
	}
	fits(t, s, in.w, in.h)
}

// ---- utilidades ----

func TestWrapStyledKeepsWords(t *testing.T) {
	text := "Agujero rentable en roca barata. Las bajas laborales se contabilizan como desgaste de material."
	lines := wrapStyled(lipgloss.NewStyle(), text, 20)
	for _, l := range lines {
		if lipgloss.Width(l) > 20 {
			t.Errorf("línea de %d celdas: %q", lipgloss.Width(l), l)
		}
	}
	if got := strings.Join(strings.Fields(strings.Join(lines, " ")), " "); got != text {
		t.Errorf("palabras cambiadas: %q", got)
	}
}

func TestFitBlocksStopsAtFirstThatDoesNotFit(t *testing.T) {
	got := fitBlocks(3, []string{"a"}, []string{"b", "c"}, []string{"d", "e"}, []string{"f"})
	if strings.Join(got, "") != "abc" {
		t.Errorf("fitBlocks = %q", got)
	}
}

func TestScrollTopKeepsCursorInRange(t *testing.T) {
	cases := []struct{ cur, top, n, rows, want int }{
		{0, 0, 9, 2, 0},
		{8, 0, 9, 2, 7},
		{3, 7, 9, 2, 3},
		{5, 4, 9, 2, 4},
		{4, 0, 3, 5, 0},
	}
	for _, c := range cases {
		if got := scrollTop(c.cur, c.top, c.n, c.rows); got != c.want {
			t.Errorf("scrollTop(%d,%d,%d,%d) = %d, quiero %d", c.cur, c.top, c.n, c.rows, got, c.want)
		}
	}
}

func TestPanelRespectsTimeAndSize(t *testing.T) {
	m := wide(t)
	m.Update(key("5"))
	sizeWindow(m, 160, 45)
	if !m.screens[scrFleet].(*fleetScreen).panelOn(m, inner(m).w, inner(m).h) {
		t.Error("a 160×45 debe haber panel bajo el visor de FLOTA")
	}
	sizeWindow(m, MinW, MinH)
	if m.screens[scrFleet].(*fleetScreen).panelOn(m, inner(m).w, inner(m).h) {
		t.Error("a 80×24 no hay visor ni panel")
	}
}

// TestDumpW3 vuelca cada pantalla completa (sin color) a $TUI_DUMP a 160×45 y 80×24:
// TUI_DUMP=C:/ruta/salida.txt go test -run DumpW3 ./tui
func TestDumpW3(t *testing.T) {
	path := os.Getenv("TUI_DUMP")
	if path == "" {
		t.Skip("TUI_DUMP=ruta para volcar las pantallas")
	}
	var b strings.Builder
	for _, size := range [][2]int{{160, 45}, {MinW, MinH}} {
		for i, k := range []string{"1", "2", "3", "4", "5", "6", "7"} {
			m, clock := fleetGame(t)
			spyObs(t, m, clock)
			sizeWindow(m, size[0], size[1])
			m.Update(key(k))
			if i == 4 {
				m.Update(key("a"))
			}
			fmt.Fprintf(&b, "===== %dx%d · %s =====\n%s\n", size[0], size[1], m.screens[m.cur].title(),
				ansi.Strip(m.viewHUD()))
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

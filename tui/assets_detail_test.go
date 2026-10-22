package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// itemIndex es la posición de id en items, o -1.
func itemIndex(items []engine.ItemDef, id string) int {
	for i, d := range items {
		if d.ID == id {
			return i
		}
	}
	return -1
}

// panelOf devuelve la vista de la pantalla s en la zona útil del panel.
func panelOf(m *Model, s screen) string {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	return s.view(m, in.w, in.h)
}

// dataGaps es la racha más larga de filas vacías en la columna de datos (la de la
// izquierda, la que no es el visor).
func dataGaps(out string, lw int) int {
	longest, run := 0, 0
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(ansi.Strip(ansi.Truncate(l, lw, ""))) == "" {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}

// Con la Red en déficit (un extractor de nivel 3 y ningún Nodo), la lista lo dice:
// el extractor "falta Red" y el Nodo de la Red sale recomendado.
func TestDeficitShowsRedInList(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	m.Planet().Buildings["plasma_extractor"] = 3
	out := ansi.Strip(panelOf(m, m.screens[scrAssets]))
	for _, want := range []string{"falta Red", "◆ recomendado"} {
		if !strings.Contains(out, want) {
			t.Errorf("sin %q con la Red en déficit:\n%s", want, out)
		}
	}
}

// Una mina con Red suficiente muestra su producción real en la lista, y en el
// detalle, lo que da subir un nivel.
func TestMineShowsProduction(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	m.Planet().Buildings["grid_plant"] = 3 // Red de sobra: si no, la mina saldría en déficit
	m.Planet().Buildings["ferrite_mine"] = 2
	s := &assetsScreen{}
	out := ansi.Strip(panelOf(m, s))
	var row string // la primera coincidencia es la fila; el detalle repite el nombre más abajo
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Mina de Ferrita") {
			row = l
			break
		}
	}
	if !strings.Contains(row, "FE/h") || strings.Contains(row, "falta Red") {
		t.Errorf("la fila de la mina no muestra su producción: %q", row)
	}
	s.list.cur = itemIndex(engine.Data.Buildings, "ferrite_mine")
	if out := ansi.Strip(panelOf(m, s)); !strings.Contains(out, "nv 2 → 3: +") || !strings.Contains(out, "FE/h") {
		t.Errorf("el detalle de la mina no dice +… FE/h:\n%s", out)
	}
}

// El detalle de un almacén dice cuánto sube la capacidad.
func TestStoreDetailShowsCapacity(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	s := &assetsScreen{}
	s.list.cur = itemIndex(engine.Data.Buildings, "ferrite_store")
	if out := ansi.Strip(panelOf(m, s)); !strings.Contains(out, "Capacidad") {
		t.Errorf("el detalle del almacén no muestra la capacidad:\n%s", out)
	}
}

// computing muestra su efecto en la investigación.
func TestComputingShowsEffect(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	s := &researchScreen{}
	s.list.cur = itemIndex(engine.Data.Research, "computing")
	if out := ansi.Strip(panelOf(m, s)); !strings.Contains(out, "−10 % de tiempo de I+D") {
		t.Errorf("I+D no muestra el efecto de computing:\n%s", out)
	}
}

// La tabla de los tres niveles siguientes va en el panel bajo el visor a 160×45.
func TestLevelTableInPanel(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	m.Update(key("2"))
	out := ansi.Strip(m.View().Content)
	for _, want := range []string{"PRÓXIMOS NIVELES", "nv 1", "nv 3", "Los tres juntos"} {
		if !strings.Contains(out, want) {
			t.Errorf("sin %q en el panel:\n%s", want, out)
		}
	}
}

// El detalle parte los textos por palabras y ninguna línea se corta a medias.
func TestWrapTextKeepsWords(t *testing.T) {
	for _, d := range engine.Data.Buildings {
		lines := wrapText(d.Desc, 30)
		for _, l := range lines {
			if lipgloss.Width(l) > 30 {
				t.Errorf("%s: línea de %d celdas: %q", d.ID, lipgloss.Width(l), l)
			}
		}
		if got, want := strings.Join(strings.Fields(strings.Join(lines, " ")), " "), strings.Join(strings.Fields(d.Desc), " "); got != want {
			t.Errorf("%s: el wrap cambia el texto:\n%q\n%q", d.ID, got, want)
		}
	}
}

// Ningún detalle, con ningún elemento seleccionado, se sale de la pantalla.
func TestDetailsFitEverySize(t *testing.T) {
	m, _ := game(t)
	for _, size := range [][2]int{{80, 24}, {160, 45}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, sc := range []struct {
			screen int
			n      int
		}{{scrAssets, len(engine.Data.Buildings)}, {scrResearch, len(engine.Data.Research)}} {
			m.cur = sc.screen
			for i := range sc.n {
				switch s := m.screens[sc.screen].(type) {
				case *assetsScreen:
					s.list.cur = i
				case *researchScreen:
					s.list.cur = i
				}
				fits(t, m.View().Content, size[0], size[1])
			}
		}
	}
}

// En 160×45 la columna de datos no deja más de 3 filas vacías seguidas, con la
// partida nueva y con la Red en déficit.
func TestDataColumnHasNoBigGaps(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true
	_, _, panel, _ := layout(m.w, m.h)
	lw, _ := splitViewer(panel.inner().w)
	for _, deficit := range []bool{false, true} {
		if deficit {
			m.Planet().Buildings["plasma_extractor"] = 3
		}
		for _, sc := range []screen{m.screens[scrAssets], m.screens[scrResearch]} {
			if g := dataGaps(panelOf(m, sc), lw); g > 3 {
				t.Errorf("%s (déficit %v): %d filas vacías seguidas", sc.title(), deficit, g)
			}
		}
	}
}

// Lo que se hace con tecla se puede hacer con el ratón: un clic en la fila la
// selecciona y el segundo la construye.
func TestClickBuildsSelectedAsset(t *testing.T) {
	m := wide(t)
	m.Update(key("2"))
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	m.Update(click(in.x+2, in.y)) // primera fila, Mina de Ferrita: ya es la seleccionada, así que se construye
	if j := m.Planet().Build; j == nil || j.Item != "ferrite_mine" {
		t.Fatalf("el clic no construyó la mina: %+v", j)
	}
}

// Error: "x" sobre un elemento que no está en cola no cancela lo que sí lo está.
func TestCancelOnlyQueuedItem(t *testing.T) {
	m, _ := game(t)
	m.Update(key("2"))
	m.Update(key("enter"))                       // Mina de Ferrita entra en obra
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // Mina de Silicio: no está en cola
	m.Update(key("x"))
	if j := m.Planet().Build; j == nil || j.Item != "ferrite_mine" {
		t.Fatalf("x sobre otro elemento tocó la cola: %+v", j)
	}
}

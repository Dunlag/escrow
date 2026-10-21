package art

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

var pal = Palette{
	Dim: lipgloss.Color("#5a5a7a"), Fg: lipgloss.Color("#d8d8f0"),
	Hi: lipgloss.Color("#00e5ff"), Accent: lipgloss.Color("#ff3355"),
}

// scenes son todas las escenas a comprobar. Cada worker añade aquí las suyas.
func scenes() []Scene {
	return []Scene{
		Planet(PlanetState{}),
		Planet(PlanetState{Mines: 12, Factory: 6, Grid: 8}),
	}
}

// plain dibuja las celdas sin color (para depurar y para medir anchuras).
func plain(cells []Cell, w, h int) string {
	var b strings.Builder
	for y := range h {
		for x := range w {
			r := cells[y*w+x].R
			if r == 0 {
				r = ' '
			}
			b.WriteRune(r)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestScenesVisibleAndDeterministic(t *testing.T) {
	const w, h = 40, 20
	for _, s := range scenes() {
		for _, at := range []float64{0, 5} {
			a, b := Render(s, at, w, h), Render(s, at, w, h)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s t=%v: no es determinista", s.Name, at)
			}
			n := 0
			for _, c := range a {
				if c.R != 0 {
					n++
				}
			}
			if frac := float64(n) / (w * h); frac < 0.05 || frac > 0.9 {
				t.Errorf("%s t=%v: ocupa el %.0f%% del visor\n%s", s.Name, at, frac*100, plain(a, w, h))
			}
		}
	}
}

func TestGlyphsAreOneCellWide(t *testing.T) {
	for _, r := range append(append([]rune{}, ramp...), '·', 0x2800, 0x28FF, '‹', '›') {
		if lipgloss.Width(string(r)) != 1 {
			t.Errorf("%q mide %d celdas", r, lipgloss.Width(string(r)))
		}
	}
}

func TestViewerSize(t *testing.T) {
	for _, sz := range [][2]int{{40, 20}, {48, 24}, {12, 5}} {
		w, h := sz[0], sz[1]
		body := Paint(Render(Planet(PlanetState{}), 1, w-2, h-2), w-2, h-2, pal, false)
		v := Viewer(body, w, h, "run.planet(kepler-4)", pal)
		lines := strings.Split(v, "\n")
		if len(lines) != h {
			t.Fatalf("%dx%d: %d líneas", w, h, len(lines))
		}
		for i, l := range lines {
			if lipgloss.Width(l) != w {
				t.Errorf("%dx%d línea %d: %d celdas", w, h, i, lipgloss.Width(l))
			}
		}
	}
}

func TestCollapseEndsInPromptLine(t *testing.T) {
	const w, h = 30, 10
	cells := Render(Planet(PlanetState{}), 0, w, h)
	half := Collapse(cells, w, h, 0.5, "run.x()")
	end := Collapse(cells, w, h, 1, "run.x()")
	out := plain(end, w, h)
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "run.x()") {
		t.Fatalf("colapso final:\n%s", out)
	}
	if plain(half, w, h) == plain(cells, w, h) {
		t.Error("a mitad de colapso no cambia nada")
	}
}

// TestDump escribe las escenas en texto plano: ART_DUMP=1 go test -run Dump -v ./tui/art
func TestDump(t *testing.T) {
	if os.Getenv("ART_DUMP") == "" {
		t.Skip("ART_DUMP=1 para ver las escenas")
	}
	for _, s := range scenes() {
		t.Logf("%s\n%s", s.Name, plain(Render(s, 2, 56, 26), 56, 26))
	}
}

func BenchmarkScene(b *testing.B) {
	for _, s := range scenes() {
		b.Run(s.Name, func(b *testing.B) {
			for i := 0; b.Loop(); i++ {
				Render(s, float64(i)/30, benchW, benchH)
			}
		})
	}
}

func BenchmarkPaint(b *testing.B) {
	cells := Render(Planet(PlanetState{}), 1, 40, 20)
	for b.Loop() {
		Paint(cells, 40, 20, pal, false)
	}
}

// Tamaño del benchmark: el visor real en una terminal de ~160 columnas.
const benchW, benchH = 74, 38

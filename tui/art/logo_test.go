package art

import "testing"

// El logo no tiene niveles: una sola variante, la palabra entera.
func logoScenes() []Scene { return []Scene{Logo()} }

func TestLogo(t *testing.T)      { checkScenes(t, logoScenes()) }
func BenchmarkLogo(b *testing.B) { benchScenes(b, logoScenes()) }
func TestDumpLogo(t *testing.T)  { dumpScenes(t, logoScenes()) }

// El tramo de píxeles de una fila (una sola caja) cubre exactamente sus píxeles.
func TestLogoLetterRuns(t *testing.T) {
	letter := logoLetterSDF([5]string{"██  █", "     ", "     ", "     ", "     "})
	for _, c := range []struct {
		name string
		p    Vec3
		in   bool
	}{
		{"primer píxel del tramo", V(-2, 2*logoStretch, 0), true},
		{"segundo píxel del tramo", V(-1, 2*logoStretch, 0), true},
		{"hueco entre tramos", V(0, 2*logoStretch, 0), false},
		{"píxel suelto", V(2, 2*logoStretch, 0), true},
		{"fila vacía", V(-2, 0, 0), false},
	} {
		if d := letter(c.p); (d < 0) != c.in {
			t.Errorf("%s: distancia %.2f, debería estar dentro=%v", c.name, d, c.in)
		}
	}
}

// Girando ±0,5 rad, la palabra sigue llenando más del 60 % del ancho del visor de 64×14.
func TestLogoFillsViewerWidth(t *testing.T) {
	const w, h = 62, 12 // visor de 64×14 menos el marco
	for _, at := range []float64{0, 1.96, 5.9} {
		cells := Render(Logo(), at, w, h)
		cols := 0
		for x := range w {
			for y := range h {
				if cells[y*w+x].R != 0 {
					cols++
					break
				}
			}
		}
		if cols*10 <= w*6 {
			t.Errorf("t=%v: ocupa %d de %d columnas\n%s", at, cols, w, plain(cells, w, h))
		}
	}
}

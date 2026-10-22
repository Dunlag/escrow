package art

import "testing"

// corpScenes son los logos de las tres corporaciones y uno desconocido (la esfera).
func corpScenes() []Scene {
	var list []Scene
	for _, id := range []string{"htm", "obs", "kiru", "nope"} {
		list = append(list, CorpLogo(id))
	}
	return list
}

func TestCorps(t *testing.T)          { checkScenes(t, corpScenes()) }
func BenchmarkCorpLogos(b *testing.B) { benchScenes(b, corpScenes()) }

func TestDumpCorpLogos(t *testing.T) { dumpScenes(t, corpScenes()) }

// TestCorpsDistinct comprueba que los tres logos se distinguen a 40×20 (no dibujan lo
// mismo) y que el desconocido es otra forma.
func TestCorpsDistinct(t *testing.T) {
	const w, h = 40, 20
	list := corpScenes()
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			a := plain(Render(list[i], 2, w, h), w, h)
			b := plain(Render(list[j], 2, w, h), w, h)
			if a == b {
				t.Errorf("%s y %s se dibujan igual a %dx%d:\n%s", list[i].Name, list[j].Name, w, h, a)
			}
		}
	}
}

// TestCorpsInsideRadius: ningún sólido sale de la esfera envolvente de su logo.
func TestCorpsInsideRadius(t *testing.T) {
	for _, s := range corpScenes() {
		for _, at := range []float64{0, 1.3, 2.5, 5} {
			f := s.Build(at)
			for x := -1.4; x <= 1.4; x += 0.05 {
				for y := -1.4; y <= 1.4; y += 0.05 {
					for z := -1.4; z <= 1.4; z += 0.05 {
						p := V(x, y, z)
						if p.Len() > s.Radius && f(p) < -1e-9 {
							t.Fatalf("%s t=%v: sólido en %v, fuera de Radius %v", s.Name, at, p, s.Radius)
						}
					}
				}
			}
		}
	}
}

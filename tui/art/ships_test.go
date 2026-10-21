package art

import "testing"

// shipScenes son las naves de flota, las de guerra, el dron y la desconocida. Las
// naves no tienen niveles ni obra en curso: cada una se comprueba en t=0 y t=5
// (checkScenes).
func shipScenes() []Scene {
	ids := []string{
		"small_cargo", "large_cargo", "colony_ship", "recycler", "probe",
		"light_fighter", "heavy_fighter", "cruiser", "battleship", "acu_drone",
	}
	list := make([]Scene, 0, len(ids)+1)
	for _, id := range ids {
		list = append(list, Ship(id))
	}
	return append(list, Ship("nope"))
}

func TestShips(t *testing.T)      { checkScenes(t, shipScenes()) }
func BenchmarkShips(b *testing.B) { benchScenes(b, shipScenes()) }

func TestDumpShips(t *testing.T) { dumpScenes(t, shipScenes()) }

// TestShipsInsideRadius comprueba que ningún sólido sale de la esfera envolvente:
// fuera de Radius, la distancia nunca es negativa (el visor no dibuja más allá).
func TestShipsInsideRadius(t *testing.T) {
	for _, s := range shipScenes() {
		for _, at := range []float64{0, 1.3, 2.5, 5} {
			f := s.Build(at)
			for x := -1.3; x <= 1.3; x += 0.05 {
				for y := -1.3; y <= 1.3; y += 0.05 {
					for z := -1.3; z <= 1.3; z += 0.05 {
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

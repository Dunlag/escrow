package art

import (
	"math"
	"testing"
)

// galaxyScenes son las variantes de la galaxia a comprobar: sin filial en ella,
// con la filial en el sistema seleccionado y con el sistema seleccionado lejos.
func galaxyScenes() []Scene {
	return []Scene{Galaxy(1, 1, 0), Galaxy(2, 30, 30), Galaxy(3, 60, 12)}
}

func TestGalaxyScene(t *testing.T) { checkScenes(t, galaxyScenes()) }

// BenchmarkGalaxyScene mide la galaxia y, en la misma ejecución, la filial a tamaño
// máximo como referencia: la galaxia debe quedarse en ≤ 1,3× la filial.
func BenchmarkGalaxyScene(b *testing.B) {
	benchScenes(b, planetScenes())
	benchScenes(b, galaxyScenes())
}

func TestDumpGalaxyScene(t *testing.T) { dumpScenes(t, galaxyScenes()) }

// TestSystemPosOnArms comprueba que cada sistema cae sobre un brazo (distancia de
// arco casi cero) y que no hay dos sistemas en el mismo punto.
func TestSystemPosOnArms(t *testing.T) {
	for _, arms := range []int{2, 3} {
		seen := map[Vec3]int{}
		for s := 1; s <= galaxySystems; s++ {
			p := systemPos(s, arms)
			if d := armDist(hypot(p.X, p.Z), math.Atan2(p.Z, p.X), arms); d > 1e-9 {
				t.Errorf("%d brazos, sistema %d: a %g del brazo", arms, s, d)
			}
			if o, ok := seen[p]; ok {
				t.Errorf("%d brazos: sistemas %d y %d en el mismo punto", arms, o, s)
			}
			seen[p] = s
		}
	}
}

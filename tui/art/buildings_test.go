package art

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"
)

// buildingVariants son las variantes a comprobar: cada edificio en los niveles 0,
// 1 y 8, y en construcción a la mitad. Un id desconocido también debe dibujarse.
func buildingVariants() []Scene {
	var list []Scene
	for _, id := range slices.Sorted(maps.Keys(bldModels)) {
		for _, lv := range []int{0, 1, 8} {
			list = append(list, named(Building(id, lv, -1), fmt.Sprintf("-nv%d", lv)))
		}
		list = append(list, named(Building(id, 1, 0.5), "-obra"))
	}
	return append(list, Building("nope", 0, -1))
}

// buildingHigh son los edificios en el nivel alto (el peor caso) y en obra a ese nivel.
func buildingHigh() []Scene {
	var list []Scene
	for _, id := range slices.Sorted(maps.Keys(bldModels)) {
		list = append(list, named(Building(id, 8, -1), "-nv8"))
		list = append(list, named(Building(id, 8, 0.5), "-obra8"))
	}
	return list
}

// named da a la escena un Name propio: el visor cambia de modelo cuando cambia el Name.
func named(s Scene, suffix string) Scene {
	s.Name += suffix
	return s
}

func TestBuildings(t *testing.T) { checkScenes(t, buildingVariants()) }

func BenchmarkBuildings(b *testing.B) { benchScenes(b, buildingHigh()) }

func TestDumpBuildings(t *testing.T) {
	var list []Scene
	for _, id := range slices.Sorted(maps.Keys(bldModels)) {
		list = append(list, named(Building(id, 8, -1), "-nv8"))
	}
	dumpScenes(t, list)
}

// TestArrayRadialNearest comprueba que Array y Radial evalúan solo la copia más
// cercana y que el resultado es el mismo que uniendo todas las copias (con esferas,
// la copia más cercana es la distancia exacta).
func TestArrayRadialNearest(t *testing.T) {
	ball := Sphere(0.1)
	arr := Array(ball, V(-0.5, 0, 0), V(0.5, 0, 0.5), [3]int{3, 1, 2})
	var grid []SDF
	for i := range 3 {
		for k := range 2 {
			grid = append(grid, Translate(ball, V(-0.5+0.5*float64(i), 0, 0.5*float64(k))))
		}
	}
	all := Union(grid...)
	for x := -1.5; x <= 1.5; x += 0.07 {
		for z := -1.5; z <= 1.5; z += 0.07 {
			p := V(x, 0.05, z)
			if a, b := arr(p), all(p); math.Abs(a-b) > 1e-9 {
				t.Fatalf("Array en %v: %v, unión %v", p, a, b)
			}
		}
	}
	for _, n := range []int{1, 2, 3, 5, 8} {
		body := Translate(ball, V(0.7, 0, 0))
		var ring []SDF
		for k := range n {
			ring = append(ring, RotateY(body, float64(k)*2*math.Pi/float64(n)))
		}
		rad, all := Radial(body, n), Union(ring...)
		for x := -1.2; x <= 1.2; x += 0.05 {
			for z := -1.2; z <= 1.2; z += 0.05 {
				p := V(x, 0.1, z)
				if a, b := rad(p), all(p); math.Abs(a-b) > 1e-9 {
					t.Fatalf("Radial(%d) en %v: %v, unión %v", n, p, a, b)
				}
			}
		}
	}
}

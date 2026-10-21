package art

import (
	"fmt"
	"maps"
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

package art

import "testing"

// researchScenes son los artefactos de I+D en niveles 0, 1 y 4, en reposo y en
// investigación, más un id desconocido.
func researchScenes() []Scene {
	var list []Scene
	for _, id := range []string{"grid_tech", "computing", "desconocido"} {
		for _, lvl := range []int{0, 1, 4} {
			for _, active := range []bool{false, true} {
				list = append(list, Research(id, lvl, active))
			}
		}
	}
	return list
}

func TestResearchArt(t *testing.T)      { checkScenes(t, researchScenes()) }
func BenchmarkResearchArt(b *testing.B) { benchScenes(b, researchScenes()) }
func TestDumpResearchArt(t *testing.T)  { dumpScenes(t, researchScenes()) }

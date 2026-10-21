package art

import "testing"

// defenseScenes son las cinco defensas y la desconocida.
func defenseScenes() []Scene {
	var list []Scene
	for _, id := range []string{"laser_turret", "ion_cannon", "gauss_cannon", "plasma_launcher", "shield_dome", "nope"} {
		list = append(list, Defense(id))
	}
	return list
}

func TestDefenses(t *testing.T)      { checkScenes(t, defenseScenes()) }
func BenchmarkDefenses(b *testing.B) { benchScenes(b, defenseScenes()) }

func TestDumpDefenses(t *testing.T) { dumpScenes(t, defenseScenes()) }

// battleScenes son batallas con los dos bandos llenos, uno solo y uno pequeño. Cada
// variante lleva su propio nombre en el test; Battle mantiene "battle".
func battleScenes() []Scene {
	return []Scene{
		named(Battle(10, 10), "-10v10"),
		named(Battle(10, 0), "-10v0"),
		named(Battle(0, 3), "-0v3"),
	}
}

func TestBattle(t *testing.T)      { checkScenes(t, battleScenes()) }
func BenchmarkBattle(b *testing.B) { benchScenes(b, battleScenes()) }

func TestDumpBattle(t *testing.T) { dumpScenes(t, battleScenes()) }

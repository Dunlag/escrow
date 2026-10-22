package ai

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Dunlag/escrow/engine"
)

var t0 = time.Date(2491, 1, 1, 0, 0, 0, 0, time.UTC)

// world crea una partida con IA y un jugador inactivo con una economía media
// (por encima de la protección de novato) y unas pocas torretas.
func world() (*engine.Universe, *engine.Planet) {
	u := engine.NewUniverse(42, 1, t0)
	u.Brain = Decide
	u.AddPlayer("p1", "Franquicia")
	p := u.PlanetsOf("p1")[0]
	p.Buildings = map[string]int{"ferrite_mine": 18, "silicon_mine": 16, "plasma_extractor": 10, "grid_plant": 18,
		"factory": 4, "shipyard": 4, "lab": 4, "ferrite_store": 3, "silicon_store": 3, "plasma_tank": 2}
	p.Defense = map[string]int{"laser_turret": 10}
	u.Player("p1").Research = map[string]int{"computing": 3, "grid_tech": 3, "chem_drive": 3}
	return u, p
}

// stats resume lo que hizo cada corporación.
type stats struct {
	planets, colonies map[string]int
	points0, points1  map[string]float64
	attacks, spies    map[string]int // por "corp→objetivo"
	negative          bool
}

func simulate(days int, prep ...func(*engine.Universe)) (*engine.Universe, stats) {
	u, _ := world()
	for _, f := range prep {
		f(u)
	}
	s := stats{planets: map[string]int{}, colonies: map[string]int{}, points0: map[string]float64{}, points1: map[string]float64{},
		attacks: map[string]int{}, spies: map[string]int{}}
	u.Brain = func(u *engine.Universe, pl *engine.Player) []engine.Command {
		cmds := Decide(u, pl)
		for _, c := range cmds {
			if c.Kind != engine.CmdSendFleet || u.PlanetAt(c.To) == nil {
				continue
			}
			key := pl.ID + "→" + u.PlanetAt(c.To).Owner
			switch c.Mission {
			case engine.MissionAttack:
				s.attacks[key]++
			case engine.MissionSpy:
				s.spies[key]++
			}
		}
		return cmds
	}
	for _, id := range []string{"htm", "obs", "kiru"} {
		s.planets[id] = len(u.PlanetsOf(id))
		s.points0[id] = engine.Score(u, id).Total
	}
	u.Advance(t0.Add(time.Duration(days) * 24 * time.Hour))
	for _, id := range []string{"htm", "obs", "kiru"} {
		s.colonies[id] = len(u.PlanetsOf(id)) - s.planets[id]
		s.points1[id] = engine.Score(u, id).Total
	}
	for _, p := range u.Planets {
		for _, r := range p.Res {
			if r < 0 {
				s.negative = true
			}
		}
	}
	return u, s
}

func TestSimulation30Days(t *testing.T) {
	start := time.Now()
	_, s := simulate(30)
	t.Logf("30 días en %v", time.Since(start))
	for _, id := range []string{"htm", "obs", "kiru"} {
		t.Logf("%s: puntos %.0f → %.0f, colonias +%d", id, s.points0[id], s.points1[id], s.colonies[id])
		if s.points1[id] < 1.5*s.points0[id] {
			t.Errorf("%s apenas crece", id)
		}
		if s.colonies[id] == 0 {
			t.Errorf("%s no coloniza", id)
		}
	}
	t.Logf("espionajes %v", s.spies)
	t.Logf("ataques %v", s.attacks)
	by := map[string]int{}
	for k, n := range s.attacks {
		by[strings.Split(k, "→")[0]] += n
	}
	if by["kiru"] != 0 || by["obs"] <= by["htm"] {
		t.Errorf("los perfiles no se notan: ataques por corporación %v", by)
	}
	if n := s.attacks["obs→p1"] + s.attacks["htm→p1"]; n > 6 {
		t.Errorf("ataques al jugador en 30 días = %d, quiero de vez en cuando (≤ 6)", n)
	}
	if s.negative {
		t.Error("recursos negativos")
	}
	if _, s2 := simulate(30); fmt.Sprintf("%+v", s) != fmt.Sprintf("%+v", s2) {
		t.Error("la simulación con IA no es determinista")
	}
}

// Con rencor alto, Obsidian va a por el jugador: primero lo espía.
func TestHostileCorpTargetsPlayer(t *testing.T) {
	_, s := simulate(10, func(u *engine.Universe) {
		u.Player("obs").Hostility = map[string]float64{"p1": 100}
	})
	t.Logf("espionajes %v, ataques %v", s.spies, s.attacks)
	if s.spies["obs→p1"] == 0 {
		t.Error("Obsidian, con rencor 100, no espía al jugador en 10 días")
	}
}

// Un jugador pequeño no recibe ni espionajes ni ataques.
func TestNoviceProtection(t *testing.T) {
	u := engine.NewUniverse(42, 1, t0)
	u.AddPlayer("p1", "Franquicia")
	u.Brain = func(u *engine.Universe, pl *engine.Player) []engine.Command {
		cmds := Decide(u, pl)
		for _, c := range cmds {
			if p := u.PlanetAt(c.To); c.Kind == engine.CmdSendFleet && p != nil && p.Owner == "p1" {
				t.Fatalf("%s envía %s contra un novato", pl.ID, c.Mission)
			}
		}
		return cmds
	}
	u.Advance(t0.Add(10 * 24 * time.Hour))
}

// plan solo ataca si gana la batalla simulada.
func TestPlanNeedsToWin(t *testing.T) {
	u, p := world()
	obs := u.Player("obs")
	base := u.PlanetsOf("obs")[0]
	b := &brain{u: u, pl: obs, prof: engine.Data.Corps["obs"], planets: u.PlanetsOf("obs"), safe: map[string]bool{}}
	rich := engine.Resources{1e6, 1e6, 1e6}
	cases := []struct {
		name    string
		ships   map[string]int
		defense map[string]int
		attack  bool
	}{
		{"pocos cazas contra muchas torretas", map[string]int{"light_fighter": 5}, map[string]int{"laser_turret": 100}, false},
		{"muchos cazas contra pocas torretas", map[string]int{"light_fighter": 200, "small_cargo": 20}, map[string]int{"laser_turret": 2}, true},
		{"sin naves de guerra", map[string]int{"small_cargo": 50}, map[string]int{}, false},
	}
	for _, c := range cases {
		base.Ships = c.ships
		base.Res = rich
		rep := &engine.Report{Coords: p.Coords, Res: rich, Ships: c.defense}
		fleet := b.plan(base, p, rep)
		if (fleet != nil) != c.attack {
			t.Errorf("%s: flota %v", c.name, fleet)
		}
		if fleet != nil && fleet["light_fighter"] >= c.ships["light_fighter"] {
			t.Errorf("%s: manda toda la flota (%v) cuando basta con menos", c.name, fleet)
		}
	}
}

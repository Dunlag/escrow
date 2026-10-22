package engine

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2491, 1, 1, 0, 0, 0, 0, time.UTC)

func newGame(speed float64) (*Universe, *Planet) {
	u := NewUniverse(42, speed, t0)
	u.AddPlayer("p1", "Test")
	return u, u.Planet("p1-home")
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func build(u *Universe, item string, at time.Time) error {
	return u.Apply(Command{Kind: CmdBuild, Player: "p1", Planet: "p1-home", Item: item}, at)
}

func TestCost(t *testing.T) {
	for _, c := range []struct {
		id    string
		level int
		want  Resources
	}{
		{"ferrite_mine", 1, Resources{60, 15, 0}},
		{"ferrite_mine", 2, Resources{90, 22.5, 0}},
		{"lab", 3, Resources{800, 1600, 800}},
	} {
		if got := Cost(c.id, c.level); got != c.want {
			t.Errorf("Cost(%s,%d) = %v, quiero %v", c.id, c.level, got, c.want)
		}
	}
}

func TestBaseIncomeAndSpeed(t *testing.T) {
	for _, speed := range []float64{1, 10} {
		u, p := newGame(speed)
		u.Advance(t0.Add(time.Hour))
		if want := 500 + 30*speed; !near(p.Res[Ferrite], want) {
			t.Errorf("x%v: ferrita %v, quiero %v", speed, p.Res[Ferrite], want)
		}
	}
}

func TestBuildFlow(t *testing.T) {
	u, p := newGame(1)
	if err := build(u, "ferrite_mine", t0); err != nil {
		t.Fatal(err)
	}
	if !near(p.Res[Ferrite], 440) || !near(p.Res[Silicon], 485) {
		t.Fatalf("no se cobró: %v", p.Res)
	}
	if err := build(u, "silicon_mine", t0); !errors.Is(err, ErrBusy) {
		t.Fatalf("cola ocupada: err = %v", err)
	}
	u.Advance(p.Build.End)
	if p.Buildings["ferrite_mine"] != 1 || p.Build != nil {
		t.Fatalf("no terminó: %+v", p)
	}
}

func TestNoEnergyNoMineOutput(t *testing.T) {
	u, p := newGame(1)
	p.Buildings["ferrite_mine"] = 5 // sin Nodo de la Red: la mina no produce
	if r := u.Rates(p); !near(r[Ferrite], 30) {
		t.Errorf("sin Red: %v, quiero solo ingreso base 30", r[Ferrite])
	}
	p.Buildings["grid_plant"] = 5 // 20·L·1.1^L cubre 10·L·1.1^L
	if r := u.Rates(p); !near(r[Ferrite], 30+30*levelCurve(5)) {
		t.Errorf("con Red: %v", r[Ferrite])
	}
}

func TestStorageCap(t *testing.T) {
	u, p := newGame(1)
	u.Advance(t0.Add(10000 * time.Hour))
	if p.Res[Ferrite] != 10000 {
		t.Errorf("ferrita %v, quiero tope 10000", p.Res[Ferrite])
	}
}

func TestOwnership(t *testing.T) {
	u, _ := newGame(1)
	u.AddPlayer("p2", "Rival")
	err := u.Apply(Command{Kind: CmdBuild, Player: "p2", Planet: "p1-home", Item: "ferrite_mine"}, t0)
	if !errors.Is(err, ErrNotOwner) {
		t.Fatalf("err = %v", err)
	}
}

func TestResearchNeedsLabAndCancelRefunds(t *testing.T) {
	u, p := newGame(1)
	p.Res = Resources{5000, 5000, 5000}
	rs := Command{Kind: CmdResearch, Player: "p1", Planet: "p1-home", Item: "grid_tech"}
	if err := u.Apply(rs, t0); err == nil {
		t.Fatal("investigó sin laboratorio")
	}
	p.Buildings["lab"] = 1
	if err := u.Apply(rs, t0); err != nil {
		t.Fatal(err)
	}
	u.Apply(Command{Kind: CmdCancelResearch, Player: "p1", Planet: "p1-home"}, t0)
	if p.Res != (Resources{5000, 5000, 5000}) {
		t.Fatalf("reembolso: %v", p.Res)
	}
}

// Avanzar de golpe o a pasitos debe dar lo mismo: es la garantía del progreso offline.
func TestOfflineEqualsStepwise(t *testing.T) {
	a, pa := newGame(1)
	b, pb := newGame(1)
	pa.Buildings["grid_plant"], pb.Buildings["grid_plant"] = 3, 3
	build(a, "ferrite_mine", t0)
	build(b, "ferrite_mine", t0)
	end := t0.Add(48 * time.Hour)
	a.Advance(end)
	for t := t0; t.Before(end); t = t.Add(7 * time.Minute) {
		b.Advance(t)
	}
	b.Advance(end)
	for i := range pa.Res {
		if math.Abs(pa.Res[i]-pb.Res[i]) > 1e-6 {
			t.Errorf("recurso %d: de golpe %v, a pasos %v", i, pa.Res[i], pb.Res[i])
		}
	}
}

// greedy juega 30 días con una estrategia tonta: Red si falta, si no la mina más barata.
func greedy(u *Universe, p *Planet, end time.Time) {
	mines := []string{"ferrite_mine", "silicon_mine", "plasma_extractor", "lab", "factory"}
	for t := u.Now; t.Before(end); t = t.Add(time.Hour) {
		u.Advance(t)
		if prod, cons := u.Energy(p); cons >= prod {
			build(u, "grid_plant", t)
		}
		for _, m := range mines {
			if build(u, m, t) == nil {
				break
			}
		}
		u.Apply(Command{Kind: CmdResearch, Player: "p1", Planet: p.ID, Item: "grid_tech"}, t)
	}
	u.Advance(end)
}

func TestSimulation30DaysDeterministic(t *testing.T) {
	end := t0.Add(30 * 24 * time.Hour)
	var dumps [2][]byte
	for i := range dumps {
		u, p := newGame(10)
		greedy(u, p, end)
		for r, v := range p.Res {
			if v < 0 || math.IsNaN(v) {
				t.Fatalf("recurso %d inválido: %v", r, v)
			}
		}
		if p.Buildings["ferrite_mine"] < 5 {
			t.Errorf("la economía no despega: %v", p.Buildings)
		}
		raided := false
		for _, e := range u.Player("p1").Events {
			raided = raided || e.Kind == EvRaidIncoming
		}
		if !raided {
			t.Error("en 30 días ninguna incursión de drones")
		}
		dumps[i], _ = json.Marshal(u)
	}
	if string(dumps[0]) != string(dumps[1]) {
		t.Error("misma partida, distinto resultado: no es determinista")
	}
}

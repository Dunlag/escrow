package engine

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"
)

func rngN(n uint64) *rand.Rand { return rand.New(rand.NewPCG(7, n)) }

func TestBattleCases(t *testing.T) {
	cases := []struct {
		name     string
		att, def map[string]int
		winner   string
		rounds   int // 0 = no se comprueba
	}{
		{"sin defensores", map[string]int{"light_fighter": 1}, nil, WinAttacker, 0},
		{"el escudo hace rebotar", map[string]int{"probe": 5}, map[string]int{"shield_dome": 1}, WinDraw, maxRounds},
		{"aplastante", map[string]int{"battleship": 20}, map[string]int{"laser_turret": 10}, WinAttacker, 0},
		{"drones contra torretas", map[string]int{"acu_drone": 3}, map[string]int{"laser_turret": 5}, WinDefender, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := Battle(Side{Units: c.att}, Side{Units: c.def}, rngN(1))
			if r.Winner != c.winner {
				t.Errorf("ganador %q, quería %q (%+v)", r.Winner, c.winner, r.Rounds[len(r.Rounds)-1])
			}
			if c.rounds > 0 && len(r.Rounds)-1 != c.rounds {
				t.Errorf("%d rondas, quería %d", len(r.Rounds)-1, c.rounds)
			}
		})
	}
}

func TestBattleDeterministic(t *testing.T) {
	att := Side{Units: map[string]int{"light_fighter": 300, "cruiser": 40}, Tech: map[string]int{"weapons_tech": 3}}
	def := Side{Units: map[string]int{"laser_turret": 200, "heavy_fighter": 60, "ion_cannon": 10}}
	a, b := Battle(att, def, rngN(3)), Battle(att, def, rngN(3))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("misma semilla, distinta batalla")
	}
	if c := Battle(att, def, rngN(4)); reflect.DeepEqual(a.Rounds, c.Rounds) {
		t.Error("otra semilla da exactamente la misma batalla: ¿se usa el rng?")
	}
}

// El fuego rápido multiplica los disparos: 6 contra cazas ligeros da de media 6 disparos por crucero.
func TestRapidfireAddsShots(t *testing.T) {
	r := Battle(Side{Units: map[string]int{"cruiser": 100}}, Side{Units: map[string]int{"light_fighter": 5000}}, rngN(1))
	if s := r.Rounds[1].AttShots; s < 450 || s > 750 {
		t.Errorf("disparos de 100 cruceros contra cazas: %d, quería ~600", s)
	}
	r = Battle(Side{Units: map[string]int{"cruiser": 100}}, Side{Units: map[string]int{"heavy_fighter": 5000}}, rngN(1))
	if s := r.Rounds[1].AttShots; s != 100 {
		t.Errorf("sin fuego rápido: %d disparos, quería 100", s)
	}
}

func TestDebrisAndRepair(t *testing.T) {
	r := Battle(Side{Units: map[string]int{"battleship": 50}},
		Side{Units: map[string]int{"laser_turret": 100, "light_fighter": 10}}, rngN(2))
	if r.Winner != WinAttacker {
		t.Fatalf("ganador %q", r.Winner)
	}
	// Solo los 10 cazas dejan escombros: 30 % de 30000 Fe y 10000 SQ.
	if want := (Resources{9000, 3000, 0}); r.Debris != want {
		t.Errorf("escombros %v, quería %v", r.Debris, want)
	}
	if n := r.Repaired["laser_turret"]; n < 55 || n > 85 {
		t.Errorf("torretas reparadas %d de 100, quería ~70", n)
	}
}

func TestPlunderRespectsCargo(t *testing.T) {
	cases := []struct {
		res  Resources
		room float64
		want Resources
	}{
		{Resources{1000, 1000, 1000}, 1e9, Resources{500, 500, 500}},
		{Resources{1000, 1000, 1000}, 300, Resources{100, 100, 100}},
		{Resources{10000, 0, 100}, 3000, Resources{2950, 0, 50}},
		{Resources{}, 1000, Resources{}},
	}
	for _, c := range cases {
		if got := plunder(c.res, c.room); got != c.want {
			t.Errorf("plunder(%v, %v) = %v, quería %v", c.res, c.room, got, c.want)
		}
	}
}

// Una flota de guerra ataca una colonia de la ACU, gana, saquea y vuelve con el botín.
func TestAttackMission(t *testing.T) {
	u, p := fleetGame(t)
	var acu *Planet
	for _, q := range u.Planets {
		if q.Owner == "acu" && q.Coords.G == p.Coords.G {
			acu = q
			break
		}
	}
	acu.Defense = map[string]int{"laser_turret": 3}
	acu.Res = Resources{40000, 20000, 0}
	p.Ships["battleship"] = 10
	p.Ships["large_cargo"] = 2
	if err := send(u, p, acu.Coords, MissionAttack, map[string]int{"battleship": 10, "large_cargo": 2}, Resources{}); err != nil {
		t.Fatal(err)
	}
	f := u.Fleets[len(u.Fleets)-1]
	u.Advance(f.Arrive)
	if e := lastEvent(u); e.Kind != EvBattleWon {
		t.Fatalf("último evento %+v", e)
	}
	r := u.Player("p1").Reports[len(u.Player("p1").Reports)-1]
	// Se lleva la mitad de lo que había al llegar (la colonia siguió produciendo durante el vuelo).
	if r.Kind != ReportCombat || r.Battle == nil || r.Battle.Loot[Ferrite] < 20000 || r.Battle.Loot[Silicon] < 10000 {
		t.Fatalf("informe %+v", r)
	}
	if l := r.Battle.Loot; math.Abs(acu.Res[Ferrite]-l[Ferrite]) > 1 || math.Abs(acu.Res[Silicon]-l[Silicon]) > 1 {
		t.Errorf("botín %v, a la colonia le quedan %v", l, acu.Res)
	}
	if len(u.Player("acu").Reports) == 0 {
		t.Error("el defensor no recibe el informe")
	}
	before := p.Res
	u.Advance(f.Return)
	if got := p.Res[Ferrite] - before[Ferrite]; got < 20000 {
		t.Errorf("el botín no llega a casa: +%v Fe", got)
	}
	if err := send(u, p, p.Coords, MissionAttack, map[string]int{"battleship": 1}, Resources{}); err == nil {
		t.Error("atacar una filial propia debería fallar")
	}
}

func TestAttackerWipedFleetDisappears(t *testing.T) {
	u, p := fleetGame(t)
	var corp *Planet
	for _, q := range u.Planets {
		if q.Owner == "htm" {
			corp = q
			break
		}
	}
	corp.Defense = map[string]int{"gauss_cannon": 50}
	if err := send(u, p, corp.Coords, MissionAttack, map[string]int{"small_cargo": 2}, Resources{}); err != nil {
		t.Fatal(err)
	}
	u.Advance(u.Fleets[len(u.Fleets)-1].Arrive)
	if e := lastEvent(u); e.Kind != EvBattleLost {
		t.Fatalf("último evento %+v", e)
	}
	for _, f := range u.Fleets {
		if f.Owner == "p1" {
			t.Errorf("la flota destruida sigue volando: %+v", f)
		}
	}
	if u.Debris[corp.Coords][Ferrite] < 1200 {
		t.Errorf("los cargueros destruidos no dejan escombros: %v", u.Debris[corp.Coords])
	}
}

func TestDefenseBuiltInShipyard(t *testing.T) {
	u, p := fleetGame(t)
	u.Player("p1").Research["shield_tech"] = 2
	cmd := Command{Kind: CmdBuildShips, Player: "p1", Planet: p.ID, Item: "laser_turret", Count: 2}
	if err := u.Apply(cmd, u.Now); err != nil {
		t.Fatal(err)
	}
	u.Advance(p.Yard.End.Add(time.Hour))
	if p.Defense["laser_turret"] != 2 || p.Ships["laser_turret"] != 0 {
		t.Errorf("defensa %v, naves %v", p.Defense, p.Ships)
	}
	dome := Command{Kind: CmdBuildShips, Player: "p1", Planet: p.ID, Item: "shield_dome", Count: 2}
	if err := u.Apply(dome, u.Now); err != ErrMax {
		t.Errorf("dos cúpulas: err = %v, quería ErrMax", err)
	}
	drone := Command{Kind: CmdBuildShips, Player: "p1", Planet: p.ID, Item: "acu_drone", Count: 1}
	if err := u.Apply(drone, u.Now); err != ErrUnknownItem {
		t.Errorf("fabricar drones: err = %v", err)
	}
	if err := send(u, p, free(t, u, p.Coords), MissionDeploy, map[string]int{"laser_turret": 1}, Resources{}); err == nil {
		t.Error("una defensa no puede volar")
	}
}

// Una filial grande atrae drones; con torretas, la incursión se repele.
func TestRaidArrivesAndIsRepelled(t *testing.T) {
	u, p := fleetGame(t)
	p.Buildings["ferrite_mine"] = 30
	p.Defense = map[string]int{"laser_turret": 20}
	u.Advance(u.NextRaid)
	if e := lastEvent(u); e.Kind != EvRaidIncoming || e.Coords != p.Coords {
		t.Fatalf("no hay aviso de incursión: %+v", e)
	}
	var raid *Fleet
	for _, f := range u.Fleets {
		if f.Owner == "acu" {
			raid = f
		}
	}
	if raid == nil || raid.Ships["acu_drone"] != usedFields(p)/15 {
		t.Fatalf("flota de drones %+v", raid)
	}
	u.Advance(raid.Arrive)
	if e := lastEvent(u); e.Kind != EvRaidRepelled {
		t.Fatalf("último evento %+v", e)
	}
	// Los drones derribados dejan escombros en la órbita: se reciclan sin salir de casa.
	if err := send(u, p, p.Coords, MissionRecycle, map[string]int{"recycler": 1}, Resources{}); err != nil {
		t.Errorf("reciclar los escombros de la propia filial: %v", err)
	}
	u.Advance(raid.Return)
	for _, f := range u.Fleets {
		if f == raid {
			t.Error("los drones no se desmontan al volver")
		}
	}
}

func TestSmallPlanetsAreNotRaided(t *testing.T) {
	u, _ := newGame(1)
	u.Advance(t0.Add(10 * 24 * time.Hour))
	if u.Raids == 0 {
		t.Fatal("no se programan incursiones")
	}
	for _, f := range u.Fleets {
		if f.Owner == "acu" {
			t.Errorf("una filial recién fundada recibe drones: %+v", f)
		}
	}
}

func TestCounterSpyCanDownProbes(t *testing.T) {
	u, p := fleetGame(t)
	var corp *Planet
	for _, q := range u.Planets {
		if q.Owner == "kiru" {
			corp = q
			break
		}
	}
	corp.Ships = map[string]int{"light_fighter": 1000} // probabilidad del 100 % con 1 satélite
	if err := send(u, p, corp.Coords, MissionSpy, map[string]int{"probe": 1}, Resources{}); err != nil {
		t.Fatal(err)
	}
	u.Advance(u.Fleets[len(u.Fleets)-1].Arrive)
	if e := lastEvent(u); e.Kind != EvProbesLost {
		t.Fatalf("último evento %+v", e)
	}
	reps := u.Player("p1").Reports
	if len(reps) < 2 || reps[len(reps)-2].Kind != ReportSpy || reps[len(reps)-1].Kind != ReportCombat {
		t.Errorf("faltan el informe de espionaje y el de combate: %d informes", len(reps))
	}
}

// Avanzar de golpe da lo mismo que a pasos, también con incursiones y batallas.
func TestWarOfflineEqualsStepwise(t *testing.T) {
	run := func(step time.Duration) []byte {
		u, p := fleetGame(t)
		p.Buildings["ferrite_mine"] = 40
		p.Defense = map[string]int{"laser_turret": 1}
		end := t0.Add(6 * 24 * time.Hour)
		if step > 0 {
			for t := t0; t.Before(end); t = t.Add(step) {
				u.Advance(t)
			}
		}
		u.Advance(end)
		round := func(r *Resources) {
			for i := range r {
				r[i] = math.Round(r[i]*1000) / 1000
			}
		}
		for _, q := range u.Planets {
			round(&q.Res)
		}
		for _, pl := range u.Players {
			for i := range pl.Reports {
				round(&pl.Reports[i].Res)
			}
		}
		b, _ := json.Marshal(u)
		return b
	}
	a, b := string(run(0)), string(run(13*time.Minute))
	if a != b {
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		t.Errorf("las incursiones dependen de cómo se avance el tiempo:\n%s\n%s", a[max(0, i-300):min(len(a), i+100)], b[max(0, i-300):min(len(b), i+100)])
	}
}

func BenchmarkBattle10k(b *testing.B) {
	att := Side{Units: map[string]int{"light_fighter": 6000, "cruiser": 3000, "battleship": 1000}}
	def := Side{Units: map[string]int{"laser_turret": 6000, "heavy_fighter": 3000, "gauss_cannon": 1000}}
	for i := range b.N {
		Battle(att, def, rngN(uint64(i)))
	}
}

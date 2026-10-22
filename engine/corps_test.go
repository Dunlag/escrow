package engine

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

// corpPlanet es la primera filial de la corporación id.
func corpPlanet(t *testing.T, u *Universe, id string) *Planet {
	t.Helper()
	ps := u.PlanetsOf(id)
	if len(ps) == 0 {
		t.Fatalf("%s sin filiales", id)
	}
	return ps[0]
}

func TestThinkRunsBrainOnSchedule(t *testing.T) {
	u, _ := newGame(1)
	var htm *Planet
	for _, p := range u.PlanetsOf("htm") {
		if usedFields(p) < p.Fields {
			htm = p
			break
		}
	}
	var turns []string
	var at []time.Time
	u.Brain = func(u *Universe, pl *Player) []Command {
		turns = append(turns, pl.ID)
		at = append(at, u.Now)
		return []Command{{Kind: CmdBuild, Planet: htm.ID, Item: "ferrite_mine"}}
	}
	htm.Res = Resources{1e9, 1e9, 1e9}
	before := htm.Buildings["ferrite_mine"]
	u.Advance(t0.Add(thinkEvery - time.Second))
	if len(turns) != 0 {
		t.Fatalf("turno antes de hora: %v", turns)
	}
	u.Advance(t0.Add(thinkEvery))
	if !reflect.DeepEqual(turns, []string{"htm", "obs", "kiru"}) {
		t.Fatalf("turnos = %v, quiero las tres corporaciones en orden", turns)
	}
	if !at[0].Equal(t0.Add(thinkEvery)) {
		t.Fatalf("turno en %v", at[0])
	}
	if htm.Build == nil || htm.Build.Level != before+1 {
		t.Fatalf("el comando de la IA no se ejecutó: %+v", htm.Build)
	}
	if !u.NextThink.Equal(t0.Add(2 * thinkEvery)) {
		t.Fatalf("NextThink = %v", u.NextThink)
	}
}

// Con IA, avanzar de golpe da lo mismo que a pasos.
func TestBrainOfflineEqualsStepwise(t *testing.T) {
	brain := func(u *Universe, pl *Player) []Command {
		var out []Command
		for _, p := range u.PlanetsOf(pl.ID) {
			out = append(out, Command{Kind: CmdBuild, Planet: p.ID, Item: "silicon_mine"})
		}
		return out
	}
	a, _ := newGame(10)
	b, _ := newGame(10)
	a.Brain, b.Brain = brain, brain
	end := t0.Add(5 * 24 * time.Hour / 10)
	a.Advance(end)
	for t := t0; t.Before(end); t = t.Add(13 * time.Minute) {
		b.Advance(t)
	}
	b.Advance(end)
	for _, u := range []*Universe{a, b} { // integrar en un tramo o en muchos difiere en el último bit
		for _, q := range u.Planets {
			for i := range q.Res {
				q.Res[i] = math.Round(q.Res[i])
			}
		}
	}
	if !reflect.DeepEqual(a.Planets, b.Planets) || a.Thinks != b.Thinks {
		t.Fatal("con IA, avanzar de golpe y a pasos difieren")
	}
	if a.Thinks != 60 {
		t.Fatalf("Thinks = %d, quiero 60 (5 días a x10, cada 2 h)", a.Thinks)
	}
}

func TestHostilityRisesAndDecays(t *testing.T) {
	u, _ := newGame(1)
	obs := u.Player("obs")
	base := Data.Corps["obs"].Hostility
	if Hostility(obs, "p1") != base {
		t.Fatalf("rencor inicial = %v, quiero %v", Hostility(obs, "p1"), base)
	}
	u.provoke("obs", "p1", 30)
	if got := Hostility(obs, "p1"); got != base+30 {
		t.Fatalf("tras provocar = %v", got)
	}
	u.provoke("obs", "p1", 1000)
	if got := Hostility(obs, "p1"); got != 100 {
		t.Fatalf("el rencor no se limita a 100: %v", got)
	}
	u.provoke("acu", "p1", 50) // la ACU no guarda rencor
	if u.Player("acu").Hostility != nil {
		t.Fatal("la ACU acumula rencor")
	}
	u.Advance(t0.Add(24 * time.Hour))
	want := base + (100-base)*0.9
	if got := Hostility(obs, "p1"); got < want-0.01 || got > want+0.01 {
		t.Fatalf("tras un día = %v, quiero %v", got, want)
	}
}

func TestAttackWarnsAndProvokes(t *testing.T) {
	u, p := fleetGame(t)
	p.Ships["light_fighter"] = 50
	obs := corpPlanet(t, u, "obs")
	if err := send(u, p, obs.Coords, MissionAttack, map[string]int{"light_fighter": 50}, Resources{}); err != nil {
		t.Fatal(err)
	}
	ev := u.Player("obs").Events
	if len(ev) == 0 || ev[len(ev)-1].Kind != EvAttackIncoming || ev[len(ev)-1].Detail != "Test" {
		t.Fatalf("sin aviso de ataque: %+v", ev)
	}
	u.Advance(u.Fleets[0].Arrive)
	if got := Hostility(u.Player("obs"), "p1"); got != Data.Corps["obs"].Hostility+30 {
		t.Fatalf("rencor tras el ataque = %v", got)
	}
}

func TestSpyIsNoticed(t *testing.T) {
	u, p := fleetGame(t)
	kiru := corpPlanet(t, u, "kiru")
	kiru.Ships = nil // sin naves no derriba los satélites
	if err := send(u, p, kiru.Coords, MissionSpy, map[string]int{"probe": 1}, Resources{}); err != nil {
		t.Fatal(err)
	}
	u.Advance(u.Fleets[0].Arrive)
	ev := u.Player("kiru").Events
	if len(ev) == 0 || ev[len(ev)-1].Kind != EvSpied || ev[len(ev)-1].Coords != kiru.Coords {
		t.Fatalf("kiru no se entera del espionaje: %+v", ev)
	}
	if got := Hostility(u.Player("kiru"), "p1"); got != Data.Corps["kiru"].Hostility+5 {
		t.Fatalf("rencor tras espiar = %v", got)
	}
}

func TestScore(t *testing.T) {
	u, p := newGame(1)
	p.Buildings = map[string]int{"ferrite_mine": 2}          // 75 + 112.5
	p.Ships = map[string]int{"light_fighter": 3}             // 3 × 4000
	p.Defense = map[string]int{"laser_turret": 2}            // 2 × 2000
	u.Player("p1").Research = map[string]int{"computing": 1} // 1000
	got := Score(u, "p1")
	want := Points{Economy: 0.1875, Research: 1, Fleet: 12, Defense: 4, Total: 17.1875}
	if !near(got.Economy, want.Economy) || got.Research != want.Research || got.Fleet != want.Fleet ||
		got.Defense != want.Defense || !near(got.Total, want.Total) {
		t.Fatalf("Score = %+v, quiero %+v", got, want)
	}
}

func TestDailyScoreAndLeaderNews(t *testing.T) {
	u, _ := newGame(1)
	u.Advance(t0.Add(24 * time.Hour))
	pl := u.Player("p1")
	if len(pl.Score) != 1 || len(u.Player("htm").Score) != 1 || u.Player("acu").Score != nil {
		t.Fatalf("puntos del día: p1 %v, htm %v, acu %v", pl.Score, u.Player("htm").Score, u.Player("acu").Score)
	}
	u.Advance(t0.Add(10 * 24 * time.Hour))
	if len(pl.Score) != 7 {
		t.Fatalf("se guardan %d días, quiero 7", len(pl.Score))
	}
	// El jugador se dispara: al día siguiente es noticia.
	u.Player("p1").Research["computing"] = 30
	u.Advance(t0.Add(11 * 24 * time.Hour))
	ev := pl.Events[len(pl.Events)-1]
	if ev.Kind != EvNewsLeader || ev.Detail != "Test" {
		t.Fatalf("sin noticia de nuevo líder: %+v", ev)
	}
}

func TestCorpsCanColonize(t *testing.T) {
	u, _ := newGame(1)
	for _, id := range []string{"htm", "obs", "kiru"} {
		pl := u.Player(id)
		if MaxPlanets(pl) != len(u.PlanetsOf(id))+2 {
			t.Fatalf("%s: licencias para %d filiales, tiene %d", id, MaxPlanets(pl), len(u.PlanetsOf(id)))
		}
	}
}

func TestMarket(t *testing.T) {
	u, p := newGame(1)
	pl := u.Player("p1")
	for _, k := range u.PlanetsOf("kiru") { // existencias equilibradas: precios base
		k.Res = Resources{3e6, 2e6, 1e6}
	}
	value, fee, embargo := u.Market(pl)
	if !near(value[0], 1) || !near(value[1], 1.5) || !near(value[2], 3) || embargo {
		t.Fatalf("precios = %v, embargo %v", value, embargo)
	}
	wantFee := 0.05 + Data.Corps["kiru"].Hostility/400
	if !near(fee, wantFee) {
		t.Fatalf("comisión = %v, quiero %v", fee, wantFee)
	}
	p.Res = Resources{10000, 0, 0}
	trade := func(give, get int, amount float64) error {
		return u.Apply(Command{Kind: CmdTrade, Player: "p1", Planet: p.ID, Give: give, Get: get, Amount: amount}, u.Now)
	}
	if err := trade(Ferrite, Plasma, 3000); err != nil {
		t.Fatal(err)
	}
	if want := float64(int(1000 * (1 - fee))); p.Res[Plasma] != want || p.Res[Ferrite] != 7000 {
		t.Fatalf("tras cambiar: %v, quiero %v de Plasma", p.Res, want)
	}

	cases := []struct {
		name      string
		give, get int
		amount    float64
		want      error
	}{
		{"mismo recurso", Ferrite, Ferrite, 10, ErrMarket},
		{"recurso inexistente", Ferrite, 3, 10, ErrMarket},
		{"cantidad negativa", Ferrite, Silicon, -5, ErrMarket},
		{"sin fondos", Silicon, Ferrite, 10, ErrFunds},
	}
	for _, c := range cases {
		if err := trade(c.give, c.get, c.amount); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, quiero %v", c.name, err, c.want)
		}
	}

	// Lo escaso en Kiru se paga más caro.
	for _, k := range u.PlanetsOf("kiru") {
		k.Res = Resources{3e6, 2e6, 1e3}
	}
	if v, _, _ := u.Market(pl); v[Plasma] <= 3 {
		t.Fatalf("el Plasma escaso no sube: %v", v)
	}
	u.provoke("kiru", "p1", 100)
	if err := trade(Ferrite, Silicon, 100); !errors.Is(err, ErrEmbargo) {
		t.Fatalf("con rencor máximo, err = %v", err)
	}
}

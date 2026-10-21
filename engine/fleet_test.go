package engine

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"
)

// fleetGame prepara una partida con flota: astillero, propulsión, Plasma de sobra.
func fleetGame(t *testing.T) (*Universe, *Planet) {
	t.Helper()
	u, p := newGame(1)
	p.Res = Resources{1e6, 1e6, 1e6}
	p.Buildings["shipyard"] = 4
	p.Ships = map[string]int{"small_cargo": 5, "probe": 4, "colony_ship": 1, "recycler": 2}
	return u, p
}

// free devuelve una posición vacía en el sistema de p (o en el siguiente).
func free(t *testing.T, u *Universe, near Coords) Coords {
	t.Helper()
	for s := near.S; s <= Data.Galaxy.Systems; s++ {
		for pos := 1; pos <= Data.Galaxy.Positions; pos++ {
			c := Coords{near.G, s, pos}
			if u.PlanetAt(c) == nil && c != near {
				return c
			}
		}
	}
	t.Fatal("no hay posiciones libres")
	return Coords{}
}

func send(u *Universe, p *Planet, to Coords, mission string, ships map[string]int, cargo Resources) error {
	return u.Apply(Command{Kind: CmdSendFleet, Player: "p1", Planet: p.ID, To: to, Mission: mission,
		Ships: ships, Cargo: cargo, Speed: 100}, u.Now)
}

func lastEvent(u *Universe) Event {
	ev := u.Player("p1").Events
	if len(ev) == 0 {
		return Event{}
	}
	return ev[len(ev)-1]
}

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b Coords
		want float64
	}{
		{Coords{1, 1, 1}, Coords{3, 1, 1}, 40000},
		{Coords{1, 10, 1}, Coords{1, 14, 1}, 2700 + 95*4},
		{Coords{1, 1, 3}, Coords{1, 1, 9}, 1000 + 5*6},
		{Coords{1, 1, 3}, Coords{1, 1, 3}, 5},
	} {
		if got := Distance(c.a, c.b); got != c.want {
			t.Errorf("Distance(%v,%v) = %v, quiero %v", c.a, c.b, got, c.want)
		}
	}
	// Más velocidad de propulsión, menos tiempo; y la mitad de % de velocidad, más tiempo.
	u, _ := newGame(1)
	pl := u.Player("p1")
	ships := map[string]int{"small_cargo": 1}
	a, b := Coords{1, 1, 1}, Coords{1, 5, 1}
	slow := u.FlightTime(pl, ships, a, b, 100)
	pl.Research["chem_drive"] = 5
	if fast := u.FlightTime(pl, ships, a, b, 100); fast >= slow {
		t.Errorf("la propulsión no acelera: %v → %v", slow, fast)
	}
	if half := u.FlightTime(pl, ships, a, b, 50); half <= u.FlightTime(pl, ships, a, b, 100) {
		t.Error("al 50 % no tarda más")
	}
}

func TestGalaxyDeterministicAndConsistent(t *testing.T) {
	a, _ := newGame(1)
	b, _ := newGame(1)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("misma semilla, galaxia distinta")
	}
	g := Data.Galaxy
	slots := g.Galaxies * g.Systems * g.Positions
	if frac := float64(len(a.Planets)) / float64(slots); frac < 0.06 || frac > 0.14 {
		t.Errorf("ocupación %.1f %%, quiero ~10 %%", frac*100)
	}
	seen := map[Coords]bool{}
	for _, p := range a.Planets {
		if !p.Coords.Valid() || seen[p.Coords] {
			t.Fatalf("coordenadas inválidas o repetidas: %v", p.Coords)
		}
		seen[p.Coords] = true
	}
	if len(a.Debris) == 0 {
		t.Error("no hay pecios de la ACU")
	}
	// Las coordenadas como clave de mapa sobreviven al guardado.
	var back Universe
	if err := json.Unmarshal(ja, &back); err != nil || len(back.Debris) != len(a.Debris) {
		t.Fatalf("pecios tras JSON: %v, %d vs %d", err, len(back.Debris), len(a.Debris))
	}
}

func TestShipyardBuildsOneByOne(t *testing.T) {
	u, p := fleetGame(t)
	pl := u.Player("p1")
	pl.Research["chem_drive"] = 3
	p.Ships = nil
	if err := u.Apply(Command{Kind: CmdBuildShips, Player: "p1", Planet: p.ID, Item: "probe", Count: 3}, u.Now); err != nil {
		t.Fatal(err)
	}
	u.Advance(p.Yard.End) // la primera
	if p.Ships["probe"] != 1 || p.Yard == nil {
		t.Fatalf("tras la primera: %v, yard %v", p.Ships, p.Yard)
	}
	u.Advance(u.Now.Add(time.Hour))
	if p.Ships["probe"] != 3 || p.Yard != nil || lastEvent(u).Kind != EvShipsBuilt {
		t.Fatalf("tanda: %v, yard %v, evento %v", p.Ships, p.Yard, lastEvent(u))
	}
}

func TestTransportRoundTrip(t *testing.T) {
	u, p := fleetGame(t)
	dst := u.newPlanet("p1-2", "p1", "Segunda", free(t, u, p.Coords))
	before := p.Res
	if err := send(u, p, dst.Coords, MissionTransport, map[string]int{"small_cargo": 2}, Resources{1000, 500, 0}); err != nil {
		t.Fatal(err)
	}
	if p.Ships["small_cargo"] != 3 || p.Res[Plasma] >= before[Plasma] {
		t.Fatalf("no se descontaron naves o combustible: %v %v", p.Ships, p.Res)
	}
	f := u.Fleets[0]
	u.Advance(f.Arrive)
	if dst.Res[Ferrite] < 1000 || lastEvent(u).Kind != EvDelivered {
		t.Fatalf("no entregó: %v %v", dst.Res, lastEvent(u))
	}
	u.Advance(f.Return)
	if p.Ships["small_cargo"] != 5 || len(u.Fleets) != 0 || lastEvent(u).Kind != EvReturned {
		t.Fatalf("no volvió: %v, flotas %d", p.Ships, len(u.Fleets))
	}
}

func TestDeployStays(t *testing.T) {
	u, p := fleetGame(t)
	dst := u.newPlanet("p1-2", "p1", "Segunda", free(t, u, p.Coords))
	send(u, p, dst.Coords, MissionDeploy, map[string]int{"small_cargo": 5}, Resources{})
	u.Advance(u.Fleets[0].Arrive)
	if dst.Ships["small_cargo"] != 5 || len(u.Fleets) != 0 {
		t.Fatalf("despliegue: %v, flotas %d", dst.Ships, len(u.Fleets))
	}
}

func TestColonizeNeedsLicense(t *testing.T) {
	u, p := fleetGame(t)
	pl := u.Player("p1")
	to := free(t, u, p.Coords)
	ships := map[string]int{"colony_ship": 1}

	send(u, p, to, MissionColonize, ships, Resources{})
	f := u.Fleets[0]
	u.Advance(f.Arrive)
	if u.PlanetAt(to) != nil || lastEvent(u).Kind != EvNoLicense {
		t.Fatalf("colonizó sin licencias: %v", lastEvent(u))
	}
	u.Advance(f.Return)
	if p.Ships["colony_ship"] != 1 {
		t.Fatal("la colonizadora no volvió")
	}

	pl.Research["licenses"] = 1
	send(u, p, to, MissionColonize, ships, Resources{500, 0, 0})
	u.Advance(u.Fleets[0].Arrive)
	np := u.PlanetAt(to)
	if np == nil || np.Owner != "p1" || np.Res[Ferrite] != 500 || lastEvent(u).Kind != EvColonized {
		t.Fatalf("no fundó la filial: %+v %v", np, lastEvent(u))
	}
	if p.Ships["colony_ship"] != 0 || len(u.Fleets) != 0 {
		t.Fatal("la colonizadora no se consumió")
	}
	if np.Fields == 0 {
		t.Error("la filial nueva no tiene campos")
	}
}

func TestRecycleCollectsUpToCapacity(t *testing.T) {
	u, p := fleetGame(t)
	to := free(t, u, p.Coords)
	u.Debris[to] = Resources{50000, 10000, 0} // más de lo que caben en 2 recicladores (40.000)
	send(u, p, to, MissionRecycle, map[string]int{"recycler": 2}, Resources{})
	u.Advance(u.Fleets[0].Arrive)
	if d := u.Debris[to]; d != (Resources{10000, 10000, 0}) {
		t.Fatalf("escombros restantes %v", d)
	}
	u.Advance(u.Fleets[0].Return)
	if p.Res[Ferrite] < 1e6+40000-1 {
		t.Fatalf("no trajo la carga: %v", p.Res)
	}
}

func TestSpyDetailGrowsWithCounterintel(t *testing.T) {
	u, p := fleetGame(t)
	var target *Planet
	for _, q := range u.Planets {
		if q.Owner == "htm" {
			target = q
			break
		}
	}
	pl := u.Player("p1")

	send(u, p, target.Coords, MissionSpy, map[string]int{"probe": 1}, Resources{})
	f := u.Fleets[0]
	u.Advance(f.Arrive) // el informe refleja el objetivo en el momento de llegar
	r := pl.Reports[len(pl.Reports)-1]
	if r.Target != target.Name || r.Res != target.Res || r.Buildings != nil {
		t.Fatalf("informe básico: %+v", r)
	}
	u.Advance(f.Return)

	pl.Research["counterintel"] = 4
	send(u, p, target.Coords, MissionSpy, map[string]int{"probe": 1}, Resources{})
	u.Advance(u.Fleets[0].Return)
	r = pl.Reports[len(pl.Reports)-1]
	if r.Buildings == nil || r.Ships == nil || lastEvent(u).Kind != EvReturned {
		t.Fatalf("informe detallado: %+v", r)
	}

	empty := free(t, u, p.Coords)
	send(u, p, empty, MissionSpy, map[string]int{"probe": 1}, Resources{})
	u.Advance(u.Fleets[0].Arrive)
	if r = pl.Reports[len(pl.Reports)-1]; r.Target != "" || r.Fields == 0 {
		t.Fatalf("informe de posición vacía: %+v", r)
	}
}

func TestCancelFleetReturnsEarly(t *testing.T) {
	u, p := fleetGame(t)
	dst := u.newPlanet("p1-2", "p1", "Segunda", Coords{p.Coords.G, p.Coords.S%60 + 1, 1})
	send(u, p, dst.Coords, MissionTransport, map[string]int{"small_cargo": 1}, Resources{100, 0, 0})
	f := u.Fleets[0]
	half := f.Depart.Add(f.Arrive.Sub(f.Depart) / 2)
	if err := u.Apply(Command{Kind: CmdCancelFleet, Player: "p1", Planet: p.ID, Fleet: f.ID}, half); err != nil {
		t.Fatal(err)
	}
	if !f.Return.Equal(half.Add(half.Sub(f.Depart))) {
		t.Fatalf("vuelta a las %v, quiero %v", f.Return, half.Add(half.Sub(f.Depart)))
	}
	u.Advance(f.Return)
	if dst.Res[Ferrite] >= 100 || p.Ships["small_cargo"] != 5 {
		t.Fatal("la flota cancelada entregó o no volvió")
	}
}

func TestSendFleetValidation(t *testing.T) {
	u, p := fleetGame(t)
	var npc *Planet
	for _, q := range u.Planets {
		if q.Owner != "p1" {
			npc = q
			break
		}
	}
	to := free(t, u, p.Coords)
	ok := map[string]int{"small_cargo": 1}
	for _, c := range []struct {
		name string
		cmd  Command
		want error
	}{
		{"velocidad rara", Command{To: to, Mission: MissionRecycle, Ships: map[string]int{"recycler": 1}, Speed: 55}, ErrSpeed},
		{"espiar con carguero", Command{To: npc.Coords, Mission: MissionSpy, Ships: ok, Speed: 100}, ErrNoShips},
		{"transporte a un rival", Command{To: npc.Coords, Mission: MissionTransport, Ships: ok, Speed: 100}, ErrTarget},
		{"más naves de las que hay", Command{To: to, Mission: MissionRecycle, Ships: map[string]int{"recycler": 9}, Speed: 100}, ErrNoShips},
		{"carga de más", Command{To: to, Mission: MissionColonize, Ships: map[string]int{"colony_ship": 1}, Cargo: Resources{1e5, 0, 0}, Speed: 100}, ErrCargo},
		{"fuera del mapa", Command{To: Coords{9, 1, 1}, Mission: MissionColonize, Ships: map[string]int{"colony_ship": 1}, Speed: 100}, ErrTarget},
	} {
		c.cmd.Kind, c.cmd.Player, c.cmd.Planet = CmdSendFleet, "p1", p.ID
		if err := u.Apply(c.cmd, u.Now); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, quiero %v", c.name, err, c.want)
		}
	}
	p.Res[Plasma] = 0
	if err := send(u, p, to, MissionRecycle, map[string]int{"recycler": 1}, Resources{}); !errors.Is(err, ErrFunds) {
		t.Errorf("sin Plasma: err = %v", err)
	}
	// Desde una filial ajena no se envía nada.
	if err := u.Apply(Command{Kind: CmdSendFleet, Player: "p1", Planet: npc.ID, To: to, Mission: MissionSpy,
		Ships: map[string]int{"probe": 1}, Speed: 100}, u.Now); !errors.Is(err, ErrNotOwner) {
		t.Errorf("flota desde filial ajena: %v", err)
	}
}

// Con flotas en vuelo, avanzar de golpe (juego cerrado) y a pasos da lo mismo.
func TestFleetsOfflineEqualsStepwise(t *testing.T) {
	run := func(stepwise bool) string {
		u, p := fleetGame(t)
		u.Player("p1").Research["licenses"] = 1
		u.Debris[free(t, u, p.Coords)] = Resources{5000, 5000, 0}
		dst := u.newPlanet("p1-2", "p1", "Segunda", Coords{p.Coords.G, p.Coords.S%60 + 1, 2})
		send(u, p, dst.Coords, MissionTransport, map[string]int{"small_cargo": 2}, Resources{3000, 0, 0})
		send(u, p, free(t, u, Coords{p.Coords.G, 1, 1}), MissionColonize, map[string]int{"colony_ship": 1}, Resources{})
		send(u, p, free(t, u, p.Coords), MissionRecycle, map[string]int{"recycler": 2}, Resources{})
		end := u.Now.Add(48 * time.Hour)
		if stepwise {
			for t := u.Now; t.Before(end); t = t.Add(13 * time.Minute) {
				u.Advance(t)
			}
		}
		u.Advance(end)
		// Integrar en un tramo o en muchos difiere en el último bit: se compara redondeado.
		for _, q := range u.Planets {
			for i := range q.Res {
				q.Res[i] = math.Round(q.Res[i]*1000) / 1000
			}
		}
		j, _ := json.Marshal(u)
		return string(j)
	}
	if run(false) != run(true) {
		t.Fatal("de golpe y a pasos dan resultados distintos")
	}
}

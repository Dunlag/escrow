// Package ai decide los turnos de las corporaciones rivales. Solo lee el universo
// y devuelve Command: juega con las mismas reglas que el jugador.
package ai

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/Dunlag/escrow/engine"
)

// aiStream separa el RNG de la IA del resto.
const aiStream = 0xa1a1

// spyFresh: un informe más viejo que esto (tiempo de juego) no sirve para atacar.
const spyFresh = 6 * time.Hour

// Decide es el turno de la corporación pl. Es pura: mismo universo, mismos comandos.
func Decide(u *engine.Universe, pl *engine.Player) []engine.Command {
	prof, ok := engine.Data.Corps[pl.ID]
	if !ok {
		return nil
	}
	rng := rand.New(rand.NewPCG(uint64(u.Seed)^aiStream, uint64(u.Thinks)<<8^hash(pl.ID)))
	b := &brain{u: u, pl: pl, prof: prof, rng: rng, planets: u.PlanetsOf(pl.ID), busy: map[string]bool{}, safe: map[string]bool{}}
	if len(b.planets) == 0 {
		return nil
	}
	b.research()
	for _, p := range b.planets {
		b.economy(p)
	}
	b.expand()
	b.war()
	for _, p := range b.planets {
		b.shipyard(p)
	}
	return b.out
}

type brain struct {
	u       *engine.Universe
	pl      *engine.Player
	prof    engine.CorpProfile
	rng     *rand.Rand
	planets []*engine.Planet
	out     []engine.Command
	busy    map[string]bool // astilleros ya ocupados en este turno
	safe    map[string]bool // protected, por dueño
}

func (b *brain) cmd(c engine.Command) { b.out = append(b.out, c) }

// research elige la investigación menos avanzada de su lista que pueda pagar.
func (b *brain) research() {
	if b.pl.Lab != nil {
		return
	}
	lab := b.planets[0]
	for _, p := range b.planets {
		if p.Buildings["lab"] > lab.Buildings["lab"] {
			lab = p
		}
	}
	best, bestLv := "", math.MaxInt
	for _, id := range b.prof.Research {
		lv := b.pl.Research[id]
		if lv < bestLv && len(engine.Missing(b.pl, lab, id)) == 0 && afford(lab.Res, engine.Cost(id, lv+1)) {
			best, bestLv = id, lv
		}
	}
	if best != "" {
		b.cmd(engine.Command{Kind: engine.CmdResearch, Planet: lab.ID, Item: best})
	}
}

// economy elige el siguiente edificio: Red si falta energía, almacén si está casi
// lleno y, si no, lo más barato ponderado por lo que aporta. Si no llega, ahorra.
func (b *brain) economy(p *engine.Planet) {
	if p.Build != nil || (p.Fields > 0 && engine.UsedFields(p) >= p.Fields) {
		return
	}
	next := b.nextBuilding(p)
	if next != "" && afford(p.Res, engine.Cost(next, p.Buildings[next]+1)) {
		b.cmd(engine.Command{Kind: engine.CmdBuild, Planet: p.ID, Item: next})
	}
}

// buildWeight: cuánto "cuesta" cada edificio a ojos de la IA. Las minas son lo
// primero; fábrica, astillero y laboratorio, de vez en cuando.
var buildWeight = map[string]float64{
	"ferrite_mine": 1, "silicon_mine": 1, "plasma_extractor": 1.4,
	"factory": 4, "shipyard": 5, "lab": 6,
}

func (b *brain) nextBuilding(p *engine.Planet) string {
	if prod, cons := engine.Energy(p); cons >= prod {
		return "grid_plant"
	}
	capa := engine.Capacity(p)
	for i, store := range []string{"ferrite_store", "silicon_store", "plasma_tank"} {
		if p.Res[i] > 0.85*capa[i] {
			return store
		}
	}
	best, bestCost := "", math.Inf(1)
	for _, id := range sortedKeys(buildWeight) {
		if len(engine.Missing(b.pl, p, id)) > 0 {
			continue
		}
		c := engine.Cost(id, p.Buildings[id]+1)
		w := buildWeight[id]
		if id == "shipyard" {
			w /= 0.5 + b.prof.Fleet + b.prof.Defense
		}
		if v := (c[0] + c[1] + c[2]) * w; v < bestCost {
			best, bestCost = id, v
		}
	}
	return best
}

// shipyard gasta lo que sobra (tras guardar para el siguiente edificio) en flota
// y defensa, según el perfil.
func (b *brain) shipyard(p *engine.Planet) {
	if p.Yard != nil || b.busy[p.ID] || p.Buildings["shipyard"] == 0 {
		return
	}
	spare := p.Res
	if next := b.nextBuilding(p); next != "" {
		spare = sub(spare, engine.Cost(next, p.Buildings[next]+1))
	}
	share := b.prof.Fleet + b.prof.Defense
	for i := range spare {
		spare[i] = max(spare[i], 0) * share
	}
	list := b.prof.Ships
	if b.rng.Float64()*share < b.prof.Defense {
		list = b.prof.Defenses
	}
	for _, id := range slices.Backward(list) { // lo más potente que pueda construir
		if len(engine.Missing(b.pl, p, id)) > 0 {
			continue
		}
		d, _ := engine.Def(id)
		n := units(spare, engine.Cost(id, 1))
		if d.Max > 0 {
			n = min(n, d.Max-p.Defense[id])
		}
		if n = min(n, 50); n > 0 {
			b.cmd(engine.Command{Kind: engine.CmdBuildShips, Planet: p.ID, Item: id, Count: n})
			return
		}
	}
}

// queue encarga n naves id en la filial más rica que pueda construirlas.
func (b *brain) queue(id string, n int) {
	for _, p := range b.byWealth() {
		if p.Yard == nil && !b.busy[p.ID] && len(engine.Missing(b.pl, p, id)) == 0 &&
			units(p.Res, engine.Cost(id, 1)) >= n {
			b.cmd(engine.Command{Kind: engine.CmdBuildShips, Planet: p.ID, Item: id, Count: n})
			b.busy[p.ID] = true
			return
		}
	}
}

func (b *brain) byWealth() []*engine.Planet {
	ps := slices.Clone(b.planets)
	slices.SortStableFunc(ps, func(x, y *engine.Planet) int {
		return cmp.Compare(worth(y.Res), worth(x.Res))
	})
	return ps
}

// expand funda filiales: si hay licencia y ganas, manda una colonizadora a la
// mejor posición libre cerca; si no tiene, la encarga.
func (b *brain) expand() {
	if len(b.planets) >= engine.MaxPlanets(b.pl) || b.rng.Float64() >= b.prof.Expansion {
		return
	}
	for _, f := range b.u.Fleets {
		if f.Owner == b.pl.ID && f.Mission == engine.MissionColonize {
			return // ya hay una en camino
		}
	}
	for _, p := range b.planets {
		if p.Ships["colony_ship"] == 0 {
			continue
		}
		if to, ok := b.freeSpot(p.Coords); ok {
			b.cmd(engine.Command{Kind: engine.CmdSendFleet, Planet: p.ID, To: to, Mission: engine.MissionColonize,
				Ships: map[string]int{"colony_ship": 1}, Cargo: engine.Resources{2000, 1000, 0}, Speed: 100})
		}
		return
	}
	b.queue("colony_ship", 1)
}

// freeSpot es la posición libre con más campos en los sistemas cercanos a c.
func (b *brain) freeSpot(c engine.Coords) (engine.Coords, bool) {
	g := engine.Data.Galaxy
	var best engine.Coords
	bestF := 0
	for d := 0; d <= 6; d++ {
		for _, s := range []int{c.S - d, c.S + d} {
			if s < 1 || s > g.Systems {
				continue
			}
			for pos := 1; pos <= g.Positions; pos++ {
				to := engine.Coords{G: c.G, S: s, P: pos}
				if f := g.Fields[pos-1]; f > bestF && b.u.PlanetAt(to) == nil {
					best, bestF = to, f
				}
			}
		}
		if bestF > 0 {
			return best, true
		}
	}
	return best, false
}

func hash(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func afford(have, cost engine.Resources) bool {
	return have[0] >= cost[0] && have[1] >= cost[1] && have[2] >= cost[2]
}

// units es cuántas unidades de coste unit caben en have.
func units(have, unit engine.Resources) int {
	n := math.MaxInt
	for i := range unit {
		if unit[i] > 0 {
			n = min(n, int(have[i]/unit[i]))
		}
	}
	if n == math.MaxInt {
		return 0
	}
	return n
}

func sub(a, b engine.Resources) engine.Resources {
	return engine.Resources{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func worth(r engine.Resources) float64 { return r[0] + 1.5*r[1] + 3*r[2] }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

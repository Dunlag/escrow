package ai

import (
	"math/rand/v2"
	"time"

	"github.com/Dunlag/escrow/engine"
)

// warChance convierte la agresividad del perfil en probabilidad por turno
// (12 turnos al día): Obsidian (0,6) busca pelea casi dos veces al día.
const warChance = 0.25

// war ataca lo que ya tenga espiado y, de vez en cuando, busca un objetivo nuevo
// y lo espía (el objetivo se entera). Antes de atacar simula la batalla: solo va
// si gana y el botín compensa.
func (b *brain) war() {
	for _, r := range b.freshReports() {
		tgt := b.u.PlanetAt(r.Coords)
		if tgt == nil || b.protected(tgt.Owner) {
			continue
		}
		base := b.base(tgt.Coords)
		if base == nil {
			continue
		}
		if fleet := b.plan(base, tgt, r); fleet != nil {
			b.cmd(engine.Command{Kind: engine.CmdSendFleet, Planet: base.ID, To: tgt.Coords,
				Mission: engine.MissionAttack, Ships: fleet, Speed: 100})
			return
		}
	}
	if b.rng.Float64() >= b.prof.Aggression*warChance {
		return
	}
	tgt := b.pickTarget()
	if tgt == nil {
		return
	}
	// Detalle 4 (naves y defensas) = Contrainteligencia + satélites/2.
	need := max(1, 2*(4-b.pl.Research["counterintel"]))
	for _, p := range b.planets {
		if p.Ships["probe"] >= need {
			b.cmd(engine.Command{Kind: engine.CmdSendFleet, Planet: p.ID, To: tgt.Coords,
				Mission: engine.MissionSpy, Ships: map[string]int{"probe": need}, Speed: 100})
			return
		}
	}
	b.queue("probe", need*2)
}

// base es la filial con flota de guerra más cercana a c, en su galaxia.
func (b *brain) base(c engine.Coords) *engine.Planet {
	var best *engine.Planet
	for _, p := range b.planets {
		if p.Coords.G == c.G && warships(p.Ships) > 0 &&
			(best == nil || engine.Distance(p.Coords, c) < engine.Distance(best.Coords, c)) {
			best = p
		}
	}
	return best
}

func warships(m map[string]int) int {
	n := 0
	for id, k := range m {
		if d, _ := engine.Def(id); d.Attack >= 50 {
			n += k
		}
	}
	return n
}

// pickTarget sortea una filial ajena al alcance de alguna base: pesa más cuanto
// más rencor, más botín y más cerca. Nunca la ACU ni a quien esté bajo
// protección de novato.
func (b *brain) pickTarget() *engine.Planet {
	var cs []*engine.Planet
	var ws []float64
	var total float64
	for _, p := range b.u.Planets {
		if b.protected(p.Owner) {
			continue
		}
		base := b.base(p.Coords)
		if base == nil {
			continue
		}
		w := (1 + engine.Hostility(b.pl, p.Owner)) * (1 + worth(p.Res)/1e5) / (1 + engine.Distance(base.Coords, p.Coords)/3000)
		cs, ws = append(cs, p), append(ws, w)
		total += w
	}
	x := b.rng.Float64() * total
	for i, w := range ws {
		if x -= w; x < 0 {
			return cs[i]
		}
	}
	return nil
}

// protected: no se ataca a uno mismo, a la ACU ni a quien esté bajo protección de novato.
func (b *brain) protected(owner string) bool {
	if v, ok := b.safe[owner]; ok {
		return v
	}
	v := owner == b.pl.ID || owner == "acu" || engine.Score(b.u, owner).Total < engine.Data.NovicePoints
	b.safe[owner] = v
	return v
}

// freshReports son los informes de espionaje propios recientes con naves, los más
// nuevos antes. Se descartan los objetivos ya atacados después del informe o con
// un ataque en camino: el informe ya no describe lo que hay.
func (b *brain) freshReports() []*engine.Report {
	done := map[engine.Coords]bool{}
	for _, f := range b.u.Fleets {
		if f.Owner == b.pl.ID && f.Mission == engine.MissionAttack {
			done[f.To] = true
		}
	}
	var out []*engine.Report
	for i := len(b.pl.Reports) - 1; i >= 0; i-- {
		r := &b.pl.Reports[i]
		if b.u.Now.Sub(r.At) > time.Duration(float64(spyFresh)/b.u.Speed) {
			break
		}
		switch {
		case r.Kind == engine.ReportCombat:
			done[r.Coords] = true
		case r.Ships != nil && !done[r.Coords]:
			out = append(out, r)
			done[r.Coords] = true
		}
	}
	return out
}

// plan devuelve la flota más pequeña (un cuarto, la mitad o todo) que gana la
// batalla simulada en 2 de 3 intentos y cuyo botín compensa el combustible.
// Si el rencor es alto, ataca aunque el botín sea poco.
func (b *brain) plan(base, tgt *engine.Planet, rep *engine.Report) map[string]int {
	def := b.u.Player(tgt.Owner)
	if def == nil {
		return nil
	}
	for _, frac := range []float64{0.25, 0.5, 1} {
		fleet := map[string]int{}
		for _, id := range sortedKeys(base.Ships) {
			if d, _ := engine.Def(id); d.Attack >= 50 || id == "small_cargo" || id == "large_cargo" {
				if n := int(float64(base.Ships[id]) * frac); n > 0 {
					fleet[id] = n
				}
			}
		}
		if warships(fleet) == 0 {
			continue
		}
		wins := 0
		for i := range 3 {
			rng := rand.New(rand.NewPCG(uint64(b.u.Thinks), uint64(i)))
			r := engine.Battle(engine.Side{Owner: b.pl.ID, Units: fleet, Tech: b.pl.Research},
				engine.Side{Owner: def.ID, Units: rep.Ships, Tech: rep.Research}, rng)
			if r.Winner == engine.WinAttacker {
				wins++
			}
		}
		if wins < 2 {
			continue
		}
		fuel := engine.Fuel(fleet, base.Coords, tgt.Coords, 100)
		loot := min(worth(rep.Res)/2, engine.CargoCapacity(fleet))
		if fuel > base.Res[engine.Plasma] {
			return nil
		}
		if loot >= 3*fuel || engine.Hostility(b.pl, def.ID) >= 60 {
			return fleet
		}
		return nil
	}
	return nil
}

package engine

import (
	"math"
	"math/rand/v2"
)

// Resultado de una batalla.
const (
	WinAttacker = "attacker"
	WinDefender = "defender"
	WinDraw     = "draw"
)

const maxRounds = 6

// Side es un bando: unidades por tipo (naves y defensas) y la tecnología de su dueño.
type Side struct {
	Owner string
	Units map[string]int
	Tech  map[string]int // investigación del dueño (armas, escudos, blindaje)
}

// Round es el estado de los dos bandos al terminar una ronda (Rounds[0] es el
// despliegue inicial) y lo que disparó cada uno durante ella.
type Round struct {
	Att      map[string]int `json:"att"`
	Def      map[string]int `json:"def"`
	AttShots int            `json:"att_shots,omitempty"`
	DefShots int            `json:"def_shots,omitempty"`
	AttDmg   float64        `json:"att_dmg,omitempty"` // daño causado por el atacante
	DefDmg   float64        `json:"def_dmg,omitempty"`
}

// BattleResult es todo lo que la interfaz necesita para reproducir la batalla.
type BattleResult struct {
	Attacker string         `json:"attacker"` // nombres para el informe
	Defender string         `json:"defender"`
	Rounds   []Round        `json:"rounds"`
	Winner   string         `json:"winner"`
	AttLost  Resources      `json:"att_lost"` // valor de lo destruido
	DefLost  Resources      `json:"def_lost"`
	Debris   Resources      `json:"debris"`
	Loot     Resources      `json:"loot"`
	Repaired map[string]int `json:"repaired,omitempty"` // defensas reconstruidas
}

type unit struct {
	typ          int
	hull, shield float64
}

// army es un bando expandido unidad a unidad, con los stats ya multiplicados por la tecnología.
// ponytail: una unidad por elemento; con flotas de cientos de miles conviene agrupar por tipo.
type army struct {
	types              []string
	attack, shield, hp []float64
	rf                 [][]int // rf[mi tipo][tipo enemigo]
	units              []unit
}

func newArmy(s Side) *army {
	a := &army{}
	tech := func(id string) float64 { return 1 + 0.1*float64(s.Tech[id]) }
	for _, id := range sortedKeys(s.Units) {
		n := s.Units[id]
		if n <= 0 {
			continue
		}
		d := defs[id]
		t := len(a.types)
		a.types = append(a.types, id)
		a.attack = append(a.attack, d.Attack*tech("weapons_tech"))
		a.shield = append(a.shield, d.Shield*tech("shield_tech"))
		a.hp = append(a.hp, d.Hull*tech("armor_tech"))
		for range n {
			a.units = append(a.units, unit{t, a.hp[t], a.shield[t]})
		}
	}
	return a
}

// aim precalcula el fuego rápido contra los tipos del enemigo.
func (a *army) aim(e *army) {
	a.rf = make([][]int, len(a.types))
	for i, id := range a.types {
		a.rf[i] = make([]int, len(e.types))
		for j, eid := range e.types {
			a.rf[i][j] = defs[id].Rapidfire[eid]
		}
	}
}

func (a *army) count() map[string]int {
	m := map[string]int{}
	for _, u := range a.units {
		m[a.types[u.typ]]++
	}
	return m
}

// fire hace disparar a cada unidad de a contra e. Las unidades de e destruidas en
// esta ronda siguen recibiendo disparos (se pierden) y siguen disparando: la ronda
// es simultánea.
func (a *army) fire(e *army, rng *rand.Rand) (shots int, dmg float64) {
	n := len(e.units)
	if n == 0 {
		return
	}
	for _, u := range a.units {
		for {
			shots++
			tgt := &e.units[rng.IntN(n)]
			dmg += e.hit(tgt, a.attack[u.typ], rng)
			r := a.rf[u.typ][tgt.typ]
			if r <= 1 || rng.IntN(r) == 0 { // fuego rápido: repite con probabilidad (r-1)/r
				break
			}
		}
	}
	return
}

// hit aplica un disparo de potencia p a t y devuelve el daño que causa.
func (e *army) hit(t *unit, p float64, rng *rand.Rand) float64 {
	if t.hull <= 0 || p < 0.01*t.shield { // ya destruida, o rebota en el escudo
		return 0
	}
	if t.shield >= p {
		t.shield -= p
	} else {
		t.hull -= p - t.shield
		t.shield = 0
	}
	max := e.hp[t.typ]
	if t.hull > 0 && t.hull < 0.7*max && rng.Float64() < 1-t.hull/max {
		t.hull = 0 // estructura comprometida: explota
	}
	return p
}

// endRound retira las unidades destruidas y recarga los escudos.
func (a *army) endRound() {
	alive := a.units[:0]
	for _, u := range a.units {
		if u.hull > 0 {
			u.shield = a.shield[u.typ]
			alive = append(alive, u)
		}
	}
	a.units = alive
}

// Battle libra un combate de hasta 6 rondas, como en OGame. Es una función pura:
// mismo rng, mismo resultado. No toca el universo: el que la llama aplica las
// pérdidas, los escombros y el saqueo.
func Battle(att, def Side, rng *rand.Rand) BattleResult {
	a, d := newArmy(att), newArmy(def)
	a.aim(d)
	d.aim(a)
	r := BattleResult{Rounds: []Round{{Att: a.count(), Def: d.count()}}}
	for range maxRounds {
		if len(a.units) == 0 || len(d.units) == 0 {
			break
		}
		var rd Round
		rd.AttShots, rd.AttDmg = a.fire(d, rng)
		rd.DefShots, rd.DefDmg = d.fire(a, rng)
		a.endRound()
		d.endRound()
		rd.Att, rd.Def = a.count(), d.count()
		r.Rounds = append(r.Rounds, rd)
	}
	switch {
	case len(a.units) > 0 && len(d.units) == 0:
		r.Winner = WinAttacker
	case len(a.units) == 0 && len(d.units) > 0:
		r.Winner = WinDefender
	default:
		r.Winner = WinDraw
	}

	last := r.Rounds[len(r.Rounds)-1]
	var attDebris, defDebris Resources
	r.AttLost, attDebris = losses(att.Units, last.Att)
	r.DefLost, defDebris = losses(def.Units, last.Def)
	r.Debris = add(attDebris, defDebris)

	// Las defensas destruidas se reconstruyen con un 70 % de probabilidad cada una.
	for _, id := range sortedKeys(def.Units) {
		if !isDefense[id] {
			continue
		}
		n := 0
		for range def.Units[id] - last.Def[id] {
			if rng.Float64() < 0.7 {
				n++
			}
		}
		if n > 0 {
			if r.Repaired == nil {
				r.Repaired = map[string]int{}
			}
			r.Repaired[id] = n
			r.DefLost = sub(r.DefLost, scale(Cost(id, 1), float64(n)))
		}
	}
	return r
}

// losses es el valor de lo que falta entre before y after, y los escombros que deja
// (el 30 % de la Ferrita y el Silicio de las naves; las defensas no dejan nada).
func losses(before, after map[string]int) (lost, debris Resources) {
	for _, id := range sortedKeys(before) {
		n := float64(before[id] - after[id])
		if n <= 0 {
			continue
		}
		c := scale(Cost(id, 1), n)
		lost = add(lost, c)
		if !isDefense[id] {
			debris = add(debris, Resources{math.Floor(c[Ferrite] * 0.3), math.Floor(c[Silicon] * 0.3), 0})
		}
	}
	return
}

// plunder se lleva la mitad de cada recurso de res hasta llenar room, repartiendo
// la bodega a partes iguales entre los recursos que queden.
func plunder(res Resources, room float64) Resources {
	var out Resources
	for range 3 {
		var left []int
		for i := range res {
			if math.Floor(res[i]/2)-out[i] > 0 {
				left = append(left, i)
			}
		}
		if len(left) == 0 || room < 1 {
			break
		}
		share := room / float64(len(left))
		for _, i := range left {
			take := math.Floor(min(math.Floor(res[i]/2)-out[i], share))
			out[i] += take
			room -= take
		}
	}
	return out
}

func scale(r Resources, k float64) Resources { return Resources{r[0] * k, r[1] * k, r[2] * k} }

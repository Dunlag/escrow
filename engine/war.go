package engine

import (
	"math"
	"math/rand/v2"
	"time"
)

// raidStream separa el RNG de las incursiones del de la galaxia y de las batallas.
const raidStream = 0xac0

// minRaidPoints: una filial con menos niveles de edificio que esto no atrae drones.
const minRaidPoints = 25

// battleRNG es el RNG de la batalla de la flota f: misma partida, mismo combate.
func (u *Universe) battleRNG(f *Fleet) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(u.Seed), uint64(f.ID)<<1|1))
}

// defenders son las naves y defensas de p, que pelean juntas.
func defenders(p *Planet) map[string]int {
	m := copyMap(p.Ships)
	for id, n := range p.Defense {
		m[id] += n
	}
	return m
}

// fight libra la batalla de f contra p y aplica el resultado: supervivientes,
// defensas reconstruidas y escombros. Devuelve el resultado con nombres puestos.
func (u *Universe) fight(f *Fleet, p *Planet, rng *rand.Rand) BattleResult {
	att, def := u.Player(f.Owner), u.Player(p.Owner)
	r := Battle(Side{f.Owner, f.Ships, att.Research}, Side{p.Owner, defenders(p), def.Research}, rng)
	r.Attacker, r.Defender = att.Name, def.Name
	last := r.Rounds[len(r.Rounds)-1]

	f.Ships = map[string]int{}
	for id, n := range last.Att {
		f.Ships[id] = n
	}
	p.Ships, p.Defense = map[string]int{}, map[string]int{}
	for id, n := range last.Def {
		if isDefense[id] {
			p.Defense[id] = n
		} else {
			p.Ships[id] = n
		}
	}
	for id, n := range r.Repaired {
		p.Defense[id] += n
	}
	if r.Debris != (Resources{}) {
		u.Debris[f.To] = add(u.Debris[f.To], r.Debris)
	}
	return r
}

// attack ejecuta una Adquisición hostil al llegar.
func (u *Universe) attack(f *Fleet, p *Planet) {
	if p == nil || p.Owner == f.Owner { // el objetivo ya no existe o ahora es nuestro
		return
	}
	r := u.fight(f, p, u.battleRNG(f))
	if r.Winner == WinAttacker {
		room := CargoCapacity(f.Ships) - (f.Cargo[0] + f.Cargo[1] + f.Cargo[2])
		r.Loot = plunder(p.Res, room)
		p.Res = sub(p.Res, r.Loot)
		f.Cargo = add(f.Cargo, r.Loot)
	}
	u.combatReports(f, p, r)
	if len(f.Ships) == 0 {
		u.removeFleet(f)
	}
}

// combatReports archiva el informe en los dos bandos y avisa a cada uno.
func (u *Universe) combatReports(f *Fleet, p *Planet, r BattleResult) {
	att, def := u.Player(f.Owner), u.Player(p.Owner)
	fields, temp := u.positionStats(f.To)
	rep := Report{Kind: ReportCombat, Battle: &r, At: f.Arrive, Coords: f.To, Target: p.Name,
		Owner: def.Name, Fields: fields, Temp: temp, Res: p.Res, Debris: u.Debris[f.To]}
	addReport(att, rep)
	addReport(def, rep)
	u.provoke(def.ID, att.ID, 30)
	if IsCorp(att.ID) && IsCorp(def.ID) {
		u.news(f.Arrive, EvNewsBattle, f.To, att.Name+"|"+def.Name+"|"+r.Winner)
	}

	won := r.Winner == WinAttacker
	if won {
		u.emit(att, f.Arrive, EvBattleWon, f.To, def.Name)
	} else {
		u.emit(att, f.Arrive, EvBattleLost, f.To, def.Name)
	}
	switch {
	case att.ID == npcs[0].ID && won:
		u.emit(def, f.Arrive, EvRaided, f.To, p.Name)
	case att.ID == npcs[0].ID:
		u.emit(def, f.Arrive, EvRaidRepelled, f.To, p.Name)
	case won:
		u.emit(def, f.Arrive, EvBattleLost, f.To, att.Name)
	default:
		u.emit(def, f.Arrive, EvBattleWon, f.To, att.Name)
	}
}

// counterSpy: la flota del objetivo puede detectar y derribar los satélites. La
// probabilidad crece con sus naves y con su ventaja en Contrainteligencia, y baja
// con el número de satélites enviados.
func (u *Universe) counterSpy(f *Fleet, p *Planet) {
	if p == nil {
		return
	}
	ships := 0
	for _, n := range p.Ships {
		ships += n
	}
	if ships == 0 {
		return
	}
	diff := u.Player(p.Owner).Research["counterintel"] - u.Player(f.Owner).Research["counterintel"]
	chance := float64(ships) * math.Pow(2, float64(diff)) / (4 * float64(f.Ships["probe"])) / 100
	rng := u.battleRNG(f)
	if rng.Float64() >= chance {
		return
	}
	r := u.fight(f, p, rng)
	u.combatReports(f, p, r)
	if len(f.Ships) == 0 {
		u.emit(u.Player(f.Owner), f.Arrive, EvProbesLost, f.To, p.Name)
		u.removeFleet(f)
	}
}

func addReport(pl *Player, r Report) {
	pl.Reports = append(pl.Reports, r)
	if n := len(pl.Reports); n > 50 {
		pl.Reports = pl.Reports[n-50:]
	}
}

// isNPC dice si id es una corporación del universo o la ACU.
func isNPC(id string) bool {
	for _, n := range npcs {
		if n.ID == id {
			return true
		}
	}
	return false
}

// raidRNG es el RNG de la incursión n (el de la primera fecha usa n = máximo).
func raidRNG(seed int64, n uint64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed)^raidStream, n))
}

// raidInterval: entre 18 y 36 horas de juego.
func (u *Universe) raidInterval(rng *rand.Rand) time.Duration {
	h := 18 + 18*rng.Float64()
	return time.Duration(h / u.Speed * float64(time.Hour)).Round(time.Second)
}

// raid lanza una incursión de drones de la ACU contra una filial de jugador con
// suficiente tamaño, desde la colonia de la ACU más cercana, y programa la siguiente.
// Los drones son débiles a propósito: unas pocas torretas los paran.
func (u *Universe) raid() {
	rng := raidRNG(u.Seed, uint64(u.Raids))
	u.Raids++
	u.NextRaid = u.Now.Add(u.raidInterval(rng))

	var targets []*Planet
	for _, p := range u.Planets {
		if !isNPC(p.Owner) && usedFields(p) >= minRaidPoints {
			targets = append(targets, p)
		}
	}
	if len(targets) == 0 {
		return
	}
	tgt := targets[rng.IntN(len(targets))]
	var base *Planet
	for _, p := range u.Planets {
		if p.Owner == npcs[0].ID && (base == nil || Distance(p.Coords, tgt.Coords) < Distance(base.Coords, tgt.Coords)) {
			base = p
		}
	}
	if base == nil {
		return
	}
	acu := u.Player(base.Owner)
	ships := map[string]int{"acu_drone": max(1, usedFields(tgt)/15)}
	dur := u.FlightTime(acu, ships, base.Coords, tgt.Coords, 100)
	u.NextFleet++
	u.Fleets = append(u.Fleets, &Fleet{
		ID: u.NextFleet, Owner: acu.ID, Origin: base.ID, From: base.Coords, To: tgt.Coords, Mission: MissionAttack,
		Ships: ships, Depart: u.Now, Arrive: u.Now.Add(dur), Return: u.Now.Add(2 * dur),
	})
	u.emit(u.Player(tgt.Owner), u.Now, EvRaidIncoming, tgt.Coords, tgt.Name)
}

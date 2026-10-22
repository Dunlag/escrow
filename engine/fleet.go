package engine

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// Misiones de flota.
const (
	MissionTransport = "transport" // entrega recursos en una filial propia y vuelve
	MissionDeploy    = "deploy"    // las naves se quedan en una filial propia
	MissionColonize  = "colonize"  // funda una filial en una posición vacía
	MissionRecycle   = "recycle"   // Reestructuración: recoge escombros
	MissionSpy       = "spy"       // Due diligence: informe de espionaje
	MissionAttack    = "attack"    // Adquisición hostil: combate y saqueo
)

// Tipos de evento (Event.Kind) que emiten las flotas y el astillero.
const (
	EvShipsBuilt = "ships_built"
	EvDelivered  = "delivered"
	EvDeployed   = "deployed"
	EvColonized  = "colonized"
	EvNoLicense  = "no_license"
	EvOccupied   = "occupied"
	EvRecycled   = "recycled"
	EvReport     = "report"
	EvReturned   = "returned"

	EvBattleWon    = "battle_won" // Detail: nombre del rival
	EvBattleLost   = "battle_lost"
	EvRaidIncoming = "raid_incoming" // Detail: filial atacada
	EvRaidRepelled = "raid_repelled"
	EvRaided       = "raided"
	EvProbesLost   = "probes_lost"
)

// Tipos de informe (Report.Kind). Los informes del M3 no tienen Kind: son de espionaje.
const (
	ReportSpy    = "spy"
	ReportCombat = "combat"
)

// Errores de flota.
var (
	ErrNoShips  = errors.New("naves no disponibles para esa misión")
	ErrTarget   = errors.New("destino no válido para esa misión")
	ErrSpeed    = errors.New("velocidad no válida (10-100 %, de 10 en 10)")
	ErrCargo    = errors.New("la carga no cabe o no es válida")
	ErrMission  = errors.New("misión desconocida")
	ErrNoFleet  = errors.New("flota no encontrada o ya de regreso")
	ErrNoFields = errors.New("sin campos libres: la filial no admite más construcción")
	ErrMax      = errors.New("límite por filial alcanzado")
)

// Fleet es una flota en vuelo. Va de From a To; al llegar ejecuta la misión y,
// salvo que se quede (despliegue o colonia sin más naves), vuelve a Origin.
type Fleet struct {
	ID      int            `json:"id"`
	Owner   string         `json:"owner"`
	Origin  string         `json:"origin"` // planeta al que vuelve
	From    Coords         `json:"from"`
	To      Coords         `json:"to"`
	Mission string         `json:"mission"`
	Ships   map[string]int `json:"ships"`
	Cargo   Resources      `json:"cargo"`
	Depart  time.Time      `json:"depart"`
	Arrive  time.Time      `json:"arrive"`
	Return  time.Time      `json:"return"`
	Back    bool           `json:"back"` // ya vuelve a casa
}

// Report es un informe de Due diligence. Cuanto más detalle, más secciones.
type Report struct {
	Kind      string         `json:"kind,omitempty"`
	Battle    *BattleResult  `json:"battle,omitempty"` // solo combate
	At        time.Time      `json:"at"`
	Coords    Coords         `json:"coords"`
	Target    string         `json:"target"` // "" si la posición estaba vacía
	Owner     string         `json:"owner"`
	Fields    int            `json:"fields"`
	Temp      int            `json:"temp"`
	Res       Resources      `json:"res"`
	Debris    Resources      `json:"debris"`
	Detail    int            `json:"detail"`
	Buildings map[string]int `json:"buildings,omitempty"` // detalle ≥ 2
	Ships     map[string]int `json:"ships,omitempty"`     // detalle ≥ 4
	Research  map[string]int `json:"research,omitempty"`  // detalle ≥ 6
}

// sortedKeys recorre un mapa en orden fijo. Sumar floats en el orden aleatorio de
// un map de Go daría resultados distintos en el último bit: adiós determinismo.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// ShipSpeed es la velocidad de una nave con la propulsión del jugador (+10 %/nivel).
func ShipSpeed(pl *Player, id string) float64 {
	d := defs[id]
	return d.Speed * (1 + 0.1*float64(pl.Research[d.Drive]))
}

// FleetSpeed es la velocidad de la nave más lenta.
func FleetSpeed(pl *Player, ships map[string]int) float64 {
	v := math.Inf(1)
	for _, id := range sortedKeys(ships) {
		v = min(v, ShipSpeed(pl, id))
	}
	if math.IsInf(v, 1) {
		return 0
	}
	return v
}

// FlightTime es la duración del viaje de ida (fórmula de OGame), con pct = 10..100.
func (u *Universe) FlightTime(pl *Player, ships map[string]int, from, to Coords, pct int) time.Duration {
	v := FleetSpeed(pl, ships)
	if v == 0 || pct <= 0 {
		return 0
	}
	sec := (35000/float64(pct)*math.Sqrt(Distance(from, to)*10/v) + 10) / u.Speed
	return time.Duration(math.Round(sec)) * time.Second
}

// Fuel es el Plasma que consume el viaje completo (se paga al salir).
func Fuel(ships map[string]int, from, to Coords, pct int) float64 {
	dist, k := Distance(from, to), math.Pow(float64(pct)/100+1, 2)
	var f float64
	for _, id := range sortedKeys(ships) {
		f += defs[id].Fuel * float64(ships[id]) * dist / 35000 * k
	}
	return math.Ceil(f) + 1
}

// CargoCapacity es lo que pueden cargar las naves.
func CargoCapacity(ships map[string]int) float64 {
	var c float64
	for _, id := range sortedKeys(ships) {
		c += defs[id].Cargo * float64(ships[id])
	}
	return c
}

// MaxPlanets es cuántas filiales permiten las licencias del jugador.
func MaxPlanets(pl *Player) int { return 1 + pl.Research["licenses"] + pl.Charter }

// UsedFields es la suma de niveles de edificio de la filial.
func UsedFields(p *Planet) int { return usedFields(p) }

func usedFields(p *Planet) int {
	n := 0
	for _, l := range p.Buildings {
		n += l
	}
	return n
}

// buildShips encola una tanda de c.Count naves de tipo c.Item en el astillero.
func (u *Universe) buildShips(pl *Player, p *Planet, c Command) error {
	d := defs[c.Item]
	if (!isShip[c.Item] && !isDefense[c.Item]) || len(d.Requires) == 0 { // sin requisitos: dron, no se fabrica
		return ErrUnknownItem
	}
	if d.Max > 0 && p.Defense[c.Item]+c.Count > d.Max {
		return ErrMax
	}
	if c.Count <= 0 {
		return ErrNoShips
	}
	if p.Yard != nil {
		return ErrBusy
	}
	if missing := Missing(pl, p, c.Item); len(missing) > 0 {
		return fmt.Errorf("requisitos pendientes: %v", missing)
	}
	unit := Cost(c.Item, 1)
	cost := Resources{unit[0] * float64(c.Count), unit[1] * float64(c.Count), unit[2] * float64(c.Count)}
	if !covers(p.Res, cost) {
		return ErrFunds
	}
	p.Res = sub(p.Res, cost)
	p.Yard = &Job{Item: c.Item, Count: c.Count, Planet: p.ID, Cost: cost, End: u.Now.Add(u.Duration(p, c.Item, 1))}
	return nil
}

// yardStep entrega una nave del astillero y programa la siguiente.
func (u *Universe) yardStep(p *Planet) {
	j := p.Yard
	dst := &p.Ships
	if isDefense[j.Item] {
		dst = &p.Defense
	}
	if *dst == nil {
		*dst = map[string]int{}
	}
	(*dst)[j.Item]++
	j.Count--
	if j.Count > 0 {
		j.End = j.End.Add(u.Duration(p, j.Item, 1))
		return
	}
	p.Yard = nil
	d := defs[j.Item]
	u.emit(u.Player(p.Owner), j.End, EvShipsBuilt, p.Coords, d.Name)
}

// sendFleet valida y lanza una flota desde p. Cobra naves, carga y combustible.
func (u *Universe) sendFleet(pl *Player, p *Planet, c Command) error {
	if len(c.Ships) == 0 {
		return ErrNoShips
	}
	for id, n := range c.Ships {
		if !isShip[id] || n <= 0 || p.Ships[id] < n {
			return ErrNoShips
		}
	}
	if c.Speed < 10 || c.Speed > 100 || c.Speed%10 != 0 {
		return ErrSpeed
	}
	// Reciclar en la propia posición sí vale: los escombros de una incursión
	// repelida caen en la órbita de la filial.
	if !c.To.Valid() || (c.To == p.Coords && c.Mission != MissionRecycle) {
		return ErrTarget
	}
	target := u.PlanetAt(c.To)
	switch c.Mission {
	case MissionTransport, MissionDeploy:
		if target == nil || target.Owner != pl.ID {
			return ErrTarget
		}
	case MissionColonize:
		if target != nil {
			return ErrTarget
		}
		if c.Ships["colony_ship"] == 0 {
			return ErrNoShips
		}
	case MissionRecycle:
		if c.Ships["recycler"] == 0 {
			return ErrNoShips
		}
	case MissionAttack:
		if target == nil || target.Owner == pl.ID {
			return ErrTarget
		}
	case MissionSpy:
		if target != nil && target.Owner == pl.ID {
			return ErrTarget
		}
		for id := range c.Ships {
			if id != "probe" {
				return ErrNoShips
			}
		}
	default:
		return ErrMission
	}
	for _, v := range c.Cargo {
		if v < 0 {
			return ErrCargo
		}
	}
	if c.Cargo[0]+c.Cargo[1]+c.Cargo[2] > CargoCapacity(c.Ships) {
		return ErrCargo
	}
	need := c.Cargo
	need[Plasma] += Fuel(c.Ships, p.Coords, c.To, c.Speed)
	if !covers(p.Res, need) {
		return ErrFunds
	}

	p.Res = sub(p.Res, need)
	ships := map[string]int{}
	for id, n := range c.Ships {
		ships[id] = n
		if p.Ships[id] -= n; p.Ships[id] == 0 {
			delete(p.Ships, id)
		}
	}
	dur := u.FlightTime(pl, ships, p.Coords, c.To, c.Speed)
	u.NextFleet++
	u.Fleets = append(u.Fleets, &Fleet{
		ID: u.NextFleet, Owner: pl.ID, Origin: p.ID, From: p.Coords, To: c.To, Mission: c.Mission,
		Ships: ships, Cargo: c.Cargo, Depart: u.Now, Arrive: u.Now.Add(dur), Return: u.Now.Add(2 * dur),
	})
	if c.Mission == MissionAttack {
		u.emit(u.Player(target.Owner), u.Now, EvAttackIncoming, c.To, pl.Name)
	}
	return nil
}

// cancelFleet hace volver una flota de ida: tarda en volver lo que llevaba volando.
func (u *Universe) cancelFleet(pl *Player, id int) error {
	for _, f := range u.Fleets {
		if f.ID == id && f.Owner == pl.ID && !f.Back {
			f.Back = true
			f.Return = u.Now.Add(u.Now.Sub(f.Depart))
			return nil
		}
	}
	return ErrNoFleet
}

// arrive ejecuta la misión de f al llegar a su destino.
func (u *Universe) arrive(f *Fleet) {
	pl, t := u.Player(f.Owner), f.Arrive
	target := u.PlanetAt(f.To)
	f.Back = true
	switch f.Mission {
	case MissionTransport:
		if target != nil && target.Owner == f.Owner {
			target.Res = add(target.Res, f.Cargo)
			f.Cargo = Resources{}
			u.emit(pl, t, EvDelivered, f.To, target.Name)
		}
	case MissionDeploy:
		if target != nil && target.Owner == f.Owner {
			land(target, f)
			u.removeFleet(f)
			u.emit(pl, t, EvDeployed, f.To, target.Name)
		}
	case MissionColonize:
		switch {
		case target != nil:
			u.emit(pl, t, EvOccupied, f.To, target.Name)
		case len(u.PlanetsOf(f.Owner)) >= MaxPlanets(pl):
			u.emit(pl, t, EvNoLicense, f.To, "")
		default:
			name := fmt.Sprintf("Filial %s %d", u.SystemName(f.To.G, f.To.S), f.To.P)
			np := u.newPlanet(fmt.Sprintf("%s-f%d", f.Owner, f.ID), f.Owner, name, f.To)
			np.Res, f.Cargo = f.Cargo, Resources{}
			if f.Ships["colony_ship"]--; f.Ships["colony_ship"] == 0 {
				delete(f.Ships, "colony_ship") // la colonizadora se desmonta para fundar la filial
			}
			u.emit(pl, t, EvColonized, f.To, name)
			for _, o := range u.Planets { // colonizar en su sistema molesta a quien ya está
				if o.Coords.G == f.To.G && o.Coords.S == f.To.S {
					u.provoke(o.Owner, f.Owner, 10)
				}
			}
			if IsCorp(f.Owner) {
				u.news(t, EvNewsColony, f.To, pl.Name)
			}
			if len(f.Ships) == 0 {
				u.removeFleet(f)
			}
		}
	case MissionRecycle:
		d := u.Debris[f.To]
		room := defs["recycler"].Cargo*float64(f.Ships["recycler"]) - (f.Cargo[0] + f.Cargo[1] + f.Cargo[2])
		var got Resources
		for _, r := range []int{Ferrite, Silicon} {
			got[r] = min(d[r], max(room, 0))
			room -= got[r]
		}
		f.Cargo, d = add(f.Cargo, got), sub(d, got)
		if d == (Resources{}) {
			delete(u.Debris, f.To)
		} else {
			u.Debris[f.To] = d
		}
		u.emit(pl, t, EvRecycled, f.To, fmt.Sprintf("%.0f/%.0f", got[Ferrite], got[Silicon]))
	case MissionSpy:
		r := u.spy(pl, f)
		addReport(pl, r)
		u.emit(pl, t, EvReport, f.To, r.Target)
		if target != nil {
			u.emit(u.Player(target.Owner), t, EvSpied, f.To, pl.Name)
			u.provoke(target.Owner, f.Owner, 5)
		}
		u.counterSpy(f, target)
	case MissionAttack:
		u.attack(f, target)
	}
}

// spy redacta el informe de Due diligence. El detalle crece con Contrainteligencia
// y con el número de satélites enviados.
func (u *Universe) spy(pl *Player, f *Fleet) Report {
	fields, temp := u.positionStats(f.To)
	r := Report{Kind: ReportSpy, At: f.Arrive, Coords: f.To, Fields: fields, Temp: temp, Debris: u.Debris[f.To],
		Detail: pl.Research["counterintel"] + f.Ships["probe"]/2}
	p := u.PlanetAt(f.To)
	if p == nil {
		return r
	}
	r.Target, r.Res, r.Fields, r.Temp = p.Name, p.Res, p.Fields, p.Temp
	if o := u.Player(p.Owner); o != nil {
		r.Owner = o.Name
	}
	if r.Detail >= 2 {
		r.Buildings = copyMap(p.Buildings)
	}
	if r.Detail >= 4 {
		r.Ships = copyMap(p.Ships)
		for id, n := range p.Defense {
			r.Ships[id] = n // las defensas van con la flota: es lo que dispara
		}
	}
	if o := u.Player(p.Owner); r.Detail >= 6 && o != nil {
		r.Research = copyMap(o.Research)
	}
	return r
}

// returnHome aterriza la flota en su planeta de origen.
func (u *Universe) returnHome(f *Fleet) {
	if f.Owner == npcs[0].ID { // los drones de la ACU se desmontan al volver
		u.removeFleet(f)
		return
	}
	if home := u.Planet(f.Origin); home != nil && home.Owner == f.Owner {
		land(home, f)
	}
	u.removeFleet(f)
	u.emit(u.Player(f.Owner), f.Return, EvReturned, f.From, f.Mission)
}

// land deja naves y carga de f en p.
func land(p *Planet, f *Fleet) {
	if p.Ships == nil {
		p.Ships = map[string]int{}
	}
	for id, n := range f.Ships {
		p.Ships[id] += n
	}
	p.Res = add(p.Res, f.Cargo)
}

func (u *Universe) removeFleet(f *Fleet) {
	u.Fleets = slices.DeleteFunc(u.Fleets, func(x *Fleet) bool { return x == f })
}

func copyMap(m map[string]int) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func covers(have, need Resources) bool {
	return have[0] >= need[0] && have[1] >= need[1] && have[2] >= need[2]
}

func sub(a, b Resources) Resources { return Resources{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

package engine

import (
	"errors"
	"math"
	"time"
)

// Eventos de las corporaciones.
const (
	EvAttackIncoming = "attack_incoming" // Detail: nombre del atacante; Coords: filial atacada
	EvSpied          = "spied"           // Detail: nombre de quien espía; Coords: filial espiada

	// Noticias: lo que hacen las corporaciones, para los jugadores humanos.
	EvNewsColony = "news_colony" // Detail: corporación
	EvNewsBattle = "news_battle" // Detail: "atacante|defensor|ganador" (ganador: attacker, defender, draw)
	EvNewsLeader = "news_leader" // Detail: nueva franquicia líder
)

var (
	ErrEmbargo = errors.New("Kiru Logistics no comercia con su franquicia")
	ErrMarket  = errors.New("operación de mercado no válida")
	ErrStock   = errors.New("Kiru no tiene existencias suficientes")
)

// thinkEvery es cada cuánto juegan su turno las corporaciones (tiempo de juego).
const thinkEvery = 2 * time.Hour

// thinksPerDay: turnos por día de juego (para la decadencia y el ranking).
const thinksPerDay = int(24 * time.Hour / thinkEvery)

func (u *Universe) thinkInterval() time.Duration {
	return time.Duration(float64(thinkEvery) / u.Speed).Round(time.Second)
}

// IsCorp dice si id es una corporación rival (no la ACU ni un jugador).
func IsCorp(id string) bool { return id != npcs[0].ID && isNPC(id) }

// think es el turno de las corporaciones: el rencor se enfría, una vez al día se
// apuntan los puntos, y cada corporación ejecuta lo que decida su Brain. Los
// comandos que fallan se ignoran, como un clic del jugador sin fondos.
func (u *Universe) think() {
	u.Thinks++
	u.NextThink = u.Now.Add(u.thinkInterval())  // antes de Brain: exec no debe volver aquí
	k := math.Pow(0.9, 1/float64(thinksPerDay)) // -10 % al día hacia el rencor de partida
	for _, pl := range u.Players {
		base := Data.Corps[pl.ID].Hostility
		for _, id := range sortedKeys(pl.Hostility) {
			pl.Hostility[id] = base + (pl.Hostility[id]-base)*k
		}
	}
	if u.Thinks%thinksPerDay == 0 {
		u.sampleScores()
	}
	if u.Brain == nil {
		return
	}
	for _, pl := range u.Players {
		if !IsCorp(pl.ID) {
			continue
		}
		for _, c := range u.Brain(u, pl) {
			c.Player = pl.ID
			u.exec(c)
		}
	}
}

// Hostility es el rencor de la corporación corp hacia la franquicia id (0-100).
func Hostility(corp *Player, id string) float64 {
	if h, ok := corp.Hostility[id]; ok {
		return h
	}
	return Data.Corps[corp.ID].Hostility
}

// provoke suma rencor de la víctima (si es una corporación) hacia by.
func (u *Universe) provoke(victim, by string, amount float64) {
	pl := u.Player(victim)
	if pl == nil || !IsCorp(victim) || victim == by {
		return
	}
	if pl.Hostility == nil {
		pl.Hostility = map[string]float64{}
	}
	pl.Hostility[by] = min(100, Hostility(pl, by)+amount)
}

// news avisa a los jugadores humanos de algo que ha hecho una corporación.
func (u *Universe) news(at time.Time, kind string, c Coords, detail string) {
	for _, pl := range u.Players {
		if !isNPC(pl.ID) {
			u.emit(pl, at, kind, c, detail)
		}
	}
}

// sampleScores apunta los puntos del día de cada franquicia y anuncia si cambia el líder.
func (u *Universe) sampleScores() {
	prev := u.leader()
	for _, pl := range u.Players {
		if pl.ID == npcs[0].ID {
			continue
		}
		pl.Score = append(pl.Score, Score(u, pl.ID).Total)
		if n := len(pl.Score); n > 7 {
			pl.Score = pl.Score[n-7:]
		}
	}
	if now := u.leader(); now != nil && prev != nil && now != prev {
		u.news(u.Now, EvNewsLeader, Coords{}, now.Name)
	}
}

// leader es la franquicia con más puntos en su última anotación.
func (u *Universe) leader() *Player {
	var best *Player
	for _, pl := range u.Players {
		if n := len(pl.Score); n > 0 && (best == nil || pl.Score[n-1] > best.Score[len(best.Score)-1]) {
			best = pl
		}
	}
	return best
}

// Points son los puntos de una franquicia: uno por cada 1000 recursos invertidos.
type Points struct {
	Economy, Research, Fleet, Defense, Total float64
}

// Score calcula los puntos de la franquicia id (edificios, investigación, naves
// en tierra y en vuelo, y defensas).
func Score(u *Universe, id string) Points {
	var pt Points
	worth := func(id string, n float64) float64 {
		c := Cost(id, 1)
		return (c[0] + c[1] + c[2]) * n / 1000
	}
	levels := func(id string, l int) float64 {
		var s float64
		for i := 1; i <= l; i++ {
			c := Cost(id, i)
			s += c[0] + c[1] + c[2]
		}
		return s / 1000
	}
	for _, p := range u.Planets {
		if p.Owner != id {
			continue
		}
		for _, b := range sortedKeys(p.Buildings) {
			pt.Economy += levels(b, p.Buildings[b])
		}
		for _, s := range sortedKeys(p.Ships) {
			pt.Fleet += worth(s, float64(p.Ships[s]))
		}
		for _, d := range sortedKeys(p.Defense) {
			pt.Defense += worth(d, float64(p.Defense[d]))
		}
	}
	for _, f := range u.Fleets {
		if f.Owner == id {
			for _, s := range sortedKeys(f.Ships) {
				pt.Fleet += worth(s, float64(f.Ships[s]))
			}
		}
	}
	if pl := u.Player(id); pl != nil {
		for _, r := range sortedKeys(pl.Research) {
			pt.Research += levels(r, pl.Research[r])
		}
	}
	pt.Total = pt.Economy + pt.Research + pt.Fleet + pt.Defense
	return pt
}

// marketValue es lo que vale cada recurso en Ferrita (3:2:1, como el mercader de OGame).
var marketValue = Resources{1, 1.5, 3}

const marketCorp = "kiru"

// Market da los precios de Kiru para pl: el valor de cada recurso (en Ferrita),
// la comisión y si hay embargo. Lo escaso en los almacenes de Kiru sube de precio.
func (u *Universe) Market(pl *Player) (value Resources, fee float64, embargo bool) {
	kiru := u.Player(marketCorp)
	if kiru == nil {
		return marketValue, 0.05, true
	}
	var stock Resources
	for _, p := range u.PlanetsOf(marketCorp) {
		stock = add(stock, p.Res)
	}
	var mean float64
	for i := range stock {
		mean += stock[i] * marketValue[i] / 3
	}
	for i := range value {
		value[i] = marketValue[i]
		if n := stock[i] * marketValue[i]; n > 0 && mean > 0 {
			value[i] *= min(max(math.Pow(mean/n, 0.3), 0.8), 1.25)
		}
	}
	h := Hostility(kiru, pl.ID)
	return value, 0.05 + h/400, h >= 80
}

// trade cambia c.Amount de c.Give por c.Get con Kiru, al momento. Kiru cobra en
// la filial suya con más existencias del recurso que entrega.
func (u *Universe) trade(pl *Player, p *Planet, c Command) error {
	if c.Give == c.Get || c.Give < 0 || c.Give > 2 || c.Get < 0 || c.Get > 2 || c.Amount <= 0 || pl.ID == marketCorp {
		return ErrMarket
	}
	value, fee, embargo := u.Market(pl)
	if embargo {
		return ErrEmbargo
	}
	if p.Res[c.Give] < c.Amount {
		return ErrFunds
	}
	got := math.Floor(c.Amount * value[c.Give] / value[c.Get] * (1 - fee))
	var depot *Planet
	for _, k := range u.PlanetsOf(marketCorp) {
		if depot == nil || k.Res[c.Get] > depot.Res[c.Get] {
			depot = k
		}
	}
	if depot == nil || depot.Res[c.Get] < got {
		return ErrStock
	}
	p.Res[c.Give] -= c.Amount
	p.Res[c.Get] += got
	depot.Res[c.Give] += c.Amount
	depot.Res[c.Get] -= got
	return nil
}

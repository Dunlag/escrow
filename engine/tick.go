package engine

import "time"

// Advance simula el universo hasta now. El tiempo es "perezoso": no hay bucle de ticks.
// Entre dos eventos la producción es constante, así que se integra de golpe. En
// cada evento (obra, investigación, nave del astillero, flota que llega o vuelve)
// el estado cambia y se sigue desde ahí. Eso hace que el progreso offline (días
// con el juego cerrado) cueste lo mismo que un segundo.
// Si now es anterior a u.Now no hace nada (el tiempo no retrocede).
func (u *Universe) Advance(now time.Time) {
	for {
		at, do := u.nextEvent()
		if do == nil || at.After(now) {
			break
		}
		u.accrue(at)
		do()
	}
	u.accrue(now)
}

// nextEvent devuelve el próximo evento y la función que lo ejecuta (nil si no hay).
// Los empates se resuelven por orden fijo (planetas, jugadores, flotas, incursión; y dentro de
// cada uno por posición en su slice) para que el resultado sea determinista.
func (u *Universe) nextEvent() (time.Time, func()) {
	var best time.Time
	var do func()
	consider := func(at time.Time, f func()) {
		if do == nil || at.Before(best) {
			best, do = at, f
		}
	}
	for _, p := range u.Planets {
		if j := p.Build; j != nil {
			consider(j.End, func() {
				p.Buildings[j.Item] = j.Level
				p.Build = nil
			})
		}
		if p.Yard != nil {
			consider(p.Yard.End, func() { u.yardStep(p) })
		}
	}
	for _, pl := range u.Players {
		if j := pl.Lab; j != nil {
			consider(j.End, func() {
				pl.Research[j.Item] = j.Level
				pl.Lab = nil
			})
		}
	}
	for _, f := range u.Fleets {
		if f.Back {
			consider(f.Return, func() { u.returnHome(f) })
		} else {
			consider(f.Arrive, func() { u.arrive(f) })
		}
	}
	if !u.NextRaid.IsZero() {
		consider(u.NextRaid, u.raid)
	}
	if !u.NextThink.IsZero() {
		consider(u.NextThink, u.think)
	}
	return best, do
}

// accrue suma la producción desde u.Now hasta t, sin superar la capacidad. Si un
// recurso ya está por encima del límite (por ejemplo, por un saqueo), no se recorta.
func (u *Universe) accrue(t time.Time) {
	if !t.After(u.Now) {
		return
	}
	h := t.Sub(u.Now).Hours()
	for _, p := range u.Planets {
		rate, capa := u.Rates(p), Capacity(p)
		for i := range p.Res {
			if p.Res[i] < capa[i] {
				p.Res[i] = min(capa[i], p.Res[i]+rate[i]*h)
			}
		}
	}
	u.Now = t
}

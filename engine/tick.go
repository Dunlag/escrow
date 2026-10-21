package engine

import "time"

// Advance simula el universo hasta now. El tiempo es "perezoso": no hay bucle de ticks.
// Entre dos eventos la producción es constante, así que se integra de golpe. Al
// terminar cada trabajo las tasas cambian y se sigue desde ahí. Eso hace que el
// progreso offline (días con el juego cerrado) cueste lo mismo que un segundo.
// Si now es anterior a u.Now no hace nada (el tiempo no retrocede).
func (u *Universe) Advance(now time.Time) {
	for {
		job, finish := u.nextJob()
		if job == nil || job.End.After(now) {
			break
		}
		u.accrue(job.End)
		finish()
	}
	u.accrue(now)
}

// nextJob devuelve el trabajo que termina antes y la función que lo completa.
// Los empates se resuelven por orden de slice (planetas, luego jugadores) para
// que el resultado sea determinista.
func (u *Universe) nextJob() (*Job, func()) {
	var best *Job
	var finish func()
	for _, p := range u.Planets {
		if j := p.Build; j != nil && (best == nil || j.End.Before(best.End)) {
			best = j
			finish = func() {
				p.Buildings[j.Item] = j.Level
				p.Build = nil
			}
		}
	}
	for _, pl := range u.Players {
		if j := pl.Lab; j != nil && (best == nil || j.End.Before(best.End)) {
			best = j
			finish = func() {
				pl.Research[j.Item] = j.Level
				pl.Lab = nil
			}
		}
	}
	return best, finish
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

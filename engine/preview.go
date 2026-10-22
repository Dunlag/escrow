package engine

import (
	"maps"
	"slices"
	"time"
)

// Preview es el antes y el después de subir un edificio o una investigación un
// nivel en una filial. La interfaz lo usa para explicar qué hace cada cosa con
// cifras reales (con la eficiencia de Red de ahora).
type Preview struct {
	Level               int // nivel que se alcanza
	Rates, NextRates    Resources
	Prod, Cons          float64 // Red generada y consumida
	NextProd, NextCons  float64
	Capacity, NextCap   Resources
	Time                time.Duration // lo que tarda la obra o la investigación
	BuildDiv, NextBuild float64       // divisor de tiempo de obras (Fábrica)
	YardDiv, NextYard   float64       // divisor del astillero
	LabDiv, NextLab     float64       // divisor de la investigación
}

// NextLevel calcula el Preview de subir id un nivel en p (de su dueño). Trabaja
// sobre copias: no cambia el universo.
func (u *Universe) NextLevel(p *Planet, id string) Preview {
	pl := u.Player(p.Owner)
	lv := p.Buildings[id]
	if !isBuilding[id] && pl != nil {
		lv = pl.Research[id]
	}
	next := *p
	next.Buildings = maps.Clone(p.Buildings)
	nu := *u
	if isBuilding[id] {
		next.Buildings[id] = lv + 1
	} else if pl != nil { // la investigación es del jugador: copia con el nivel nuevo
		np := *pl
		np.Research = maps.Clone(pl.Research)
		np.Research[id] = lv + 1
		nu.Players = slices.Clone(u.Players)
		nu.Players[slices.Index(u.Players, pl)] = &np
	}
	pv := Preview{Level: lv + 1, Rates: u.Rates(p), NextRates: nu.Rates(&next),
		Capacity: Capacity(p), NextCap: Capacity(&next), Time: u.Duration(p, id, lv+1)}
	pv.Prod, pv.Cons = u.Energy(p)
	pv.NextProd, pv.NextCons = nu.Energy(&next)
	pv.BuildDiv, pv.YardDiv, pv.LabDiv = u.divisors(p)
	pv.NextBuild, pv.NextYard, pv.NextLab = nu.divisors(&next)
	return pv
}

// divisors son los divisores de tiempo de obras, astillero e investigación de p:
// lo que aceleran Fábrica, Astillero, Laboratorio y Computación cuántica.
func (u *Universe) divisors(p *Planet) (build, yard, lab float64) {
	build = Data.BuildDivisor * float64(1+p.Buildings["factory"])
	yard = Data.BuildDivisor * float64(1+p.Buildings["shipyard"])
	lab = Data.ResearchDivisor * float64(1+p.Buildings["lab"])
	if pl := u.Player(p.Owner); pl != nil {
		lab *= 1 + 0.1*float64(pl.Research["computing"])
	}
	return
}

// Unlocks son los ids que piden id como requisito, en el orden del balance.
func Unlocks(id string) []string {
	var out []string
	for _, list := range [][]ItemDef{Data.Buildings, Data.Research, Data.Ships, Data.Defenses} {
		for _, d := range list {
			if _, ok := d.Requires[id]; ok {
				out = append(out, d.ID)
			}
		}
	}
	return out
}

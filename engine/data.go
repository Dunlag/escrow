package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// Índices de recursos.
const (
	Ferrite = iota // Ferrita
	Silicon        // Silicio cuántico
	Plasma         // Plasma
)

// Resources son cantidades de Ferrita, Silicio cuántico y Plasma.
type Resources [3]float64

// ItemDef define un edificio o una investigación.
type ItemDef struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Desc     string         `json:"desc,omitempty"`
	Cost     Resources      `json:"cost"`               // coste del nivel 1
	Factor   float64        `json:"factor"`             // multiplicador de coste por nivel
	Produces Resources      `json:"produces,omitempty"` // producción base por hora
	Energy   float64        `json:"energy,omitempty"`   // >0 genera Red, <0 la consume
	Stores   Resources      `json:"stores,omitempty"`   // 1 en el recurso que almacena
	Requires map[string]int `json:"requires,omitempty"` // id -> nivel mínimo
}

// Balance son todas las constantes de juego (engine/data/balance.json).
type Balance struct {
	StartResources  Resources `json:"start_resources"`
	BaseIncome      Resources `json:"base_income"`
	BuildDivisor    float64   `json:"build_divisor"`
	ResearchDivisor float64   `json:"research_divisor"`
	Buildings       []ItemDef `json:"buildings"`
	Research        []ItemDef `json:"research"`
}

//go:embed data/balance.json
var balanceJSON []byte

// Data es el balance cargado. Solo lectura.
var Data Balance

var defs = map[string]ItemDef{}
var isBuilding = map[string]bool{}

func init() {
	if err := json.Unmarshal(balanceJSON, &Data); err != nil {
		panic(fmt.Sprintf("balance.json: %v", err))
	}
	for _, d := range Data.Buildings {
		defs[d.ID] = d
		isBuilding[d.ID] = true
	}
	for _, d := range Data.Research {
		defs[d.ID] = d
	}
}

// Def devuelve la definición de un edificio o investigación.
func Def(id string) (ItemDef, bool) {
	d, ok := defs[id]
	return d, ok
}

// Cost es lo que cuesta subir id hasta level.
func Cost(id string, level int) Resources {
	d := defs[id]
	k := math.Pow(d.Factor, float64(level-1))
	return Resources{d.Cost[0] * k, d.Cost[1] * k, d.Cost[2] * k}
}

// levelCurve es la curva de producción y consumo de OGame: L·1.1^L.
func levelCurve(l int) float64 {
	return float64(l) * math.Pow(1.1, float64(l))
}

// Energy devuelve la Red generada y consumida en un planeta.
func Energy(p *Planet) (prod, cons float64) {
	for _, d := range Data.Buildings {
		e := d.Energy * levelCurve(p.Buildings[d.ID])
		if e > 0 {
			prod += e
		} else {
			cons -= e
		}
	}
	return prod, cons
}

// Rates es la producción por hora de un planeta, con la velocidad del universo aplicada.
func (u *Universe) Rates(p *Planet) Resources {
	eff := 1.0
	if prod, cons := Energy(p); cons > prod {
		eff = prod / cons
	}
	var r Resources
	for _, d := range Data.Buildings {
		k := levelCurve(p.Buildings[d.ID]) * eff
		for i := range r {
			r[i] += d.Produces[i] * k
		}
	}
	for i := range r {
		r[i] = (r[i] + Data.BaseIncome[i]) * u.Speed
	}
	return r
}

// Capacity es el máximo almacenable de cada recurso (fórmula de OGame).
func Capacity(p *Planet) Resources {
	var levels [3]int
	for _, d := range Data.Buildings {
		for i := range levels {
			if d.Stores[i] > 0 {
				levels[i] = p.Buildings[d.ID]
			}
		}
	}
	var c Resources
	for i, l := range levels {
		c[i] = 5000 * math.Floor(2.5*math.Exp(20*float64(l)/33))
	}
	return c
}

// Duration es lo que tarda subir id hasta level en el planeta p.
func (u *Universe) Duration(p *Planet, id string, level int) time.Duration {
	c := Cost(id, level)
	div := Data.ResearchDivisor * float64(1+p.Buildings["lab"])
	if isBuilding[id] {
		div = Data.BuildDivisor * float64(1+p.Buildings["factory"])
	}
	d := time.Duration((c[Ferrite] + c[Silicon]) / div / u.Speed * float64(time.Hour)).Round(time.Second)
	return max(d, time.Second)
}

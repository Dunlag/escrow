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

// ItemDef define un edificio, una investigación o una nave.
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

	// Solo naves.
	Speed float64 `json:"speed,omitempty"` // velocidad base
	Cargo float64 `json:"cargo,omitempty"` // capacidad de carga
	Fuel  float64 `json:"fuel,omitempty"`  // consumo base de Plasma
	Drive string  `json:"drive,omitempty"` // investigación de propulsión que la acelera

	// Naves y defensas: combate. Hull vale (Ferrita + Silicio) / 10 si no se indica.
	Attack    float64        `json:"attack,omitempty"`
	Shield    float64        `json:"shield,omitempty"`
	Hull      float64        `json:"hull,omitempty"`
	Rapidfire map[string]int `json:"rapidfire,omitempty"` // objetivo -> fuego rápido
	Max       int            `json:"max,omitempty"`       // defensas: máximo por filial (0 = sin límite)
}

// Balance son todas las constantes de juego (engine/data/balance.json).
type Balance struct {
	StartResources  Resources `json:"start_resources"`
	BaseIncome      Resources `json:"base_income"`
	BuildDivisor    float64   `json:"build_divisor"`
	ResearchDivisor float64   `json:"research_divisor"`
	Buildings       []ItemDef `json:"buildings"`
	Research        []ItemDef `json:"research"`
	Ships           []ItemDef `json:"ships"`
	NPCShips        []ItemDef `json:"npc_ships"` // no se construyen: drones de la ACU
	Defenses        []ItemDef `json:"defenses"`
	Galaxy          GalaxyDef `json:"galaxy"`

	NovicePoints float64                `json:"novice_points"` // por debajo, las corporaciones no atacan
	Corps        map[string]CorpProfile `json:"corps"`
}

// CorpProfile es el carácter de una corporación rival: cómo reparte el
// presupuesto, cuánto ataca y coloniza, y qué investiga y construye.
type CorpProfile struct {
	Economy    float64  `json:"economy"` // pesos del presupuesto (suman 1)
	Fleet      float64  `json:"fleet"`
	Defense    float64  `json:"defense"`
	Aggression float64  `json:"aggression"` // probabilidad de buscar objetivo en cada turno
	Expansion  float64  `json:"expansion"`  // probabilidad de colonizar si hay licencia
	Hostility  float64  `json:"hostility"`  // rencor de partida hacia cualquiera (0-100)
	Research   []string `json:"research"`   // orden de investigación
	Ships      []string `json:"ships"`      // naves de guerra preferidas
	Defenses   []string `json:"defenses"`
}

//go:embed data/balance.json
var balanceJSON []byte

// Data es el balance cargado. Solo lectura.
var Data Balance

var defs = map[string]ItemDef{}
var isBuilding = map[string]bool{}
var isShip = map[string]bool{}
var isDefense = map[string]bool{}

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
	for _, list := range [][]ItemDef{Data.Ships, Data.NPCShips, Data.Defenses} {
		for _, d := range list {
			if d.Hull == 0 {
				d.Hull = (d.Cost[Ferrite] + d.Cost[Silicon]) / 10
			}
			defs[d.ID] = d
		}
	}
	for _, d := range append(Data.Ships, Data.NPCShips...) {
		isShip[d.ID] = true
	}
	for _, d := range Data.Defenses {
		isDefense[d.ID] = true
	}
}

// IsDefense dice si id es una defensa planetaria.
func IsDefense(id string) bool { return isDefense[id] }

// Def devuelve la definición de un edificio, investigación o nave.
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

// levelCurve es la curva de producción y consumo de OGame: L·1.1^L. Va en tabla:
// se evalúa para cada edificio de cada planeta (cientos) en cada evento.
func levelCurve(l int) float64 {
	if l < len(curve) {
		return curve[l]
	}
	return float64(l) * math.Pow(1.1, float64(l))
}

var curve = func() (t [64]float64) {
	for l := range t {
		t[l] = float64(l) * math.Pow(1.1, float64(l))
	}
	return
}()

// Energy devuelve la Red generada y consumida en un planeta. Tecnología de la Red
// del dueño suma un 5 % de Red generada por nivel.
func (u *Universe) Energy(p *Planet) (prod, cons float64) {
	for _, d := range Data.Buildings {
		e := d.Energy * levelCurve(p.Buildings[d.ID])
		if e > 0 {
			prod += e
		} else {
			cons -= e
		}
	}
	if pl := u.Player(p.Owner); pl != nil {
		prod *= 1 + 0.05*float64(pl.Research["grid_tech"])
	}
	return prod, cons
}

// Rates es la producción por hora de un planeta, con la velocidad del universo aplicada.
func (u *Universe) Rates(p *Planet) Resources {
	eff := 1.0
	if prod, cons := u.Energy(p); cons > prod {
		eff = prod / cons
	}
	var r Resources
	for _, d := range Data.Buildings {
		k := levelCurve(p.Buildings[d.ID]) * eff
		for i := range r {
			r[i] += d.Produces[i] * k
		}
	}
	r[Plasma] *= plasmaTempFactor(p.Temp)
	for i := range r {
		r[i] = (r[i] + Data.BaseIncome[i]) * u.Speed
	}
	return r
}

// plasmaTempFactor: el Plasma se cosecha mejor en planetas fríos (fórmula de OGame).
func plasmaTempFactor(temp int) float64 { return max(1.44-0.004*float64(temp), 0.1) }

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

// Duration es lo que tarda subir id hasta level en el planeta p. Para una nave,
// lo que tarda una unidad (level 1) en el astillero.
func (u *Universe) Duration(p *Planet, id string, level int) time.Duration {
	c := Cost(id, level)
	build, yard, div := u.divisors(p)
	switch {
	case isBuilding[id]:
		div = build
	case isShip[id] || isDefense[id]:
		div = yard
	}
	d := time.Duration((c[Ferrite] + c[Silicon]) / div / u.Speed * float64(time.Hour)).Round(time.Second)
	return max(d, time.Second)
}

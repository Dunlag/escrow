package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
)

// Coords es una posición G:S:P (galaxia, sistema, posición), empezando en 1.
type Coords struct{ G, S, P int }

func (c Coords) String() string { return fmt.Sprintf("%d:%d:%d", c.G, c.S, c.P) }

// MarshalText permite usar Coords como clave de mapa en JSON ("2:118:7").
func (c Coords) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

func (c *Coords) UnmarshalText(b []byte) error {
	_, err := fmt.Sscanf(string(b), "%d:%d:%d", &c.G, &c.S, &c.P)
	return err
}

// Valid dice si c está dentro del universo.
func (c Coords) Valid() bool {
	g := Data.Galaxy
	return c.G >= 1 && c.G <= g.Galaxies && c.S >= 1 && c.S <= g.Systems && c.P >= 1 && c.P <= g.Positions
}

// GalaxyDef son las dimensiones y la densidad del universo (balance.json).
type GalaxyDef struct {
	Galaxies  int     `json:"galaxies"`
	Systems   int     `json:"systems"`
	Positions int     `json:"positions"`
	Fields    []int   `json:"fields"`    // campos base por posición (como en OGame)
	Occupancy float64 `json:"occupancy"` // fracción de posiciones ocupadas al empezar
	Debris    float64 `json:"debris"`    // fracción de sistemas con pecios de la ACU
}

// Corporaciones que pueblan la galaxia (sin IA hasta el M5) y la ACU, cuyas
// colonias congeladas son los planetas inactivos.
var npcs = []struct{ ID, Name, Short string }{
	{"acu", "Autoridad Colonial Unificada", "ACU"},
	{"htm", "Halvorsen-Tessaly Mining", "HTM"},
	{"obs", "Obsidian Mutual", "OBS"},
	{"kiru", "Kiru Logistics", "KIRU"},
}

//go:embed data/names.json
var namesJSON []byte

// names son los nombres de sistemas y de colonias de la ACU (generados con IA
// local y revisados).
var names struct {
	Systems  []string `json:"systems"`
	Colonies []string `json:"colonies"`
}

func init() {
	if err := json.Unmarshal(namesJSON, &names); err != nil {
		panic(fmt.Sprintf("names.json: %v", err))
	}
}

// SystemName es el nombre del sistema G:S.
func (u *Universe) SystemName(g, s int) string {
	i := (g-1)*Data.Galaxy.Systems + (s - 1)
	if i < 0 || i >= len(u.SystemNames) {
		return fmt.Sprintf("Sistema %d:%d", g, s)
	}
	return u.SystemNames[i]
}

// PlanetAt devuelve el planeta en c, o nil si la posición está vacía.
func (u *Universe) PlanetAt(c Coords) *Planet {
	for _, p := range u.Planets {
		if p.Coords == c {
			return p
		}
	}
	return nil
}

// Distance entre dos posiciones, con las fórmulas de OGame.
func Distance(a, b Coords) float64 {
	switch {
	case a.G != b.G:
		return 20000 * math.Abs(float64(a.G-b.G))
	case a.S != b.S:
		return 2700 + 95*math.Abs(float64(a.S-b.S))
	case a.P != b.P:
		return 1000 + 5*math.Abs(float64(a.P-b.P))
	}
	return 5
}

// positionStats da los campos y la temperatura de una posición. Dependen solo de
// la semilla y las coordenadas: un planeta colonizado más tarde tiene las mismas
// que vio el satélite espía.
func (u *Universe) positionStats(c Coords) (fields, temp int) {
	r := rand.New(rand.NewPCG(uint64(u.Seed)^0x5eed5eed, uint64(c.G)<<32|uint64(c.S)<<16|uint64(c.P)))
	base := Data.Galaxy.Fields[(c.P-1)%len(Data.Galaxy.Fields)]
	fields = int(float64(base) * (0.8 + 0.4*r.Float64()))
	temp = 240 - (c.P-1)*27 + r.IntN(41) - 20 // cerca de la estrella, calor
	return
}

// generate crea los sistemas, las corporaciones rivales con sus filiales, las
// colonias congeladas de la ACU y los pecios. Todo sale de la semilla.
func (u *Universe) generate() {
	g := Data.Galaxy
	rng := rand.New(rand.NewPCG(uint64(u.Seed), 1))

	total := g.Galaxies * g.Systems
	u.SystemNames = make([]string, total)
	for i := range total {
		u.SystemNames[i] = names.Systems[i%len(names.Systems)]
		if i >= len(names.Systems) { // por si hay menos nombres que sistemas
			u.SystemNames[i] += fmt.Sprintf("-%d", i/len(names.Systems)+1)
		}
	}

	for _, n := range npcs {
		pl := &Player{ID: n.ID, Name: n.Name, Research: map[string]int{}}
		if n.ID != "acu" {
			pl.Research = map[string]int{"chem_drive": 4, "counterintel": 2, "grid_tech": 3,
				"weapons_tech": 2, "shield_tech": 2, "armor_tech": 2}
		}
		u.Players = append(u.Players, pl)
	}

	count := map[string]int{}
	for gi := 1; gi <= g.Galaxies; gi++ {
		for si := 1; si <= g.Systems; si++ {
			for pi := 1; pi <= g.Positions; pi++ {
				if rng.Float64() >= g.Occupancy {
					continue
				}
				n := npcs[0] // 55 % colonias de la ACU, el resto repartido entre las 3 corporaciones
				if x := rng.Float64(); x >= 0.55 {
					n = npcs[1+min(int((x-0.55)/0.15), 2)]
				}
				count[n.ID]++
				c := Coords{gi, si, pi}
				if n.ID == "acu" {
					name := names.Colonies[rng.IntN(len(names.Colonies))]
					p := u.newPlanet(fmt.Sprintf("acu-%d", count[n.ID]), n.ID, name, c)
					seedACU(p, rng)
				} else {
					p := u.newPlanet(fmt.Sprintf("%s-%d", n.ID, count[n.ID]), n.ID,
						fmt.Sprintf("%s Filial %d", n.Short, count[n.ID]), c)
					seedCorp(p, rng)
				}
			}
			if rng.Float64() < g.Debris {
				c := Coords{gi, si, 1 + rng.IntN(g.Positions)}
				u.Debris[c] = Resources{float64(2000 + rng.IntN(28000)), float64(1000 + rng.IntN(14000)), 0}
			}
		}
	}
	for _, n := range npcs[1:] { // licencia para lo que ya tienen y dos filiales más
		u.Player(n.ID).Charter = count[n.ID] + 1
	}
}

// seedCorp equipa una filial corporativa: economía media y algo de flota.
func seedCorp(p *Planet, r *rand.Rand) {
	lv := func(lo, hi int) int { return lo + r.IntN(hi-lo+1) }
	p.Buildings = map[string]int{
		"ferrite_mine": lv(6, 14), "silicon_mine": lv(5, 12), "plasma_extractor": lv(2, 8),
		"grid_plant": lv(8, 14), "factory": lv(2, 6), "shipyard": lv(2, 6), "lab": lv(1, 5),
		"ferrite_store": lv(1, 3), "silicon_store": lv(1, 3), "plasma_tank": lv(0, 2),
	}
	p.Ships = map[string]int{"small_cargo": lv(0, 20), "large_cargo": lv(0, 5), "probe": lv(0, 10),
		"light_fighter": lv(0, 30), "heavy_fighter": lv(0, 8), "cruiser": lv(0, 3)}
	p.Defense = map[string]int{"laser_turret": lv(5, 40), "ion_cannon": lv(0, 8), "gauss_cannon": lv(0, 3)}
	fillRes(p, r, 0.2, 0.7)
}

// seedACU equipa una colonia congelada: infraestructura vieja, almacenes llenos,
// sin flota, con unas torretas viejas. Los botines del M4.
func seedACU(p *Planet, r *rand.Rand) {
	lv := func(lo, hi int) int { return lo + r.IntN(hi-lo+1) }
	p.Buildings = map[string]int{
		"ferrite_mine": lv(10, 18), "silicon_mine": lv(8, 16), "plasma_extractor": lv(4, 10),
		"grid_plant": lv(10, 18), "ferrite_store": lv(3, 6), "silicon_store": lv(3, 6), "plasma_tank": lv(2, 5),
	}
	p.Defense = map[string]int{"laser_turret": lv(2, 15), "ion_cannon": lv(0, 3)}
	fillRes(p, r, 0.6, 1.0)
}

// fillRes llena los almacenes entre lo y hi de su capacidad.
func fillRes(p *Planet, r *rand.Rand, lo, hi float64) {
	capa := Capacity(p)
	for i := range p.Res {
		p.Res[i] = math.Floor(capa[i] * (lo + (hi-lo)*r.Float64()))
	}
}

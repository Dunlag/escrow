package engine

import (
	"math/rand/v2"
	"time"
)

// SaveVersion cambia cuando el formato del universo deja de ser compatible. Una
// partida guardada con otra versión no se puede continuar.
const SaveVersion = 5

// Universe es el estado completo de una partida. Es serializable y determinista.
type Universe struct {
	Version int       `json:"version"`
	Seed    int64     `json:"seed"`
	Speed   float64   `json:"speed"` // multiplicador: x1, x10, x100...
	Now     time.Time `json:"now"`   // hasta dónde se ha simulado
	Players []*Player `json:"players"`
	Planets []*Planet `json:"planets"`

	SystemNames []string             `json:"system_names"` // índice: (G-1)·sistemas + (S-1)
	Debris      map[Coords]Resources `json:"debris,omitempty"`
	Fleets      []*Fleet             `json:"fleets,omitempty"`
	NextFleet   int                  `json:"next_fleet"`
	NextEvent   int                  `json:"next_event"`
	NextRaid    time.Time            `json:"next_raid"`  // próxima incursión de drones de la ACU
	Raids       int                  `json:"raids"`      // incursiones lanzadas (semilla de la siguiente)
	NextThink   time.Time            `json:"next_think"` // próximo turno de las corporaciones
	Thinks      int                  `json:"thinks"`     // turnos jugados (semilla de la IA)

	// Brain decide los comandos de una corporación en su turno. Lo pone quien
	// carga la partida (ai.Decide); con nil las corporaciones no hacen nada.
	Brain func(u *Universe, pl *Player) []Command `json:"-"`
}

// Player es una franquicia (del jugador o de una corporación rival).
type Player struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Research map[string]int `json:"research"`
	Lab      *Job           `json:"lab,omitempty"` // investigación en curso
	Reports  []Report       `json:"reports,omitempty"`
	Events   []Event        `json:"events,omitempty"`

	Charter   int                `json:"charter,omitempty"`   // filiales extra de la concesión (corporaciones)
	Hostility map[string]float64 `json:"hostility,omitempty"` // corporaciones: rencor hacia cada franquicia (0-100)
	Score     []float64          `json:"score,omitempty"`     // puntos al final de cada día de juego (los 7 últimos)
}

// Planet es una filial.
type Planet struct {
	ID        string         `json:"id"`
	Owner     string         `json:"owner"`
	Name      string         `json:"name"`
	Coords    Coords         `json:"coords"`
	Fields    int            `json:"fields"` // máximo de niveles de edificio (0 = sin límite)
	Temp      int            `json:"temp"`   // temperatura máxima en °C
	Res       Resources      `json:"res"`
	Buildings map[string]int `json:"buildings"`
	Ships     map[string]int `json:"ships,omitempty"`
	Defense   map[string]int `json:"defense,omitempty"`
	Build     *Job           `json:"build,omitempty"` // construcción en curso
	Yard      *Job           `json:"yard,omitempty"`  // astillero: naves en cola
}

// Job es una construcción, investigación o tanda del astillero en curso.
type Job struct {
	Item   string    `json:"item"`
	Level  int       `json:"level,omitempty"`
	Count  int       `json:"count,omitempty"` // astillero: naves que faltan (End es la siguiente)
	Planet string    `json:"planet"`          // planeta que la paga
	Cost   Resources `json:"cost"`            // para reembolsar si se cancela
	End    time.Time `json:"end"`
}

// Event es algo que el motor comunica al jugador (lo lee LEDGER-7). Seq crece
// siempre: la interfaz recuerda el último que mostró.
type Event struct {
	Seq    int       `json:"seq"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Coords Coords    `json:"coords"`
	Detail string    `json:"detail,omitempty"`
}

// NewUniverse crea un universo con su galaxia generada a partir de la semilla.
func NewUniverse(seed int64, speed float64, now time.Time) *Universe {
	u := &Universe{Version: SaveVersion, Seed: seed, Speed: speed, Now: now, Debris: map[Coords]Resources{}}
	u.generate()
	u.NextRaid = now.Add(u.raidInterval(raidRNG(seed, ^uint64(0))))
	u.NextThink = now.Add(u.thinkInterval())
	return u
}

// AddPlayer crea una franquicia con su filial inicial en una posición libre
// (elegida con la semilla: misma partida, mismo sitio).
func (u *Universe) AddPlayer(id, name string) *Player {
	pl := &Player{ID: id, Name: name, Research: map[string]int{}}
	u.Players = append(u.Players, pl)
	rng := rand.New(rand.NewPCG(uint64(u.Seed), hashString(id)))
	g := Data.Galaxy
	for {
		// Posiciones centrales (4–12): planetas grandes y templados para empezar.
		c := Coords{1 + rng.IntN(g.Galaxies), 1 + rng.IntN(g.Systems), 4 + rng.IntN(9)}
		if u.PlanetAt(c) != nil {
			continue
		}
		p := u.newPlanet(id+"-home", id, "Concesión "+name, c)
		p.Res = Data.StartResources
		return pl
	}
}

// newPlanet añade un planeta vacío en c con los campos y temperatura de esa posición.
func (u *Universe) newPlanet(id, owner, name string, c Coords) *Planet {
	fields, temp := u.positionStats(c)
	p := &Planet{ID: id, Owner: owner, Name: name, Coords: c, Fields: fields, Temp: temp,
		Buildings: map[string]int{}, Ships: map[string]int{}}
	u.Planets = append(u.Planets, p)
	return p
}

// Player busca una franquicia por id.
func (u *Universe) Player(id string) *Player {
	for _, p := range u.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Planet busca un planeta por id.
func (u *Universe) Planet(id string) *Planet {
	for _, p := range u.Planets {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// PlanetsOf devuelve las filiales de un jugador, en orden de fundación.
func (u *Universe) PlanetsOf(owner string) []*Planet {
	var out []*Planet
	for _, p := range u.Planets {
		if p.Owner == owner {
			out = append(out, p)
		}
	}
	return out
}

// emit registra un evento para el jugador (se guardan los 100 últimos).
func (u *Universe) emit(pl *Player, at time.Time, kind string, c Coords, detail string) {
	if pl == nil {
		return
	}
	u.NextEvent++
	pl.Events = append(pl.Events, Event{Seq: u.NextEvent, At: at, Kind: kind, Coords: c, Detail: detail})
	if n := len(pl.Events); n > 100 {
		pl.Events = pl.Events[n-100:]
	}
}

// hashString convierte un texto en una semilla (FNV-1a).
func hashString(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

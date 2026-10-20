package engine

import "time"

// Universe es el estado completo de una partida. Es serializable y determinista.
type Universe struct {
	Seed    int64     `json:"seed"`
	Speed   float64   `json:"speed"` // multiplicador: x1, x10, x100...
	Now     time.Time `json:"now"`   // hasta dónde se ha simulado
	Players []*Player `json:"players"`
	Planets []*Planet `json:"planets"`
}

// Player es una franquicia.
type Player struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Research map[string]int `json:"research"`
	Lab      *Job           `json:"lab,omitempty"` // investigación en curso
}

// Planet es una filial.
type Planet struct {
	ID        string         `json:"id"`
	Owner     string         `json:"owner"`
	Name      string         `json:"name"`
	Res       Resources      `json:"res"`
	Buildings map[string]int `json:"buildings"`
	Build     *Job           `json:"build,omitempty"` // construcción en curso
}

// Job es una construcción o investigación en curso.
type Job struct {
	Item   string    `json:"item"`
	Level  int       `json:"level"`
	Planet string    `json:"planet"` // planeta que la paga
	Cost   Resources `json:"cost"`   // para reembolsar si se cancela
	End    time.Time `json:"end"`
}

// NewUniverse crea un universo vacío.
func NewUniverse(seed int64, speed float64, now time.Time) *Universe {
	return &Universe{Seed: seed, Speed: speed, Now: now}
}

// AddPlayer crea una franquicia con su filial inicial.
func (u *Universe) AddPlayer(id, name string) *Player {
	pl := &Player{ID: id, Name: name, Research: map[string]int{}}
	u.Players = append(u.Players, pl)
	u.Planets = append(u.Planets, &Planet{
		ID:        id + "-home",
		Owner:     id,
		Name:      "Concesión " + name,
		Res:       Data.StartResources,
		Buildings: map[string]int{},
	})
	return pl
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

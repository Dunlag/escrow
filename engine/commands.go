package engine

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Tipos de comando.
const (
	CmdBuild          = "build"
	CmdResearch       = "research"
	CmdCancelBuild    = "cancel_build"
	CmdCancelResearch = "cancel_research"
	CmdBuildShips     = "build_ships"
	CmdSendFleet      = "send_fleet"
	CmdCancelFleet    = "cancel_fleet"
	CmdTrade          = "trade"
)

// Command es la única forma de cambiar el universo. Se puede serializar, así que
// en el modo online será el mensaje que el cliente manda al servidor.
type Command struct {
	Kind   string `json:"kind"`
	Player string `json:"player"`
	Planet string `json:"planet"`
	Item   string `json:"item,omitempty"`

	Count   int            `json:"count,omitempty"`   // build_ships: cuántas naves
	Ships   map[string]int `json:"ships,omitempty"`   // send_fleet: naves que salen
	To      Coords         `json:"to,omitempty"`      // send_fleet: destino
	Mission string         `json:"mission,omitempty"` // send_fleet: misión
	Cargo   Resources      `json:"cargo,omitempty"`   // send_fleet: carga
	Speed   int            `json:"speed,omitempty"`   // send_fleet: % de velocidad (10-100)
	Fleet   int            `json:"fleet,omitempty"`   // cancel_fleet: id de la flota

	Give   int     `json:"give,omitempty"`   // trade: recurso que se entrega
	Get    int     `json:"get,omitempty"`    // trade: recurso que se recibe
	Amount float64 `json:"amount,omitempty"` // trade: cantidad entregada
}

// Errores que la UI puede mostrar tal cual.
var (
	ErrNotOwner     = errors.New("acceso denegado: la filial no pertenece a tu franquicia")
	ErrUnknownItem  = errors.New("activo desconocido")
	ErrBusy         = errors.New("cola ocupada")
	ErrNothingQueue = errors.New("no hay nada en cola")
	ErrFunds        = errors.New("fondos insuficientes")
)

// Apply avanza el universo hasta now y ejecuta el comando.
func (u *Universe) Apply(c Command, now time.Time) error {
	u.Advance(now)
	return u.exec(c)
}

// exec ejecuta el comando en u.Now. Lo usan Apply y los turnos de la IA.
func (u *Universe) exec(c Command) error {
	pl, p := u.Player(c.Player), u.Planet(c.Planet)
	if pl == nil || p == nil || p.Owner != pl.ID {
		return ErrNotOwner
	}
	switch c.Kind {
	case CmdBuild:
		if !isBuilding[c.Item] {
			return ErrUnknownItem
		}
		if p.Build != nil {
			return ErrBusy
		}
		if p.Fields > 0 && usedFields(p) >= p.Fields {
			return ErrNoFields
		}
		job, err := u.start(pl, p, c.Item, p.Buildings[c.Item]+1)
		if err != nil {
			return err
		}
		p.Build = job
	case CmdResearch:
		if _, ok := defs[c.Item]; !ok || isBuilding[c.Item] || isShip[c.Item] {
			return ErrUnknownItem
		}
		if pl.Lab != nil {
			return ErrBusy
		}
		job, err := u.start(pl, p, c.Item, pl.Research[c.Item]+1)
		if err != nil {
			return err
		}
		pl.Lab = job
	case CmdCancelBuild:
		if p.Build == nil {
			return ErrNothingQueue
		}
		p.Res = add(p.Res, p.Build.Cost)
		p.Build = nil
	case CmdCancelResearch:
		if pl.Lab == nil {
			return ErrNothingQueue
		}
		// El reembolso va al planeta que pagó, que puede no ser c.Planet.
		if src := u.Planet(pl.Lab.Planet); src != nil {
			src.Res = add(src.Res, pl.Lab.Cost)
		}
		pl.Lab = nil
	case CmdBuildShips:
		return u.buildShips(pl, p, c)
	case CmdSendFleet:
		return u.sendFleet(pl, p, c)
	case CmdCancelFleet:
		return u.cancelFleet(pl, c.Fleet)
	case CmdTrade:
		return u.trade(pl, p, c)
	default:
		return fmt.Errorf("comando desconocido: %q", c.Kind)
	}
	return nil
}

// start comprueba requisitos y fondos, cobra y devuelve el trabajo.
func (u *Universe) start(pl *Player, p *Planet, id string, level int) (*Job, error) {
	if missing := Missing(pl, p, id); len(missing) > 0 {
		return nil, fmt.Errorf("requisitos pendientes: %v", missing)
	}
	cost := Cost(id, level)
	for i := range cost {
		if p.Res[i] < cost[i] {
			return nil, ErrFunds
		}
	}
	for i := range cost {
		p.Res[i] -= cost[i]
	}
	return &Job{Item: id, Level: level, Planet: p.ID, Cost: cost, End: u.Now.Add(u.Duration(p, id, level))}, nil
}

// Missing lista los requisitos que faltan para id ("lab 1", ...). Útil para la UI.
func Missing(pl *Player, p *Planet, id string) []string {
	var out []string
	for req, lvl := range defs[id].Requires {
		have := pl.Research[req]
		if isBuilding[req] {
			have = p.Buildings[req]
		}
		if have < lvl {
			out = append(out, fmt.Sprintf("%s %d", defs[req].Name, lvl))
		}
	}
	slices.Sort(out) // los maps no tienen orden; el mensaje sí debe tenerlo
	return out
}

func add(a, b Resources) Resources {
	return Resources{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

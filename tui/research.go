package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
)

// researchScreen es I+D: las investigaciones de la franquicia.
type researchScreen struct{ list itemList }

func (*researchScreen) title() string { return "I+D" }

func (s *researchScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	return s.list.update(m, msg, researchSpec)
}

func (s *researchScreen) view(m *Model, w, h int) string {
	return s.list.view(m, researchSpec, w, h)
}

var researchSpec = listSpec{
	items:   engine.Data.Research,
	level:   func(m *Model, id string) int { return m.U.Player(PlayerID).Research[id] },
	job:     func(m *Model) *engine.Job { return m.U.Player(PlayerID).Lab },
	build:   engine.CmdResearch,
	cancel:  engine.CmdCancelResearch,
	verb:    "investigar",
	scene:   researchScene,
	effects: researchEffects,
	extra:   researchExtra,
}

// researchScene es el artefacto 3D de un id. Gira más rápido si es el que está en
// el laboratorio.
func researchScene(m *Model, id string, level int) art.Scene {
	j := m.U.Player(PlayerID).Lab
	return art.Research(id, level, j != nil && j.Item == id)
}

// researchEffects dice qué da subir una investigación un nivel. Lo que cambia la
// Red o las filiales sale de pv o de la licencia; lo demás, de techEffect.
func researchEffects(m *Model, def engine.ItemDef, pv engine.Preview) []string {
	pl := m.U.Player(PlayerID)
	lvl := pl.Research[def.ID]
	out := []string{fmt.Sprintf("Con nv %d: %s", lvl+1, techEffect(def.ID, lvl+1))}
	switch def.ID {
	case "grid_tech":
		out = append(out, fmt.Sprintf("Red generada en esta filial: %s → %s", num(pv.Prod), num(pv.NextProd)))
	case "licenses":
		out = append(out, fmt.Sprintf("Filiales posibles: %d → %d", engine.MaxPlanets(pl), engine.MaxPlanets(pl)+1))
	}
	return out
}

// researchExtra es el bloque bajo la ficha de I+D: el laboratorio que investiga, la
// investigación en curso y lo que ya da cada una.
func researchExtra(m *Model, lw int) []string {
	th := m.th()
	pl := m.U.Player(PlayerID)
	p := m.Planet()
	b := []string{fg(th.Accent2).Bold(true).Render("LABORATORIO")}
	if lab := p.Buildings["lab"]; lab == 0 {
		b = append(b, wrapStyled(fg(th.Warn), "Sin Laboratorio de I+D no hay investigación. Constrúyelo en ACTIVOS.", lw)...)
	} else {
		// El divisor del laboratorio: el tiempo de investigación se divide entre él.
		div := (1 + float64(lab)) * (1 + 0.1*float64(pl.Research["computing"]))
		b = append(b, wrapStyled(fg(th.Fg), fmt.Sprintf("nv %d: el tiempo de investigación se divide entre %s", lab, strings.ReplaceAll(fmt.Sprintf("%.1f", div), ".", ",")), lw)...)
	}
	if j := pl.Lab; j != nil {
		name := j.Item
		if d, ok := engine.Def(j.Item); ok {
			name = d.Name
		}
		left := max(j.End.Sub(m.U.Now), 0)
		b = append(b, wrapStyled(fg(th.Accent2), fmt.Sprintf("En curso: %s nv %d · restante %s", name, j.Level, dur(left)), lw)...)
	} else {
		b = append(b, fg(th.Dim).Render("Sin investigación en curso."))
	}
	if pl.Research["grid_tech"] == 0 {
		b = append(b, wrapStyled(fg(th.Accent), "Consejo: la Red la da el Nodo de la Red (ACTIVOS); la Tecnología de la Red la amplía un 5 % por nivel.", lw)...)
	}
	b = append(b, "", fg(th.Accent2).Bold(true).Render("EFECTOS VIGENTES"))
	for _, d := range engine.Data.Research {
		lvl := pl.Research[d.ID]
		txt, st := "sin efecto todavía", fg(th.Dim)
		if lvl > 0 {
			txt, st = techEffect(d.ID, lvl), fg(th.Fg)
		}
		b = append(b, wrapStyled(st, fmt.Sprintf("%s nv %d: %s", d.Name, lvl, txt), lw)...)
	}
	return b
}

// techEffect es lo que da la investigación id con el nivel lvl, en total.
func techEffect(id string, lvl int) string {
	switch id {
	case "grid_tech":
		return fmt.Sprintf("+%d %% de Red generada", 5*lvl)
	case "computing":
		return fmt.Sprintf("−%d %% de tiempo de I+D", 10*lvl)
	case "chem_drive", "ion_drive":
		return fmt.Sprintf("+%d %% de velocidad para %s", 10*lvl, driveShips(id))
	case "licenses":
		return fmt.Sprintf("+%d filiales", lvl)
	case "counterintel":
		return fmt.Sprintf("+%d de detalle en informes; espías enemigos con ×2 de riesgo por nivel de ventaja", lvl)
	case "weapons_tech":
		return fmt.Sprintf("+%d %% de ataque en combate", 10*lvl)
	case "shield_tech":
		return fmt.Sprintf("+%d %% de escudo en combate", 10*lvl)
	case "armor_tech":
		return fmt.Sprintf("+%d %% de casco en combate", 10*lvl)
	}
	return ""
}

// driveShips son los nombres de las naves que usan la propulsión id.
func driveShips(id string) string {
	var names []string
	for _, s := range engine.Data.Ships {
		if s.Drive == id {
			names = append(names, s.Name)
		}
	}
	return strings.Join(names, ", ")
}

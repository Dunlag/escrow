package tui

import (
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
	items:  engine.Data.Research,
	level:  func(m *Model, id string) int { return m.U.Player(PlayerID).Research[id] },
	job:    func(m *Model) *engine.Job { return m.U.Player(PlayerID).Lab },
	build:  engine.CmdResearch,
	cancel: engine.CmdCancelResearch,
	verb:   "investigar",
	scene:  researchScene,
}

// researchScene es el artefacto 3D de un id. Gira más rápido si es el que está en
// el laboratorio.
func researchScene(m *Model, id string, level int) art.Scene {
	j := m.U.Player(PlayerID).Lab
	return art.Research(id, level, j != nil && j.Item == id)
}

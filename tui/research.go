package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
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
}

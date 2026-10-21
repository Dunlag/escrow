package tui

import tea "charm.land/bubbletea/v2"

// TODO(W2): I+D.
type researchScreen struct{}

func (*researchScreen) title() string                        { return "I+D" }
func (*researchScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*researchScreen) view(m *Model, w, h int) string       { return "" }

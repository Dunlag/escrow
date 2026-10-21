package tui

import tea "charm.land/bubbletea/v2"

// TODO(W1): GALAXIA.
type galaxyScreen struct{}

func (*galaxyScreen) title() string                        { return "GALAXIA" }
func (*galaxyScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*galaxyScreen) view(m *Model, w, h int) string       { return "" }

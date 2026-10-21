package tui

import tea "charm.land/bubbletea/v2"

// TODO(W2): FLOTA.
type fleetScreen struct{}

func (*fleetScreen) title() string                        { return "FLOTA" }
func (*fleetScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*fleetScreen) view(m *Model, w, h int) string       { return "" }

package tui

import tea "charm.land/bubbletea/v2"

// TODO(W3): Ajustes.
type settingsScreen struct{}

func (*settingsScreen) title() string                        { return "AJUSTES" }
func (*settingsScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*settingsScreen) view(m *Model, w, h int) string       { return "" }

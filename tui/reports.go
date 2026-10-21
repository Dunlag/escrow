package tui

import tea "charm.land/bubbletea/v2"

// TODO(W4): INFORMES.
type reportsScreen struct{}

func (*reportsScreen) title() string                        { return "INFORMES" }
func (*reportsScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*reportsScreen) view(m *Model, w, h int) string       { return "" }

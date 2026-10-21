package tui

import tea "charm.land/bubbletea/v2"

// TODO(W3): Resumen.
type overviewScreen struct{}

func (*overviewScreen) title() string                        { return "RESUMEN" }
func (*overviewScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*overviewScreen) view(m *Model, w, h int) string       { return m.Planet().Name }

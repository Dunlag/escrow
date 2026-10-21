package tui

import tea "charm.land/bubbletea/v2"

// TODO(W2): Activos.
type assetsScreen struct{}

func (*assetsScreen) title() string                        { return "ACTIVOS" }
func (*assetsScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*assetsScreen) view(m *Model, w, h int) string       { return "" }

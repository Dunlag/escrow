package tui

import tea "charm.land/bubbletea/v2"

// Stubs de pantallas. Cada worker mueve la suya a su propio archivo
// (overview.go, assets.go, research.go, settings.go) y la borra de aquí.

// TODO(W3): Resumen.
type overviewScreen struct{}

func (*overviewScreen) title() string                        { return "RESUMEN" }
func (*overviewScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*overviewScreen) view(m *Model, w, h int) string       { return m.Planet().Name }

// TODO(W2): Activos.
type assetsScreen struct{}

func (*assetsScreen) title() string                        { return "ACTIVOS" }
func (*assetsScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*assetsScreen) view(m *Model, w, h int) string       { return "" }

// TODO(W2): I+D.
type researchScreen struct{}

func (*researchScreen) title() string                        { return "I+D" }
func (*researchScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*researchScreen) view(m *Model, w, h int) string       { return "" }

// TODO(W3): Ajustes.
type settingsScreen struct{}

func (*settingsScreen) title() string                        { return "AJUSTES" }
func (*settingsScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }
func (*settingsScreen) view(m *Model, w, h int) string       { return "" }

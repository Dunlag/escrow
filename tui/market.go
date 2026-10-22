package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// marketForm es el mercado de Kiru Logistics: "doy X de A → recibo Y de B" con
// los precios de engine.Market. Envía engine.CmdTrade. Esc lo cierra.
type marketForm struct {
	open bool
}

func (f *marketForm) update(m *Model, msg tea.Msg) tea.Cmd {
	// TODO(M5 W2)
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		f.open = false
	}
	return nil
}

func (f *marketForm) view(m *Model, w, h int) string {
	// TODO(M5 W2)
	return strings.Join(fit([]string{"MERCADO"}, w, h), "\n")
}

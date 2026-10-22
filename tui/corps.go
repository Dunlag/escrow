package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// corpsScreen es CORPORACIONES: el ranking de franquicias, la ficha de cada
// corporación rival (perfil, relación, logo 3D) y el mercado de Kiru.
type corpsScreen struct {
	sel    int        // fila seleccionada del ranking
	market marketForm // formulario del mercado (tecla c con Kiru seleccionada)
}

func (s *corpsScreen) title() string { return "CORPORACIONES" }

// capturing: mientras el mercado está abierto quiere todas las teclas.
func (s *corpsScreen) capturing(m *Model) bool { return s.market.open }

func (s *corpsScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	if s.market.open {
		return s.market.update(m, msg)
	}
	// TODO(M5 W1): navegación del ranking; "c" con Kiru seleccionada abre el mercado.
	return nil
}

func (s *corpsScreen) view(m *Model, w, h int) string {
	if s.market.open {
		return s.market.view(m, w, h)
	}
	// TODO(M5 W1): ranking + ficha + visor con art.CorpLogo.
	return strings.Join(fit([]string{"CORPORACIONES"}, w, h), "\n")
}

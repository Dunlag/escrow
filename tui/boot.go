package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
)

// TODO(W1): secuencia de arranque animada + menú Nueva partida / Continuar.
// Este stub entra directo al juego con cualquier tecla.

type bootState struct{}

func (m *Model) updateBoot(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(tea.KeyPressMsg); ok {
		if m.U != nil {
			m.startGame(m.U)
		} else {
			m.startGame(m.newUniverse())
		}
	}
	return nil
}

func (m *Model) viewBoot() string {
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center,
		fg(m.th().Accent).Bold(true).Render("ESCROW")+"\n"+fg(m.th().Dim).Render("pulse una tecla"))
}

// newUniverse crea una partida nueva con la velocidad de las opciones.
func (m *Model) newUniverse() *engine.Universe {
	speed := m.opts.Speed
	if speed <= 0 {
		speed = 1
	}
	now := m.now()
	u := engine.NewUniverse(now.UnixNano(), speed, now)
	u.AddPlayer(PlayerID, "Franquicia")
	return u
}

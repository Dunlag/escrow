package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// BenchmarkFrame mide un fotograma completo (HUD + visor 3D) a 160×45 en cada
// pantalla. Presupuesto: ≤ 8 ms en la peor, para ir a 60 fps con margen.
func BenchmarkFrame(b *testing.B) {
	m, _ := game(&testing.T{})
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	for i, sc := range m.screens {
		m.cur = i
		b.Run(sc.title(), func(b *testing.B) {
			for range b.N {
				m.ticks++
				m.frame++
				m.animT += 1.0 / 30
				_ = m.View().Content
			}
		})
	}
}

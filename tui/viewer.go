package tui

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/tui/art"
)

// Duración de la transición entre modelos (colapso del viejo + expansión del nuevo).
const swapFrames = 16

// viewer es un visor 3D de una pantalla. Guarda el último dibujo y solo redibuja
// cada 2 fotogramas (15 fps): los modelos giran despacio y así cuesta la mitad.
// ponytail: ~4-6 ms por dibujo en un visor de 74×38 (≈30 % de un núcleo a 15 fps);
// si molesta, reutilizar la pasada 1 entre fotogramas o bajar a 10 fps.
// Cuando cambia de modelo, el viejo se colapsa en una línea y el nuevo se despliega
// (como el final del vídeo de referencia).
type viewer struct {
	key, scene string
	frame      int
	out        string

	last, prev          []art.Cell // último dibujo; el del modelo anterior, para colapsarlo
	curLabel, prevLabel string
	swapAt              int // fotograma en que empezó la transición
}

// view dibuja la escena s en un visor de w×h con la etiqueta label (tipo prompt).
func (v *viewer) view(m *Model, s art.Scene, w, h int, label string) string {
	key := fmt.Sprintf("%s|%s|%d|%d|%d|%t", s.Name, label, w, h, m.Cfg.Palette, m.Cfg.Calm)
	fresh := m.frame-v.frame < 2 && m.frame >= v.frame
	if v.out != "" && key == v.key && fresh && !v.swapping(m) {
		return v.out
	}
	iw, ih := w-2, h-2
	if v.scene != "" && s.Name != v.scene && !m.Cfg.Calm && len(v.last) == iw*ih {
		v.prev, v.prevLabel, v.swapAt = v.last, v.curLabel, m.frame
	}
	cells := art.Render(s, m.animT, iw, ih)
	v.last = cells
	shown, shownLabel := cells, label
	if v.swapping(m) {
		half := swapFrames / 2
		if k := m.frame - v.swapAt; k < half {
			shown, shownLabel = art.Collapse(v.prev, iw, ih, float64(k)/float64(half), v.prevLabel), v.prevLabel
		} else {
			shown = art.Collapse(cells, iw, ih, 1-float64(k-half)/float64(half), label)
		}
	} else {
		v.prev = nil
	}
	pal := m.palette()
	v.out = art.Viewer(art.Paint(shown, iw, ih, pal, m.Cfg.Calm), w, h, shownLabel, pal)
	v.key, v.scene, v.frame = key, s.Name, m.frame
	v.curLabel = label
	return v.out
}

func (v *viewer) swapping(m *Model) bool {
	return v.prev != nil && m.frame-v.swapAt < swapFrames
}

// palette traduce el tema activo a la paleta del arte.
func (m *Model) palette() art.Palette {
	th := m.th()
	return art.Palette{Dim: th.Dim, Fg: th.Fg, Hi: th.Accent2, Accent: th.Bad}
}

// withViewer coloca body (datos) a la izquierda y el visor a la derecha si el panel
// es ancho; si no, devuelve body tal cual. body se ajusta a su columna exacta.
func withViewer(m *Model, v *viewer, body string, s art.Scene, label string, w, h int) string {
	lw, vw := splitViewer(w)
	if vw == 0 {
		return body
	}
	left := lipgloss.NewStyle().Width(lw).Height(h).MaxWidth(lw).MaxHeight(h).Render(body)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", v.view(m, s, vw, h, label))
}

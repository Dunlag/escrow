package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/tui/art"
)

// Duración de la transición entre modelos (colapso del viejo + expansión del nuevo).
const swapFrames = 16

// viewer es un visor 3D de una pantalla. Redibuja una vez por tick (a gameFPS) y
// guarda el dibujo para las demás llamadas a View de ese tick.
// ponytail: ~4-6 ms por dibujo en un visor de 74×38; si el consumo molesta,
// redibujar un tick sí y otro no o reutilizar la pasada 1 entre fotogramas.
// Cuando cambia de modelo, el viejo se colapsa en una línea y el nuevo se despliega
// (como el final del vídeo de referencia).
type viewer struct {
	key, scene  string
	frame, tick int
	out         string

	last, prev          []art.Cell // último dibujo; el del modelo anterior, para colapsarlo
	curLabel, prevLabel string
	swapAt              int // fotograma en que empezó la transición
}

// view dibuja la escena s en un visor de w×h con la etiqueta label (tipo prompt).
func (v *viewer) view(m *Model, s art.Scene, w, h int, label string) string {
	key := fmt.Sprintf("%s|%s|%d|%d|%d|%t", s.Name, label, w, h, m.Cfg.Palette, m.Cfg.Calm)
	// Un dibujo por tick: View se llama también tras cada tecla, y entonces se
	// reutiliza el del tick en curso.
	fresh := v.tick == m.ticks && v.frame == m.frame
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
	v.key, v.scene, v.frame, v.tick = key, s.Name, m.frame, m.ticks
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
	return joinCols(body, lw, v.view(m, s, vw, h, label), h)
}

// withViewerPanel es withViewer con un panel de datos (below) bajo el visor: el
// visor se queda en proporción (vw/2 filas, un modelo cuadrado en braille) y below
// ocupa el resto de la columna. Si no caben al menos 4 filas de panel, el visor
// ocupa toda la altura y below no se muestra; sin visor (panel estrecho) tampoco:
// lo imprescindible tiene que ir en body.
func withViewerPanel(m *Model, v *viewer, body string, s art.Scene, label string, below []string, w, h int) string {
	lw, vw := splitViewer(w)
	if vw == 0 {
		return body
	}
	vh := min(h, vw/2)
	if h-vh < 4 || len(below) == 0 {
		vh = h
	}
	right := v.view(m, s, vw, vh, label)
	if vh < h {
		right += "\n" + strings.Join(fit(below, vw, h-vh), "\n")
	}
	return joinCols(body, lw, right, h)
}

// joinCols pone left (recortado o rellenado a lw celdas) y right uno al lado del
// otro, línea a línea, en h líneas. Mide cada línea una vez (lipgloss.JoinHorizontal
// las medía varias, y con el arte 3D eso era una parte grande del fotograma).
func joinCols(left string, lw int, right string, h int) string {
	ls, rs := strings.SplitN(left, "\n", h+1), strings.SplitN(right, "\n", h+1)
	var b strings.Builder
	for y := range h {
		l, r := "", ""
		if y < len(ls) {
			l = ls[y]
		}
		if y < len(rs) {
			r = rs[y]
		}
		wd := ansi.StringWidthWc(l)
		if wd > lw {
			l, wd = ansi.TruncateWc(l, lw, ""), lw
		}
		if y > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l + strings.Repeat(" ", lw-wd+1) + r)
	}
	return b.String()
}

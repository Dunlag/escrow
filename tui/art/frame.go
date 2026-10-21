package art

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Viewer enmarca body (exactamente (w-2)×(h-2) celdas, como sale de Paint) con el
// marco del vídeo de referencia: bordes punteados, columnas ‹ › y una etiqueta
// tipo prompt en el borde inferior. Devuelve exactamente w×h celdas.
func Viewer(body string, w, h int, label string, pal Palette) string {
	if w < 3 || h < 3 {
		return ""
	}
	dim, hi := lipgloss.NewStyle().Foreground(pal.Dim), lipgloss.NewStyle().Foreground(pal.Fg)
	dashes := func(n int) string { return strings.Repeat("- ", n/2+1)[:n] }

	lines := make([]string, 0, h)
	lines = append(lines, dim.Render("‹"+dashes(w-2)+"›"))
	rows := strings.Split(body, "\n")
	for y := range h - 2 {
		row := ""
		if y < len(rows) {
			row = rows[y]
		}
		row += strings.Repeat(" ", max(w-2-ansi.StringWidthWc(row), 0)) // Paint ya da w-2; esto cubre filas cortas
		lines = append(lines, dim.Render("‹")+row+dim.Render("›"))
	}
	// Etiqueta: "‹- run.algo() - - - -›", recortada si no cabe.
	if lw := lipgloss.Width(label); label != "" && lw+4 <= w-2 {
		rest := w - 2 - lw - 3
		lines = append(lines, dim.Render("‹- ")+hi.Render(label)+dim.Render(" "+dashes(rest)+"›"))
	} else {
		lines = append(lines, dim.Render("‹"+dashes(w-2)+"›"))
	}
	return strings.Join(lines, "\n")
}

// Collapse aplasta la escena hacia su línea central (p de 0 a 1), como el final del
// vídeo de referencia. Con p = 1 queda una sola línea punteada con prompt escrito
// encima. Sirve de transición entre modelos y al final del arranque.
func Collapse(cells []Cell, w, h int, p float64, prompt string) []Cell {
	out := make([]Cell, len(cells))
	mid := h / 2
	if p >= 1 {
		for x := range w {
			out[mid*w+x] = Cell{R: '·', Lum: 0.3}
		}
		for i, r := range []rune(prompt) {
			if x := 2 + i; x < w {
				out[mid*w+x] = Cell{R: r, Lum: 1}
			}
		}
		return out
	}
	scale := 1 - p
	for y := range h {
		src := float64(mid) + float64(y-mid)/scale
		sy := int(src + 0.5)
		if src < 0 || sy >= h {
			continue
		}
		copy(out[y*w:(y+1)*w], cells[sy*w:(sy+1)*w])
	}
	return out
}

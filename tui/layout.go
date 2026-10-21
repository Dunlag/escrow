package tui

// MinW y MinH son el tamaño mínimo de terminal para el HUD.
const (
	MinW  = 80
	MinH  = 24
	menuW = 14
)

// rect es una zona de la pantalla en celdas.
type rect struct{ x, y, w, h int }

// layout reparte la pantalla en las 3 zonas del HUD. Es una función pura: la usan
// tanto View (para dibujar) como Update (para saber dónde cae un clic), así que
// ambos coinciden siempre.
func layout(w, h int) (top, menu, panel, tick rect) {
	top = rect{0, 0, w, 3}
	menu = rect{0, 3, menuW, h - 6}
	panel = rect{menuW, 3, w - menuW, h - 6}
	tick = rect{0, h - 3, w, 3}
	return
}

// inner es la zona útil dentro del borde de 1 celda.
func (r rect) inner() rect { return rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2} }

func (r rect) has(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

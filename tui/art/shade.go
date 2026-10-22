package art

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Sombreado híbrido: en sombra, braille tramado (densidad de puntos = luz); con
// luz, una rampa de glifos de una celda, de menos a más denso.
const darkCut = 0.34

// ramp va de menos a más luz. Arriba hay glifos huecos (○ ◎ @) y no bloques
// macizos: con luz uniforme, una cara plana se vería como una mancha.
var ramp = []rune("∙+×*✱@○◎")

// grain es cuánto varía la luz de cada celda (fijo por posición) para que las
// caras planas mezclen glifos vecinos, como en el vídeo de referencia (@ ✱ ⬡).
const grain = 0.38

// orden de encendido de los 8 puntos braille (tramado ordenado: se reparten en
// vez de llenarse por filas).
var ditherOrder = [8]int{0x01, 0x80, 0x10, 0x04, 0x08, 0x40, 0x02, 0x20}

// shade elige el glifo de una celda llena con luz lum.
func shade(lum float64, x, y, frame int, accents float64) Cell {
	if lum < darkCut {
		n := 1 + int(lum/darkCut*7) // 1..8 puntos: incluso la sombra se ve
		var mask int
		off := (x*3 + y*5) & 7 // cada celda empieza en un punto distinto: evita un patrón plano
		for i := range n {
			mask |= ditherOrder[(i+off)&7]
		}
		return Cell{R: rune(0x2800 + mask), Lum: lum}
	}
	k := (lum - darkCut) / (1 - darkCut)
	k += (float64(hash3(x, y, 7)%1000)/1000 - 0.5) * grain // textura fija por celda
	c := Cell{R: ramp[min(max(int(k*float64(len(ramp))), 0), len(ramp)-1)], Lum: lum}
	c.Accent = accents > 0 && float64(hash3(x, y, frame)%1000) < accents*1000
	return c
}

// hash3 mezcla tres enteros (splitmix64): determinista y sin estado.
func hash3(a, b, c int) uint64 {
	h := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9 ^ uint64(c)*0x94d049bb133111eb
	h ^= h >> 31
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 29
	return h
}

// Palette son los colores con los que se pinta (vienen del tema de la TUI).
type Palette struct {
	Dim, Fg, Hi, Accent color.Color
}

const levels = 6 // tonos entre Dim y Hi

// Paint convierte las celdas en texto con color: w columnas exactas por fila.
// Agrupa celdas contiguas del mismo tono y escribe el color en ANSI directo:
// lipgloss.Render por tramo costaba la mitad del fotograma. Bubble Tea adapta
// luego el color verdadero al perfil del terminal.
func Paint(cells []Cell, w, h int, pal Palette, calm bool) string {
	var sgr [levels + 1]string // el último, acento
	for i := range levels {
		t := float64(i) / (levels - 1)
		c := mix(pal.Dim, pal.Fg, min(t*2, 1))
		if t > 0.5 {
			c = mix(pal.Fg, pal.Hi, (t-0.5)*2)
		}
		sgr[i] = fgSGR(c, false)
	}
	sgr[levels] = fgSGR(pal.Accent, true)

	var b strings.Builder
	b.Grow(w * h * 4)
	for y := range h {
		if y > 0 {
			b.WriteByte('\n')
		}
		cur := -1
		for x := range w {
			c := cells[y*w+x]
			st, r := -1, ' '
			if c.R != 0 {
				r = c.R
				st = min(int(c.Lum*levels), levels-1)
				if c.Accent && !calm {
					st = levels
				}
			}
			if st != cur {
				if cur >= 0 {
					b.WriteString(sgrReset)
				}
				if st >= 0 {
					b.WriteString(sgr[st])
				}
				cur = st
			}
			b.WriteRune(r)
		}
		if cur >= 0 {
			b.WriteString(sgrReset)
		}
	}
	return b.String()
}

const sgrReset = "\x1b[m"

// fgSGR es la secuencia ANSI de color de texto (24 bits) de c, en negrita si bold.
func fgSGR(c color.Color, bold bool) string {
	r, g, bl, _ := c.RGBA()
	b := ""
	if bold {
		b = "1;"
	}
	return fmt.Sprintf("\x1b[%s38;2;%d;%d;%dm", b, r>>8, g>>8, bl>>8)
}

// mix interpola dos colores (t de 0 a 1).
func mix(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(x, y uint32) uint8 { return uint8((float64(x) + (float64(y)-float64(x))*t) / 257) }
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", l(ar, br), l(ag, bg), l(ab, bb)))
}

// Package fx contiene las animaciones de ESCROW. Todas son funciones puras de
// (frame, semilla, ...) → string: sin estado global, sin reloj y sin aleatoriedad
// global. Así son deterministas y se pueden testear. Devuelven texto plano; el
// color lo pone quien las llama.
package fx

import (
	"strings"

	"github.com/charmbracelet/harmonica"
)

// FPS es la cadencia de referencia de las animaciones.
const FPS = 30

var eighths = []rune(" ▏▎▍▌▋▊▉")

// Bar dibuja una barra de progreso de w celdas para p∈[0,1], con resolución de
// 1/8 de celda para que avance de forma fluida.
func Bar(p float64, w int) string {
	if w <= 0 {
		return ""
	}
	p = min(max(p, 0), 1)
	n := int(p * float64(w*8))
	full, part := n/8, n%8
	var b strings.Builder
	b.WriteString(strings.Repeat("█", full))
	if full < w {
		b.WriteRune(eighths[part])
		b.WriteString(strings.Repeat("░", w-full-1))
	}
	return b.String()
}

// TODO(W4): implementar Typewriter, Glitch, Roller y Starfield respetando estas
// firmas. Las versiones actuales son provisionales y no animan.

// Typewriter devuelve la parte de s visible tras frame fotogramas, escribiendo
// cps caracteres por segundo (a FPS). Cuenta runas, no bytes.
func Typewriter(s string, frame, cps int) string { return s }

// Glitch corrompe s con intensidad∈[0,1]: sustituye runas por glifos de ruido.
// Con intensidad 0 devuelve s intacto; misma semilla, mismo resultado. Conserva
// la anchura (cada runa se cambia por otra de una celda) y los saltos de línea.
func Glitch(s string, intensity float64, seed int64) string { return s }

// Roller anima un número hacia su objetivo con un muelle (contadores que "ruedan").
type Roller struct {
	Pos, vel float64
	spring   harmonica.Spring
}

// Step avanza un fotograma hacia target y devuelve el valor a mostrar.
func (r *Roller) Step(target float64) float64 { r.Pos = target; return r.Pos }

// Starfield dibuja un campo de estrellas de w×h que se desplaza con frame.
// Devuelve h líneas de exactamente w runas, unidas con "\n".
func Starfield(w, h, frame int, seed int64) string {
	line := strings.Repeat(" ", max(w, 0))
	return strings.TrimSuffix(strings.Repeat(line+"\n", max(h, 0)), "\n")
}

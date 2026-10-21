// Package fx contiene las animaciones de ESCROW. Todas son funciones puras de
// (frame, semilla, ...) → string: sin estado global, sin reloj y sin aleatoriedad
// global. Así son deterministas y se pueden testear. Devuelven texto plano; el
// color lo pone quien las llama.
package fx

import (
	"math"
	"math/rand/v2"
	"strings"
	"unicode"
	"unicode/utf8"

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

// Typewriter devuelve la parte de s visible tras frame fotogramas, escribiendo
// cps caracteres por segundo (a FPS). Cuenta runas, no bytes.
func Typewriter(s string, frame, cps int) string {
	n := frame * cps / FPS
	if n <= 0 {
		return ""
	}
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}

// noise son los glifos de una celda con los que se corrompe el texto.
var noise = []rune("▓▒░█▚▞#%&@$*+=<>/\\|")

// Glitch corrompe s con intensidad∈[0,1]: sustituye runas por glifos de ruido.
// Con intensidad 0 devuelve s intacto; misma semilla, mismo resultado. Conserva
// la anchura (cada runa se cambia por otra de una celda) y los saltos de línea.
func Glitch(s string, intensity float64, seed int64) string {
	if intensity <= 0 {
		return s
	}
	rng := rand.New(rand.NewPCG(uint64(seed), 0))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !unicode.IsSpace(r) && rng.Float64() < intensity {
			r = noise[rng.IntN(len(noise))]
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Roller anima un número hacia su objetivo con un muelle (contadores que "ruedan").
type Roller struct {
	Pos, vel float64
	spring   harmonica.Spring
}

// Step avanza un fotograma hacia target y devuelve el valor a mostrar.
func (r *Roller) Step(target float64) float64 {
	if r.spring == (harmonica.Spring{}) {
		r.spring = harmonica.NewSpring(harmonica.FPS(FPS), 6.0, 1.0)
	}
	if math.Abs(target-r.Pos) < 0.5 {
		r.Pos, r.vel = target, 0
		return r.Pos
	}
	r.Pos, r.vel = r.spring.Update(r.Pos, r.vel, target)
	return r.Pos
}

// layer es una capa de parallax: cuántos fotogramas tarda en desplazarse una
// celda, qué fracción de celdas tiene estrella y con qué glifos.
type layer struct {
	every   int
	density float64
	glyphs  []rune
}

// starLayers va de lejos a cerca. La más cercana tapa a las demás.
var starLayers = [...]layer{
	{every: 8, density: 0.020, glyphs: []rune("·")},
	{every: 4, density: 0.012, glyphs: []rune("∙+")},
	{every: 2, density: 0.008, glyphs: []rune("*")},
}

// Starfield dibuja un campo de estrellas de w×h que se desplaza con frame.
// Devuelve h líneas de exactamente w runas, unidas con "\n".
func Starfield(w, h, frame int, seed int64) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	// Desplazamiento de cada capa, calculado una vez por fotograma y no por celda.
	var off [len(starLayers)]int
	for i := range starLayers {
		off[i] = mod(frame/starLayers[i].every, w)
	}
	buf := make([]byte, 0, h*(w*3+1))
	for y := range h {
		if y > 0 {
			buf = append(buf, '\n')
		}
		for x := range w {
			buf = utf8.AppendRune(buf, starAt(x, y, w, &off, uint64(seed)))
		}
	}
	return string(buf)
}

// starAt devuelve la celda (x, y) de un campo de anchura w, dados los
// desplazamientos de cada capa. El campo da la vuelta cada w celdas: lo que sale
// por la izquierda vuelve por la derecha.
func starAt(x, y, w int, off *[len(starLayers)]int, seed uint64) rune {
	for i := len(starLayers) - 1; i >= 0; i-- {
		c := x + off[i]
		if c >= w {
			c -= w
		}
		hv := hash(seed, i, y, c)
		l := &starLayers[i]
		if float64(hv>>11)/(1<<53) < l.density {
			return l.glyphs[hv%uint64(len(l.glyphs))]
		}
	}
	return ' '
}

// hash mezcla (semilla, capa, fila, columna) con splitmix64: misma entrada, misma
// estrella, sin estado.
func hash(seed uint64, layer, y, x int) uint64 {
	h := seed ^ uint64(layer)<<56 ^ uint64(y)<<28 ^ uint64(x)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

// mod es el módulo con resultado en [0, n), también para negativos.
func mod(a, n int) int { return (a%n + n) % n }

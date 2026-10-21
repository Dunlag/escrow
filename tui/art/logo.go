package art

import "math"

// LogoGlyphs son las letras del logo: 5 filas de 5 celdas, █ = píxel encendido.
var LogoGlyphs = map[rune][5]string{
	'E': {"█████", "█    ", "████ ", "█    ", "█████"},
	'S': {" ████", "█    ", " ███ ", "    █", "████ "},
	'C': {" ████", "█    ", "█    ", "█    ", " ████"},
	'R': {"████ ", "█   █", "████ ", "█  █ ", "█   █"},
	'O': {" ███ ", "█   █", "█   █", "█   █", " ███ "},
	'W': {"█   █", "█   █", "█ █ █", "██ ██", "█   █"},
}

const (
	logoText    = "ESCROW"
	logoDepth   = 0.6  // profundidad de cada píxel (en píxeles)
	logoGap     = 0.06 // hueco entre píxeles contiguos, para que se lean como rejilla
	logoStretch = 1.8  // alto de cada píxel: letras altas para que tengan interior, no solo contorno
	logoLetter  = 5.3  // radio de la esfera que envuelve una letra (√(2,5² + (2,5·1,8)² + 0,3²) + margen)
	logoRadius  = 18.2 // radio de la esfera que envuelve la palabra entera
	logoTilt    = 0.2  // inclinación fija sobre X: leve, para que no se deforme al girar
)

// Logo es ESCROW extruida en 3D. Cada píxel encendido es una caja de profundidad
// 0,6 y los píxeles contiguos de una fila se funden en una sola caja. Gira sobre Y
// oscilando ±0,5 rad (no da la vuelta, para que se pueda leer).
func Logo() Scene {
	word := logoSDF()
	return Scene{
		Name:   "logo",
		Radius: logoRadius,
		// Ancha: la palabra llena el visor a lo ancho y la altura va sobrada.
		Fit: struct{ X, Y float64 }{X: logoRadius, Y: 3 * logoStretch},
		Build: func(t float64) SDF {
			return RotateX(RotateY(word, 0.5*math.Sin(0.8*t)), logoTilt)
		},
	}
}

// logoSDF une las letras de ESCROW, centradas en el origen. Cada letra va envuelta
// con Bounded: lejos de ella no se evalúan sus cajas. La palabra entera va dentro de
// una caja fina: fuera de ella, los rayos dan pasos grandes en vez de rozar las letras.
func logoSDF() SDF {
	runes := []rune(logoText)
	parts := make([]SDF, len(runes))
	for i, r := range runes {
		x := (float64(i) - float64(len(runes)-1)/2) * 6 // 5 columnas + 1 de hueco
		parts[i] = Translate(Bounded(logoLetterSDF(LogoGlyphs[r]), logoLetter), V(x, 0, 0))
	}
	word := Union(parts...)
	box := Box(V(17.55, 2.55*logoStretch, 0.35)) // la palabra cabe en ±17,5 × ±2,5·estirado × ±0,3
	return func(p Vec3) float64 {
		if d := box(p); d > 0.5 {
			return d
		}
		return word(p)
	}
}

// logoLetterSDF es una letra centrada en el origen. Cada tramo de píxeles encendidos
// de una fila es una caja larga (run-length): una letra son unas 6 cajas, no 25.
func logoLetterSDF(rows [5]string) SDF {
	var boxes []SDF
	for row, line := range rows {
		cells := []rune(line)
		for c := 0; c < len(cells); c++ {
			if cells[c] != '█' {
				continue
			}
			end := c
			for end+1 < len(cells) && cells[end+1] == '█' {
				end++
			}
			n := float64(end - c + 1)
			center := V(float64(c+end)/2-2, (2-float64(row))*logoStretch, 0) // columna y fila 0..4, centro en 2
			boxes = append(boxes, Translate(Box(V(n/2-logoGap, 0.5*logoStretch-logoGap, logoDepth/2)), center))
			c = end
		}
	}
	return Union(boxes...)
}

package art

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// Scene es un modelo listo para dibujar.
type Scene struct {
	Name    string
	Build   func(t float64) SDF // el modelo en el instante t (segundos de animación)
	Radius  float64             // radio de una esfera centrada en el origen que lo contiene entero
	Accents float64             // fracción de celdas iluminadas que parpadean en rojo (0..1)
	// Fit son el semiancho y el semialto (en unidades del modelo) que deben caber en
	// el visor. A cero, se usa Radius en los dos: un modelo cuadrado. Un modelo ancho
	// (un logo) lo pone para llenar el visor a lo ancho.
	Fit struct{ X, Y float64 }
}

// Cell es una celda dibujada. R == 0 significa vacía.
type Cell struct {
	R      rune
	Lum    float64 // luz de 0 a 1
	Accent bool
}

// Cada celda son 2×4 subpíxeles (la rejilla de un carácter braille). Con celdas
// de proporción 1:2 los subpíxeles salen casi cuadrados.
const subW, subH = 2, 4

// Render dibuja la escena en w×h celdas.
//
// Para no lanzar 8 rayos por celda, va en dos pasadas: un rayo por celda y, solo
// en el borde de la silueta (celdas cuya vecina no coincide), los 8 subpíxeles
// para dibujar el contorno exacto en braille. El interior se sombrea por luz.
func Render(s Scene, t float64, w, h int) []Cell {
	cells := make([]Cell, max(w*h, 0))
	if w <= 0 || h <= 0 {
		return cells
	}
	f := s.Build(t)
	cam := newCamera(s, w, h)

	hit := make([]bool, w*h)
	pts := make([]Vec3, w*h)
	rows(h, func(y int) {
		for x := range w {
			i := y*w + x
			pts[i], hit[i] = cam.march(f, float64(x*subW)+1, float64(y*subH)+2)
		}
	})
	frame := int(t * 3) // los acentos cambian 3 veces por segundo
	rows(h, func(y int) {
		for x := range w {
			i := y*w + x
			if !edge(hit, x, y, w, h) {
				if hit[i] {
					cells[i] = shade(cam.light(f, pts[i]), x, y, frame, s.Accents)
				}
				continue
			}
			var mask int
			var rep Vec3
			for sy := range subH {
				for sx := range subW {
					if p, ok := cam.march(f, float64(x*subW+sx)+0.5, float64(y*subH+sy)+0.5); ok {
						mask |= brailleBit[sy][sx]
						rep = p
					}
				}
			}
			switch {
			case mask == 0xFF: // borde por fuera, pero esta celda está llena: se sombrea como interior
				cells[i] = shade(cam.light(f, rep), x, y, frame, s.Accents)
			case mask != 0:
				cells[i] = Cell{R: rune(0x2800 + mask), Lum: cam.light(f, rep)}
			}
		}
	})
	return cells
}

// rows reparte las filas entre los núcleos. Cada goroutine coge la siguiente fila
// libre (las del borde de la silueta cuestan mucho más que las vacías: un reparto
// fijo dejaba núcleos ociosos). Cada fila escribe solo sus celdas, así que el
// resultado es idéntico al secuencial. Por eso una SDF nunca debe modificar
// estado: la evalúan varias goroutines a la vez.
func rows(h int, fn func(y int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), h) {
		wg.Go(func() {
			for y := int(next.Add(1) - 1); y < h; y = int(next.Add(1) - 1) {
				fn(y)
			}
		})
	}
	wg.Wait()
}

// edge dice si la celda está en el borde de la silueta (alguna vecina difiere).
func edge(hit []bool, x, y, w, h int) bool {
	c := hit[y*w+x]
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := x+dx, y+dy
			n := nx >= 0 && ny >= 0 && nx < w && ny < h && hit[ny*w+nx]
			if n != c {
				return true
			}
		}
	}
	return false
}

// brailleBit[fila][columna] es el bit de cada punto en U+2800..U+28FF.
var brailleBit = [subH][subW]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// camera es una cámara en perspectiva en (0,0,-dist) mirando al origen, encuadrada
// para que la esfera envolvente quepa en el visor.
type camera struct {
	eye       Vec3
	r, unit   float64 // radio envolvente y tamaño de un subpíxel en el plano z=0
	cx, cy    float64 // centro de la imagen en subpíxeles
	eps, nEps float64 // fin del rayo (≈ un tercio de subpíxel) y paso de la normal
	sun       Vec3
}

func newCamera(s Scene, w, h int) camera {
	r := s.Radius
	fx, fy := s.Fit.X, s.Fit.Y
	if fx == 0 && fy == 0 {
		fx, fy = r, r
	}
	W, H := float64(w*subW), float64(h*subH)
	return camera{
		eye: V(0, 0, -3.2*r),
		r:   r,
		// Lo que pide el encuadre más grande, con margen: con fx = fy = r es 2.3·r/min(W, H).
		unit: 2.3 * max(fx/W, fy/H),
		cx:   W / 2, cy: H / 2,
		// Un rayo se da por llegado a un tercio de subpíxel de la superficie: más
		// precisión no se ve y, en piezas finas, multiplica los pasos.
		eps:  0.35 * 2.3 * max(fx/W, fy/H),
		nEps: 2e-3 * r,
		sun:  V(-0.6, 0.7, -0.8).Norm(), // luz desde arriba a la izquierda, por delante
	}
}

// march lanza el rayo del subpíxel (sx, sy). Solo avanza dentro de la esfera
// envolvente: los rayos que no la tocan cuestan un producto escalar.
func (c camera) march(f SDF, sx, sy float64) (Vec3, bool) {
	dir := V((sx-c.cx)*c.unit, -(sy-c.cy)*c.unit, 0).Sub(c.eye).Norm()
	b := c.eye.Dot(dir)
	disc := b*b - (c.eye.Dot(c.eye) - c.r*c.r)
	if disc < 0 {
		return Vec3{}, false
	}
	sq := math.Sqrt(disc)
	t, end := max(-b-sq, 0), -b+sq
	for range 64 {
		p := c.eye.Add(dir.Scale(t))
		d := f(p)
		if d < c.eps {
			return p, true
		}
		t += d * 0.85 // un poco por debajo de 1: las formas con relieve no son distancias exactas
		if t > end {
			break
		}
	}
	return Vec3{}, false
}

// light devuelve la luz (0..1) en p: ambiente + difusa con la normal por tetraedro.
func (c camera) light(f SDF, p Vec3) float64 {
	e := c.nEps
	k := [4]Vec3{V(1, -1, -1), V(-1, -1, 1), V(-1, 1, -1), V(1, 1, 1)}
	var n Vec3
	for _, v := range k {
		n = n.Add(v.Scale(f(p.Add(v.Scale(e)))))
	}
	return min(0.12+0.88*max(n.Norm().Dot(c.sun), 0), 1)
}

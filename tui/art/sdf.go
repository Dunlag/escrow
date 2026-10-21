package art

import "math"

// SDF es una función de distancia con signo: distancia de p a la superficie
// (negativa dentro). Los modelos se construyen combinando primitivas.
type SDF func(p Vec3) float64

// Sphere de radio r centrada en el origen.
func Sphere(r float64) SDF { return func(p Vec3) float64 { return p.Len() - r } }

// Box con semiejes b.
func Box(b Vec3) SDF {
	return func(p Vec3) float64 {
		q := p.Abs().Sub(b)
		return q.Max(0).Len() + min(q.MaxComp(), 0)
	}
}

// RoundBox es una caja con aristas redondeadas de radio r (r se resta de b).
func RoundBox(b Vec3, r float64) SDF {
	box := Box(b.Sub(V(r, r, r)))
	return func(p Vec3) float64 { return box(p) - r }
}

// Torus en el plano XZ: radio mayor R, radio del tubo r.
func Torus(R, r float64) SDF {
	return func(p Vec3) float64 {
		q := hypot(p.X, p.Z) - R
		return hypot(q, p.Y) - r
	}
}

// Cylinder vertical (eje Y) de radio r y semialtura h.
func Cylinder(r, h float64) SDF {
	return func(p Vec3) float64 {
		dx, dy := hypot(p.X, p.Z)-r, math.Abs(p.Y)-h
		return min(max(dx, dy), 0) + hypot(max(dx, 0), max(dy, 0))
	}
}

// Capsule es un segmento a-b engordado con radio r.
func Capsule(a, b Vec3, r float64) SDF {
	ba := b.Sub(a)
	k := 1 / ba.Dot(ba)
	return func(p Vec3) float64 {
		pa := p.Sub(a)
		h := min(max(pa.Dot(ba)*k, 0), 1)
		return pa.Sub(ba.Scale(h)).Len() - r
	}
}

// Union de varias formas.
func Union(s ...SDF) SDF {
	return func(p Vec3) float64 {
		d := math.Inf(1)
		for _, f := range s {
			d = min(d, f(p))
		}
		return d
	}
}

// SmoothUnion funde a y b con un radio de mezcla k (formas orgánicas).
func SmoothUnion(k float64, a, b SDF) SDF {
	return func(p Vec3) float64 {
		da, db := a(p), b(p)
		h := min(max(0.5+0.5*(db-da)/k, 0), 1)
		return db + (da-db)*h - k*h*(1-h)
	}
}

// Subtract quita b de a.
func Subtract(a, b SDF) SDF { return func(p Vec3) float64 { return max(a(p), -b(p)) } }

// Intersect deja lo común a a y b.
func Intersect(a, b SDF) SDF { return func(p Vec3) float64 { return max(a(p), b(p)) } }

// Bounded envuelve una forma centrada en el origen que cabe en una esfera de
// radio r: lejos de ella devuelve la distancia a la esfera (cota inferior segura)
// sin evaluar la forma. Úsalo en piezas pequeñas de modelos con muchas piezas.
func Bounded(s SDF, r float64) SDF {
	return func(p Vec3) float64 {
		if d := p.Len() - r; d > 0.05*r {
			return d
		}
		return s(p)
	}
}

// Clip acota s a la caja |p| ≤ h: lejos de ella (más de 0,05) devuelve la distancia
// por ejes, una cota inferior, sin evaluar s. Cerca de la cara evalúa s: si no, la
// cota tendería a 0 y el rayo daría por buena una superficie que no existe.
func Clip(s SDF, h Vec3) SDF {
	return func(p Vec3) float64 {
		if d := p.Abs().Sub(h).MaxComp(); d > 0.05 {
			return d
		}
		return s(p)
	}
}

// Translate mueve la forma a off.
func Translate(s SDF, off Vec3) SDF { return func(p Vec3) float64 { return s(p.Sub(off)) } }

// RotateX/Y/Z giran la forma ang radianes (se evalúa p girado al revés). El seno
// y el coseno se calculan una vez al construir, no en cada evaluación: una SDF se
// evalúa decenas de miles de veces por fotograma.
func RotateX(s SDF, ang float64) SDF {
	sn, cs := math.Sincos(-ang)
	return func(p Vec3) float64 { return s(Vec3{p.X, cs*p.Y - sn*p.Z, sn*p.Y + cs*p.Z}) }
}

func RotateY(s SDF, ang float64) SDF {
	sn, cs := math.Sincos(-ang)
	return func(p Vec3) float64 { return s(Vec3{cs*p.X + sn*p.Z, p.Y, -sn*p.X + cs*p.Z}) }
}

func RotateZ(s SDF, ang float64) SDF {
	sn, cs := math.Sincos(-ang)
	return func(p Vec3) float64 { return s(Vec3{cs*p.X - sn*p.Y, sn*p.X + cs*p.Y, p.Z}) }
}

// Scale escala la forma de manera uniforme.
func Scale(s SDF, k float64) SDF { return func(p Vec3) float64 { return s(p.Scale(1/k)) * k } }

// Displace deforma la superficie con f (relieve), con |f| ≤ amp. Lejos de la
// superficie no evalúa f (suele ser lo más caro) y devuelve una cota inferior
// segura (d - amp), así el rayo avanza sin pasarse.
func Displace(s SDF, amp float64, f func(Vec3) float64) SDF {
	return func(p Vec3) float64 {
		d := s(p)
		if d > 2*amp {
			return d - amp
		}
		return d + f(p)
	}
}

// Noise3 es un ruido suave y barato en [-1, 1] (sumas de senos), suficiente para
// relieve en una rejilla de caracteres.
func Noise3(p Vec3) float64 {
	return (math.Sin(p.X*1.7+math.Sin(p.Z*2.3)) *
		math.Sin(p.Y*2.1+math.Sin(p.X*1.3)) *
		math.Sin(p.Z*1.9+math.Sin(p.Y*2.7)))
}

// hypot es √(a²+b²) sin las protecciones de desbordamiento de math.Hypot, que
// aquí no hacen falta (coordenadas pequeñas) y lo hacen varias veces más lento.
func hypot(a, b float64) float64 { return math.Sqrt(a*a + b*b) }

// Array repite s en una rejilla de n[0]×n[1]×n[2] copias separadas step, la
// primera en origin, y evalúa solo la copia más cercana: el coste no crece con el
// número de copias. Las copias no deben solaparse (paso ≥ anchura de la pieza).
func Array(s SDF, origin, step Vec3, n [3]int) SDF {
	return func(p Vec3) float64 {
		q := p.Sub(origin)
		return s(q.Sub(V(
			nearestIndex(q.X, step.X, n[0])*step.X,
			nearestIndex(q.Y, step.Y, n[1])*step.Y,
			nearestIndex(q.Z, step.Z, n[2])*step.Z)))
	}
}

// nearestIndex es el índice de la copia más cercana a v con paso st (0 si hay una).
func nearestIndex(v, st float64, n int) float64 {
	if n <= 1 || st == 0 {
		return 0
	}
	return math.Round(min(max(v/st, 0), float64(n-1)))
}

// Radial repite s n veces alrededor del eje Y (la copia k girada k·2π/n desde +X)
// y evalúa solo la más cercana al rayo. Las copias no deben solaparse.
func Radial(s SDF, n int) SDF {
	step := 2 * math.Pi / float64(n)
	sa, ca := make([]float64, n), make([]float64, n) // seno y coseno de cada giro, una vez
	for k := range n {
		sa[k], ca[k] = math.Sincos(-float64(k) * step)
	}
	return func(p Vec3) float64 {
		k := int(math.Round(math.Atan2(-p.Z, p.X)/step)) % n
		if k < 0 {
			k += n
		}
		sn, cs := sa[k], ca[k]
		return s(V(cs*p.X+sn*p.Z, p.Y, -sn*p.X+cs*p.Z)) // p.RotY(-k·step)
	}
}

package art

import "math"

// Research es el modelo de un artefacto de I+D. id elige la forma (grid_tech,
// computing, o un octaedro genérico para cualquier otro); level añade una capa
// hasta un tope de 4; active (en investigación) lo hace girar 3 veces más rápido
// y sube el parpadeo de acentos.
func Research(id string, level int, active bool) Scene {
	spin, acc := 0.35, 0.02
	if active {
		spin, acc = 1.05, 0.1
	}
	switch id {
	case "grid_tech":
		return gridTech(layers(2, level), spin, acc)
	case "computing":
		return quantumCube(layers(2, level), spin, acc)
	}
	return Scene{Name: "rnd:?", Radius: 1.15, Accents: acc, Build: func(t float64) SDF {
		parts := make([]SDF, 0, 4)
		for i := range layers(1, level) {
			s := 0.95 - 0.2*float64(i)
			parts = append(parts, RotateZ(RotateX(octahedron(s), 0.3), spin*t*float64(1-2*(i%2))))
		}
		return RotateX(Union(parts...), 0.4)
	}}
}

// layers son las capas de un artefacto: base más una por nivel, con tope en 4.
func layers(base, level int) int { return min(base+max(level, 0), 4) }

// gridPlanes son los planos de los anillos de la Red, como matrices (ver place).
// Cada uno es la rotación interior de su anillo antes de girarlo sobre Z.
var gridPlanes = [4]mat3{
	mRotX(0),
	mRotX(math.Pi / 2),
	mRotZ(math.Pi / 2),
	mRotX(0.7).mul(mRotZ(0.7)), // oblicuo
}

// gridTech es el núcleo de la Red: una esfera rodeada de anillos entrelazados, en
// planos distintos, que giran cada uno sobre su eje.
func gridTech(n int, spin, acc float64) Scene {
	return Scene{
		Name:    "rnd:grid_tech",
		Radius:  1.15,
		Accents: acc,
		Build: func(t float64) SDF {
			rings := make([]SDF, 0, n)
			for i := range n {
				// Cada anillo es una sola transformación: su plano, su giro y la
				// inclinación fija del conjunto (todo en una matriz, no en cadena).
				a := spin * t * float64(1+i%2) * float64(1-2*(i%2))
				rings = append(rings, torusAt(0.95, 0.07, gridPlanes[i].mul(mRotZ(a)).mul(mRotX(0.4))))
			}
			// La esfera es igual girada: no necesita la inclinación.
			return Union(Sphere(0.36), Bounded(Union(rings...), 1.03))
		},
	}
}

// quantumCube es el cubo cuántico: cubos huecos anidados, en marco de aristas, que
// giran en sentidos opuestos.
func quantumCube(n int, spin, acc float64) Scene {
	return Scene{
		Name:    "rnd:computing",
		Radius:  1.5, // esquina del cubo mayor, girada: 1.46
		Accents: acc,
		Build: func(t float64) SDF {
			sizes := make([]float64, n)
			mats := make([]mat3, n)
			for i := range n {
				sizes[i] = 0.82 - 0.2*float64(i)
				sign := float64(1 - 2*(i%2))
				mats[i] = mRotX(0.3).mul(mRotY(sign * t * spin)).mul(mRotX(0.4))
			}
			return cubeShells(sizes, mats, 0.04)
		},
	}
}

// cubeShells son cubos huecos anidados, cada uno girado por su matriz. Un cubo lleno
// tapa a los que lleva dentro; con solo las aristas se ven todos. Es una unión con
// poda: un cubo solo se mide si su cota inferior (la esfera envolvente o la caja de
// aristas) no supera ya la distancia más corta encontrada. Así no se mide el
// marco exacto de los cubos lejanos.
func cubeShells(sizes []float64, mats []mat3, e float64) SDF {
	rads := make([]float64, len(sizes))
	for i, s := range sizes {
		rads[i] = s*math.Sqrt(3) + e
	}
	return func(p Vec3) float64 {
		pl := p.Len() // igual para todos los cubos: cada giro conserva la norma
		best := math.Inf(1)
		for i, s := range sizes {
			if pl-rads[i] >= best {
				continue
			}
			q := mats[i].apply(p)
			if cubeLower(q, s, e) >= best {
				continue
			}
			best = min(best, cubeEdges(q, s, e))
		}
		return best
	}
}

// cubeLower es una cota inferior barata de la distancia de q al marco de aristas de
// semilado s y grosor e: cada arista está a al menos max(|qa|,|qb|) - e, con
// qk = |q_k| - s; el mínimo sobre las tres aristas es la segunda menor de |qk| menos e.
func cubeLower(q Vec3, s, e float64) float64 {
	vx, vy, vz := math.Abs(math.Abs(q.X)-s), math.Abs(math.Abs(q.Y)-s), math.Abs(math.Abs(q.Z)-s)
	return vx + vy + vz - min(vx, vy, vz) - max(vx, vy, vz) - e
}

// cubeEdges es la distancia exacta de q al marco de aristas. Las aristas paralelas a
// un eje son cilindros sobre las cuatro esquinas de su sección, de longitud 2s.
func cubeEdges(q Vec3, s, e float64) float64 {
	prism := func(a, b, l float64) float64 {
		qa, qb := math.Abs(a)-s, math.Abs(b)-s
		return max(math.Sqrt(qa*qa+qb*qb)-e, math.Abs(l)-s)
	}
	return min(prism(q.Y, q.Z, q.X), prism(q.Z, q.X, q.Y), prism(q.X, q.Y, q.Z))
}

// octahedron es un rombo de vértices a distancia s de su centro (cota de distancia
// exacta en las caras, suficiente para raymarching).
func octahedron(s float64) SDF {
	return func(p Vec3) float64 {
		a := p.Abs()
		return (a.X + a.Y + a.Z - s) / math.Sqrt(3)
	}
}

// mat3 es una rotación 3×3 que se aplica al punto. Componer varias rotaciones en
// una matriz deja una sola evaluación por pieza, en vez de un cierre por cada giro.
type mat3 [3][3]float64

// mRotX/Y/Z son las matrices de RotateX/Y/Z con el mismo ángulo: encadenar
// RotateX(RotateY(s, b), a) equivale a place(s, mRotY(b).mul(mRotX(a)), ...). Se
// lee de dentro hacia fuera, de izquierda a derecha.
func mRotX(a float64) mat3 {
	sn, cs := math.Sincos(-a)
	return mat3{{1, 0, 0}, {0, cs, -sn}, {0, sn, cs}}
}

func mRotY(a float64) mat3 {
	sn, cs := math.Sincos(-a)
	return mat3{{cs, 0, sn}, {0, 1, 0}, {-sn, 0, cs}}
}

func mRotZ(a float64) mat3 {
	sn, cs := math.Sincos(-a)
	return mat3{{cs, -sn, 0}, {sn, cs, 0}, {0, 0, 1}}
}

// mul devuelve m·n: aplicar n y luego m.
func (m mat3) mul(n mat3) mat3 {
	var r mat3
	for i := range 3 {
		for j := range 3 {
			r[i][j] = m[i][0]*n[0][j] + m[i][1]*n[1][j] + m[i][2]*n[2][j]
		}
	}
	return r
}

// apply aplica la matriz a p.
func (m mat3) apply(p Vec3) Vec3 {
	return Vec3{
		m[0][0]*p.X + m[0][1]*p.Y + m[0][2]*p.Z,
		m[1][0]*p.X + m[1][1]*p.Y + m[1][2]*p.Z,
		m[2][0]*p.X + m[2][1]*p.Y + m[2][2]*p.Z,
	}
}

// place coloca la forma s: primero le resta off y luego gira el punto con m (una
// sola evaluación para Translate y todos los giros). Equivale a
// Translate(RotateX(…), off) cuando m es mRotX.
func place(s SDF, m mat3, off Vec3) SDF {
	return func(p Vec3) float64 { return s(m.apply(p.Sub(off))) }
}

// torusAt es Torus(R, r) girado por m: el punto se gira dentro de la misma SDF, sin
// un cierre extra por cada giro.
func torusAt(R, r float64, m mat3) SDF {
	return func(p Vec3) float64 {
		q := m.apply(p)
		return hypot(hypot(q.X, q.Z)-R, q.Y) - r
	}
}

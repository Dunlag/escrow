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

// gridTech es el núcleo de la Red: una esfera rodeada de anillos entrelazados, en
// planos distintos, que giran cada uno sobre su eje.
func gridTech(n int, spin, acc float64) Scene {
	// Planos de cada anillo: XZ, XY, YZ y uno oblicuo.
	planes := [4]func(SDF) SDF{
		func(s SDF) SDF { return s },
		func(s SDF) SDF { return RotateX(s, math.Pi/2) },
		func(s SDF) SDF { return RotateZ(s, math.Pi/2) },
		func(s SDF) SDF { return RotateZ(RotateX(s, 0.7), 0.7) },
	}
	return Scene{
		Name:    "rnd:grid_tech",
		Radius:  1.15,
		Accents: acc,
		Build: func(t float64) SDF {
			rings := make([]SDF, 0, n)
			for i := range n {
				ring := planes[i](Torus(0.95, 0.07))
				rings = append(rings, RotateZ(ring, spin*t*float64(1+i%2)*float64(1-2*(i%2))))
			}
			// Los anillos van envueltos: lejos de ellos cuesta una resta, no ocho senos.
			return RotateX(Union(Sphere(0.36), Bounded(Union(rings...), 1.08)), 0.4)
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
			parts := make([]SDF, 0, n)
			for i := range n {
				s := 0.82 - 0.2*float64(i)
				sign := float64(1 - 2*(i%2))
				shell := Bounded(cubeFrame(s, 0.04), s*math.Sqrt(3)+0.04)
				parts = append(parts, RotateY(RotateX(shell, 0.3), sign*t*spin))
			}
			return RotateX(Union(parts...), 0.4)
		},
	}
}

// cubeFrame es el esqueleto de un cubo de semilado s con aristas de grosor e. Un
// cubo lleno tapa a los que lleva dentro; con solo las aristas se ven todos los
// anidados. Las aristas paralelas a un eje son cilindros sobre las cuatro esquinas
// de su sección, de longitud 2s.
func cubeFrame(s, e float64) SDF {
	prism := func(a, b, l float64) float64 {
		qa, qb := math.Abs(a)-s, math.Abs(b)-s
		return max(math.Sqrt(qa*qa+qb*qb)-e, math.Abs(l)-s)
	}
	return func(p Vec3) float64 {
		return min(prism(p.Y, p.Z, p.X), prism(p.Z, p.X, p.Y), prism(p.X, p.Y, p.Z))
	}
}

// octahedron es un rombo de vértices a distancia s de su centro (cota de distancia
// exacta en las caras, suficiente para raymarching).
func octahedron(s float64) SDF {
	return func(p Vec3) float64 {
		a := p.Abs()
		return (a.X + a.Y + a.Z - s) / math.Sqrt(3)
	}
}

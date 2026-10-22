package art

import "math"

// Logos 3D de las corporaciones rivales (M5). Como las naves y los edificios, cada
// modelo es una función pura de t: gira despacio sobre Y (turn) y las piezas
// pequeñas van en Bounded, o repetidas con Radial.

// corpModel describe un logo: su esfera envolvente, sus destellos y su SDF en t.
type corpModel struct {
	radius, accents float64
	build           func(t float64) SDF
}

var corpModels = map[string]corpModel{
	"htm":  {1.4, 0.04, asteroid},
	"obs":  {1.3, 0.1, shield},
	"kiru": {1.2, 0.03, routes},
}

// CorpLogo es el logo 3D de una corporación rival para su ficha:
//   - htm (Halvorsen-Tessaly Mining): un asteroide tallado atravesado por un taladro.
//   - obs (Obsidian Mutual): un escudo de obsidiana facetado con el borde encendido.
//   - kiru (Kiru Logistics): anillos de rutas entrelazados con un contenedor en órbita.
//
// Un id desconocido da una esfera.
func CorpLogo(id string) Scene {
	m, ok := corpModels[id]
	if !ok {
		m = corpModel{1, 0, func(float64) SDF { return Sphere(0.8) }}
	}
	return Scene{
		Name:    "corp:" + id,
		Radius:  m.radius,
		Accents: m.accents,
		Build:   func(t float64) SDF { return turn(m.build(t), t) },
	}
}

// cone es un cono de radio r en la base (y = −h) y punta en y = +h, con eje Y.
func cone(r, h float64) SDF {
	s := r / (2 * h)          // el radio baja s por cada unidad de altura
	k := 1 / math.Sqrt(1+s*s) // corrige la distancia lateral a la pared inclinada
	return func(p Vec3) float64 {
		side := (hypot(p.X, p.Z) - r*(h-p.Y)/(2*h)) * k
		return max(side, math.Abs(p.Y)-h)
	}
}

// asteroid: una roca con relieve de ruido y dos planos de cantera que le cortan las
// caras. Un taladro la atraviesa en X: un cono con la punta fuera y un eje con
// aletas que gira con t sobre su propio eje.
func asteroid(t float64) SDF {
	rock := Displace(Sphere(0.85), 0.08, func(p Vec3) float64 { return 0.08 * Noise3(p.Scale(3)) })
	// Una losa plana arriba y abajo y un corte inclinado: las caras de la cantera.
	cut := Intersect(Box(V(2, 0.62, 2)), RotateZ(Box(V(0.64, 2, 2)), 0.45))
	body := Intersect(rock, cut)
	tip := Translate(Bounded(RotateZ(cone(0.14, 0.4), math.Pi/2), 0.42), V(-0.9, 0, 0))
	// Solo el tramo que asoma por +X: lo que queda dentro de la roca no se ve, y
	// acotarlo a su sitio evita evaluar el eje en cada rayo que pasa por el centro.
	// En su eje local (Y) lleva tres aletas; RotateZ lo tumba sobre X.
	fins := Bounded(Radial(Translate(Box(V(0.03, 0.3, 0.03)), V(0.14, 0, 0)), 3), 0.36)
	shaft := Translate(Bounded(RotateZ(RotateY(Union(Cylinder(0.12, 0.3), fins), t*4), math.Pi/2), 0.36), V(1.05, 0, 0))
	return Union(body, tip, shaft)
}

// shield: un escudo de obsidiana. La silueta es una caja con la punta abajo (dos
// planos a ambos lados de la vertical) y el grosor, una lente de dos caras por lado.
// El campo queda más fino y el marco sobresale: el borde es lo que brilla.
func shield(t float64) SDF {
	const k = 1.7 // pendiente de los lados de la punta
	point := func(p Vec3) float64 { return (k*math.Abs(p.X) - 1 - p.Y) / math.Sqrt(1+k*k) }
	lens := func(p Vec3) float64 { return (0.25*math.Abs(p.X) - 0.2 + math.Abs(p.Z)) / 1.03 }
	body := Intersect(Box(V(0.7, 1, 0.3)), Intersect(point, lens))
	field := Intersect(body, Box(V(1, 1, 0.12)))
	frame := Subtract(body, Scale(body, 0.9))
	return Union(field, frame)
}

// routes: tres anillos de ruta entrelazados, cada uno con su inclinación, y un
// contenedor que recorre el primero con t.
func routes(t float64) SDF {
	const tilt = 0.35
	r1 := RotateX(Torus(1, 0.05), tilt)
	r2 := RotateZ(Torus(1, 0.05), 1.1)
	r3 := RotateZ(RotateX(Torus(1, 0.05), 1), 0.5)
	a := t * 0.8
	pos := V(math.Cos(a), 0, math.Sin(a)).RotX(tilt) // un punto del anillo r1
	box := Translate(Bounded(RoundBox(V(0.1, 0.08, 0.08), 0.02), 0.2), pos)
	return Union(r1, r2, r3, box)
}

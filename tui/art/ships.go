package art

import "math"

// Modelos 3D de las cinco naves de FLOTA y de la nave desconocida. Como los
// edificios, cada modelo es una función pura de t: las piezas repetidas van con
// Array o Radial, y las pequeñas, envueltas en Bounded. Todas se leen de perfil
// (la proa mira a +X) y giran despacio sobre Y.

// shipModel describe una nave: su esfera envolvente, sus destellos y su SDF en el
// instante t.
type shipModel struct {
	radius, accents float64
	build           func(t float64) SDF
}

var shipModels = map[string]shipModel{
	"small_cargo": {0.9, 0.03, smallCargo},
	"large_cargo": {1.15, 0.03, largeCargo},
	"colony_ship": {1.15, 0.05, colonyShip},
	"recycler":    {1.05, 0.02, recycler},
	"probe":       {0.62, 0.03, probe},
}

// Ship es el modelo 3D de la nave id (small_cargo, large_cargo, colony_ship,
// recycler, probe). Name = "ship:" + id. Un id desconocido da una cápsula ("ship:?").
func Ship(id string) Scene {
	m, ok := shipModels[id]
	if !ok {
		return Scene{
			Name:   "ship:?",
			Radius: 0.8,
			Build: func(t float64) SDF {
				return shipTurn(Capsule(V(-0.5, 0, 0), V(0.5, 0, 0), 0.3), t)
			},
		}
	}
	return Scene{
		Name:    "ship:" + id,
		Radius:  m.radius,
		Accents: m.accents,
		Build:   func(t float64) SDF { return shipTurn(m.build(t), t) },
	}
}

// shipTurn gira la nave despacio sobre Y, con la inclinación de los edificios, y la
// hace flotar con un leve bamboleo vertical.
func shipTurn(s SDF, t float64) SDF {
	return Translate(turn(s, t), V(0, 0.03*math.Sin(t*1.3), 0))
}

// alongX es un cilindro de radio r y semilongitud h con el eje en X (la proa).
func alongX(r, h float64) SDF { return RotateZ(Cylinder(r, h), math.Pi/2) }

// octa es un octaedro de vértices a distancia r sobre los ejes.
func octa(r float64) SDF {
	return func(p Vec3) float64 {
		a := p.Abs()
		return (a.X + a.Y + a.Z - r) * 0.57735
	}
}

// smallCargo: casco compacto, dos contenedores laterales y dos toberas que laten.
func smallCargo(t float64) SDF {
	hull := RoundBox(V(0.42, 0.18, 0.2), 0.06)
	bridge := Translate(Bounded(RoundBox(V(0.12, 0.1, 0.16), 0.03), 0.25), V(0.2, 0.25, 0))
	// Los contenedores van por fuera del casco, uno a cada costado.
	box := Bounded(RoundBox(V(0.26, 0.16, 0.1), 0.02), 0.33)
	boxes := Array(box, V(-0.05, -0.02, -0.38), V(0, 0, 0.76), [3]int{1, 1, 2})
	// Las toberas laten: su radio oscila con t.
	pulse := 0.085 + 0.015*math.Sin(t*7)
	nozzles := Array(Bounded(alongX(pulse, 0.1), 0.17), V(-0.55, 0, -0.1), V(0, 0, 0.2), [3]int{1, 1, 2})
	return Union(hull, bridge, boxes, nozzles)
}

// largeCargo: espina central, cinco contenedores enganchados debajo, puente delante
// y una grúa que barre el aire.
func largeCargo(t float64) SDF {
	spine := Box(V(0.9, 0.07, 0.07))
	box := RoundBox(V(0.11, 0.13, 0.14), 0.02)
	row := Clip(Array(box, V(-0.6, -0.24, 0), V(0.3, 0, 0), [3]int{5, 1, 1}), V(0.72, 0.4, 0.16))
	bridge := Translate(Bounded(RoundBox(V(0.13, 0.12, 0.13), 0.03), 0.25), V(0.7, 0.2, 0))
	engine := Translate(Box(V(0.1, 0.16, 0.16)), V(-0.95, 0, 0))
	swing := 0.5 * math.Sin(t*0.8)
	arm := Translate(RotateY(Bounded(Capsule(V(0, 0, 0), V(0.35, 0, 0), 0.03), 0.36), swing), V(-0.2, 0.08, 0))
	return Union(spine, row, bridge, engine, arm)
}

// colonyShip: espina, un anillo habitable que gira con sus radios y sus módulos
// (lo que dice que hay gente), una cúpula y los motores en popa.
func colonyShip(t float64) SDF {
	spine := Clip(alongX(0.06, 0.9), V(0.9, 0.06, 0.06))
	dome := Translate(Bounded(Intersect(Sphere(0.22), Translate(Box(V(1, 1, 1)), V(0, 1, 0))), 0.23), V(-0.35, 0.06, 0))
	engine := Translate(Bounded(alongX(0.11, 0.12), 0.17), V(-0.98, 0, 0))
	// El anillo se modela con su eje en Y y luego se tumba sobre X: así el giro
	// sobre su eje es un RotateY previo. Va acotado: lejos de él no se evalúa.
	spoke := Capsule(V(0, 0, 0), V(0.55, 0, 0), 0.02)
	pod := Translate(Bounded(Box(V(0.07, 0.07, 0.07)), 0.13), V(0.55, 0, 0))
	ring := Bounded(Union(Torus(0.55, 0.045), Radial(spoke, 6), Radial(pod, 8)), 0.68)
	ringSpin := RotateZ(RotateY(ring, t*0.8), math.Pi/2)
	return Union(spine, dome, engine, Translate(ringSpin, V(0.2, 0, 0)))
}

// recycler: casco ancho, tolva abierta encima y dos brazos de garra articulados que
// se abren y cierran con t.
func recycler(t float64) SDF {
	hull := Bounded(RoundBox(V(0.5, 0.16, 0.42), 0.06), 0.7)
	hopper := Translate(Bounded(Subtract(Box(V(0.26, 0.16, 0.3)), Translate(Box(V(0.22, 0.2, 0.26)), V(0, 0.06, 0))), 0.4), V(0.1, 0.32, 0))
	open := 0.5 + 0.5*math.Sin(t*1.2) // 0 cerrada, 1 abierta
	parts := []SDF{hull, hopper}
	for _, s := range [2]float64{1, -1} {
		// Cada brazo se modela desde su articulación de la base y se desplaza allí:
		// así su Bounded es un radio pequeño y la mayoría de rayos lo descartan.
		elbow := V(0.2, -0.16, s*(0.06+0.14*open))
		tip := elbow.Add(V(0.1, -0.18, s*(-0.02+0.14*open)))
		arm := Union(
			Capsule(V(0, 0, 0), elbow, 0.045),
			Translate(Sphere(0.06), elbow),
			Capsule(elbow, tip, 0.04),
			Translate(Sphere(0.07), tip),
		)
		parts = append(parts, Translate(Bounded(arm, 0.62), V(0.36, -0.02, s*0.26)))
	}
	return Union(parts...)
}

// probe: cuerpo octaédrico, dos paneles solares planos y una antena de plato que gira.
func probe(t float64) SDF {
	body := octa(0.22)
	panels := Array(Bounded(Box(V(0.2, 0.14, 0.012)), 0.25), V(-0.36, 0, 0), V(0.72, 0, 0), [3]int{2, 1, 1})
	mast := Bounded(Capsule(V(0, 0.2, 0), V(0, 0.3, 0), 0.015), 0.1)
	// El plato es media esfera mirando a +Z; gira sobre el mástil.
	dish := Intersect(Sphere(0.12), Translate(Box(V(1, 1, 1)), V(0, 0, 1)))
	return Union(body, panels, mast, Translate(Bounded(RotateY(dish, t*1.5), 0.13), V(0, 0.32, 0)))
}

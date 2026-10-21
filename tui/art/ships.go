package art

import "math"

// Modelos 3D de las cinco naves de FLOTA, las cuatro de GUERRA, el dron ACU y la
// nave desconocida. Como los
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

	"light_fighter": {0.6, 0.04, lightFighter},
	"heavy_fighter": {0.8, 0.03, heavyFighter},
	"cruiser":       {1.05, 0.04, cruiser},
	"battleship":    {1.2, 0.05, battleship},
	"acu_drone":     {0.65, 0.12, acuDrone},
}

// Ship es el modelo 3D de la nave id (small_cargo, large_cargo, colony_ship,
// recycler, probe, light_fighter, heavy_fighter, cruiser, battleship, acu_drone).
// Name = "ship:" + id. Un id desconocido da una cápsula ("ship:?").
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

// turret es una torreta de guerra: base cilíndrica, cúpula y un cañón de longitud l
// a lo largo de +X que gira con t. Va acotada: su centro es la base.
func turret(r, l, t float64) SDF {
	gun := Union(
		Cylinder(r, 0.035),
		Translate(Sphere(r*0.6), V(0, 0.05, 0)),
		Translate(alongX(r*0.2, l/2), V(l/2, 0.05, 0)),
	)
	return Bounded(RotateY(gun, t*1.2), l+r)
}

// lightFighter: fuselaje en cápsula, dos alas finas en flecha y una tobera que late.
func lightFighter(t float64) SDF {
	body := Bounded(Capsule(V(-0.12, 0, 0), V(0.2, 0, 0), 0.09), 0.25)
	cockpit := Translate(Bounded(Sphere(0.1), 0.11), V(0.06, 0.09, 0))
	wing := RoundBox(V(0.14, 0.02, 0.2), 0.01)
	// Cada ala se gira hacia atrás: la punta del ala de +Z va a −X, y al revés.
	wings := Union(
		Translate(Bounded(RotateY(wing, -0.7), 0.25), V(-0.02, 0, 0.12)),
		Translate(Bounded(RotateY(wing, 0.7), 0.25), V(-0.02, 0, -0.12)),
	)
	pulse := 0.05 + 0.012*math.Sin(t*9)
	nozzle := Translate(Bounded(alongX(pulse, 0.05), 0.1), V(-0.2, 0, 0))
	return Union(body, cockpit, wings, nozzle)
}

// heavyFighter: casco ancho de placas, tres láminas sobre el lomo, alas cortas y
// gruesas y dos cañones delante que retroceden con t.
func heavyFighter(t float64) SDF {
	hull := RoundBox(V(0.4, 0.14, 0.26), 0.05)
	plate := Bounded(RoundBox(V(0.1, 0.03, 0.22), 0.015), 0.26)
	plates := Array(plate, V(-0.22, 0.16, 0), V(0.22, 0, 0), [3]int{3, 1, 1})
	wing := Bounded(RoundBox(V(0.14, 0.03, 0.14), 0.02), 0.2)
	recoil := 0.03 * (1 + math.Sin(t*2)) / 2 // cada cañón retrocede hacia la popa
	parts := []SDF{hull, plates}
	for _, s := range [2]float64{1, -1} {
		parts = append(parts,
			Translate(wing, V(-0.08, -0.02, s*0.36)),
			Translate(Bounded(alongX(0.055, 0.2), 0.22), V(0.52-recoil, -0.02, s*0.14)),
		)
	}
	return Union(parts...)
}

// cruiser: casco en cuña (el lomo baja y el perfil se estrecha hacia la proa), una
// torreta giratoria encima y tres toberas en popa que laten.
func cruiser(t float64) SDF {
	// Tres planos recortan la caja: el lomo baja hacia la proa y el casco se afila.
	hull := Intersect(Box(V(0.9, 0.14, 0.2)), Intersect(
		func(p Vec3) float64 { return p.Y - 0.14*(0.9-p.X)/1.8 },
		func(p Vec3) float64 { return math.Abs(p.Z) - (0.03 + 0.17*(0.9-p.X)/1.8) },
	))
	gun := Translate(turret(0.09, 0.14, t), V(-0.25, 0.125, 0))
	pulse := 0.045 + 0.012*math.Sin(t*8)
	nozzles := Array(Bounded(alongX(pulse, 0.06), 0.12), V(-0.93, -0.03, -0.12), V(0, 0, 0.12), [3]int{1, 1, 3})
	return Union(hull, gun, nozzles)
}

// battleship: casco largo y escalonado (cada tramo es más bajo hacia la proa), dos
// torretas en fila sobre la popa, puente elevado con un radar que gira y una hilera
// de cuatro toberas detrás.
func battleship(t float64) SDF {
	stern := RoundBox(V(0.45, 0.2, 0.2), 0.03)
	mid := Translate(RoundBox(V(0.45, 0.15, 0.18), 0.03), V(0.05, -0.05, 0))
	bow := Translate(RoundBox(V(0.4, 0.1, 0.15), 0.03), V(0.5, -0.1, 0))
	bridge := Translate(Bounded(RoundBox(V(0.12, 0.13, 0.12), 0.03), 0.23), V(0.12, 0.23, 0))
	mast := Bounded(Capsule(V(0.12, 0.36, 0), V(0.12, 0.5, 0), 0.012), 0.2)
	radar := Translate(Bounded(RotateY(Box(V(0.07, 0.01, 0.012)), t*1.5), 0.08), V(0.12, 0.5, 0))
	turrets := Array(turret(0.1, 0.22, t), V(-0.7, 0.235, 0), V(0.4, 0, 0), [3]int{2, 1, 1})
	pulse := 0.05 + 0.01*math.Sin(t*6)
	nozzles := Array(Bounded(alongX(pulse, 0.06), 0.1), V(-0.95, -0.05, -0.2), V(0, 0, 0.13), [3]int{1, 1, 4})
	return Union(stern, mid, bow, bridge, mast, radar, turrets, nozzles)
}

// acuDrone: núcleo esférico con un ojo hundido (una cuenca en la proa con una
// pupila que late) y cuatro brazos finos en Radial que giran. Sin simetría de nave:
// no parece de la corporación.
func acuDrone(t float64) SDF {
	core := Subtract(Sphere(0.28), Translate(Sphere(0.14), V(0.28, 0, 0)))
	pupil := Translate(Sphere(0.06+0.02*math.Sin(t*3)), V(0.22, 0, 0))
	arm := Union(Capsule(V(0.18, 0, 0), V(0.52, 0, 0), 0.04), Translate(Sphere(0.07), V(0.55, 0, 0)))
	arms := Bounded(RotateY(Radial(arm, 4), t*0.9), 0.63)
	return Union(core, pupil, arms)
}

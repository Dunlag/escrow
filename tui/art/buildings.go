package art

import "math"

// Modelos 3D de los nueve edificios de ACTIVOS. Cada modelo es un bldFn: dado el
// nivel (ya acotado a bldCap) y el instante t, devuelve su SDF. Building le añade
// el giro común, la obra en curso y el andamio.
//
// Coste: cada pieza va envuelta en Bounded, los grupos en Bounded jerárquicos, y
// las repeticiones (pisos, cristales, copias) con Array o Radial, que evalúan una
// sola copia. Así en un punto lejano se evalúan dos o tres esferas, no todo el modelo.

// bldR es el radio de la esfera envolvente de todos los edificios.
const bldR = 1.3

// bldCap es el nivel a partir del cual un edificio ya no gana piezas visibles.
const bldCap = 6

type bldFn func(lv int, t float64) SDF

var bldModels = map[string]bldFn{
	"ferrite_mine":     ferriteMine,
	"silicon_mine":     siliconMine,
	"plasma_extractor": plasmaExtractor,
	"grid_plant":       gridPlant,
	"factory":          factory,
	"lab":              lab,
	"ferrite_store":    ferriteStore,
	"silicon_store":    siliconStore,
	"plasma_tank":      plasmaTank,
}

// Building devuelve la escena del edificio id en el nivel level. progress es -1 si
// el edificio no está en construcción; si lo está (0 a 1), crece desde la base
// dentro de un andamio. Un id desconocido da un cubo genérico ("bld:?").
func Building(id string, level int, progress float64) Scene {
	fn, name := bldFn(bldGeneric), "bld:?"
	if f, ok := bldModels[id]; ok {
		fn, name = f, "bld:"+id
	}
	lv := min(max(level, 0), bldCap)
	building := progress >= 0
	p := min(max(progress, 0), 1)
	accents := 0.02
	if building {
		accents = 0.1 // chispas rojas de obra
	}
	return Scene{
		Name:    name,
		Radius:  bldR,
		Accents: accents,
		Build: func(t float64) SDF {
			body := fn(lv, t)
			if building {
				// Lo que queda por encima de la altura de la obra se corta.
				top := -bldR + 2*bldR*max(p, 0.01)
				body = Union(cutAbove(body, top), bldCage)
			}
			return turn(body, t)
		},
	}
}

// turn gira el modelo despacio sobre Y, con una inclinación fija en X para que se
// lea el volumen.
func turn(s SDF, t float64) SDF { return RotateX(RotateY(s, t*0.4), 0.4) }

// cutAbove recorta s por encima de y = top. Por encima del corte devuelve la
// distancia al plano (cota inferior) sin evaluar s, que es lo caro.
func cutAbove(s SDF, top float64) SDF {
	return func(p Vec3) float64 {
		c := p.Y - top
		if c > 0.05 {
			return c
		}
		return max(s(p), c)
	}
}

// bldCage es el andamio de la obra: cuatro postes finos en las esquinas. Son cajas
// de semigrosor 0,03 (más gruesas, el rayo tarda menos pasos en rozarlas).
var bldCage = cage(0.85, 0.03)

func cage(s, r float64) SDF {
	// Cuatro postes finos en las esquinas. Cada copia va acotada a su caja: lejos de
	// ella, el rayo la descarta sin evaluarla.
	return Array(Clip(Box(V(r, s, r)), V(r, s, r)), V(-s, 0, -s), V(2*s, 0, 2*s), [3]int{2, 1, 2})
}

// bldBase es la plataforma sobre la que se asientan los edificios (tope en y = -0.85).
var bldBase = Translate(Bounded(RoundBox(V(0.6, 0.03, 0.6), 0.02), 0.9), V(0, -0.88, 0))

// hexPrism es un prisma hexagonal de apotema w y semialtura h: la intersección de
// tres losas a 60° entre sí.
func hexPrism(w, h float64) SDF {
	slab := Box(V(w, h, 2))
	return Intersect(slab, Intersect(RotateY(slab, math.Pi/3), RotateY(slab, 2*math.Pi/3)))
}

// bldGeneric es el cubo de los ids desconocidos.
func bldGeneric(int, float64) SDF { return Box(V(0.45, 0.45, 0.45)) }

// ferriteMine: torre de perforación con pisos y una broca que sube y baja.
func ferriteMine(lv int, t float64) SDF {
	const bot, top = -0.85, 0.75
	legs := Array(Box(V(0.03, (top-bot)/2, 0.03)), V(-0.2, (top+bot)/2, -0.2), V(0.4, 0, 0.4), [3]int{2, 1, 2})
	// Un piso por nivel: marco hueco que une las patas.
	frame := Subtract(Box(V(0.24, 0.025, 0.24)), Box(V(0.2, 1, 0.2)))
	step := (top - bot) / float64(1+lv)
	floors := Array(frame, V(0, bot+step, 0), V(0, step, 0), [3]int{1, 1 + lv, 1})
	tower := Bounded(Union(legs, floors, Translate(Box(V(0.12, 0.08, 0.12)), V(0, top+0.06, 0))), 0.92)
	// La broca cuelga del tope con su cable y sube y baja.
	yb := -0.025 + 0.425*math.Sin(t*1.5)
	bit := Translate(Bounded(Union(
		Cylinder(0.05, 0.08),
		Capsule(V(0, -0.08, 0), V(0, -0.22, 0), 0.045),
		Capsule(V(0, -0.22, 0), V(0, -0.32, 0), 0.015),
	), 0.35), V(0, yb, 0))
	cable := Bounded(Capsule(V(0, top, 0), V(0, yb+0.1, 0), 0.02), 0.8)
	return Union(bldBase, tower, bit, cable)
}

// siliconMine: una drusa de cristales hexagonales que brota de un montículo.
func siliconMine(lv int, t float64) SDF {
	mound := Translate(Bounded(RoundBox(V(0.7, 0.1, 0.7), 0.06), 0.8), V(0, -0.78, 0))
	// Dos anillos de cristales: uno de altos y otro de bajos, desfasado medio paso.
	// Cada anillo es una sola copia evaluada (Radial).
	tall := crystal(0.3, 0.55, 0.2)
	short := crystal(0.22, 0.4, 0.3)
	drusa := Union(
		Radial(tall, 3+lv/2),
		RotateY(Radial(short, 2+lv/3), math.Pi/float64(2+lv/3)),
	)
	return Union(bldBase, mound, Bounded(RotateY(drusa, 0.3), 0.9))
}

// crystal es un cristal hexagonal de radio r y semialtura h, inclinado tilt, de pie
// sobre el montículo y apoyado en él.
func crystal(r, h, tilt float64) SDF {
	c := Bounded(hexPrism(0.12, h), math.Hypot(0.14, h))
	return Translate(RotateZ(c, -tilt), V(r, -0.7+h, 0))
}

// plasmaExtractor: esfera de contención con anillos que giran y un mástil.
func plasmaExtractor(lv int, t float64) SDF {
	c := V(0, -0.1, 0) // centro de la esfera de contención
	base := Union(bldBase, Translate(Bounded(Cylinder(0.25, 0.07), 0.27), V(0, -0.78, 0)))
	core := Bounded(Union(
		Translate(Sphere(0.42), c),
		Capsule(V(0, -0.78, 0), V(0, 0.95, 0), 0.03),
		Translate(Sphere(0.05), V(0, 0.95, 0)),
	), 1)
	ring := Bounded(Torus(0.6, 0.04), 0.66)
	rings := 2 + lv/5
	var anillos []SDF
	for i := range rings {
		tilt := float64(i) * math.Pi / float64(rings)
		spin := t * (0.5 + 0.25*float64(i))
		anillos = append(anillos, RotateX(RotateZ(ring, tilt), spin))
	}
	return Union(base, core, Translate(Bounded(Union(anillos...), 0.7), c))
}

// gridPlant: reactor con aletas radiales y un toro que pulsa sobre el núcleo.
func gridPlant(lv int, t float64) SDF {
	plinth := Translate(Bounded(Cylinder(0.4, 0.06), 0.41), V(0, -0.8, 0))
	core := Translate(Bounded(Cylinder(0.3, 0.55), 0.63), V(0, -0.2, 0))
	ring := Translate(Bounded(Torus(0.36+0.04*math.Sin(2*t), 0.04), 0.45), V(0, 0.36, 0))
	fin := Translate(Bounded(Box(V(0.22, 0.4, 0.03)), 0.5), V(0.5, -0.2, 0))
	return Union(plinth, core, ring, Radial(fin, 4+lv))
}

// factory: nave con tejado en dientes de sierra y dos brazos articulados.
func factory(lv int, t float64) SDF {
	hall := Translate(RotateX(Bounded(RoundBox(V(0.85, 0.3, 0.45), 0.06), 1), -0.12), V(0, -0.5, 0))
	tooth := RotateZ(Bounded(Box(V(0.17, 0.12, 0.45)), 0.5), -0.5)
	// El cuerpo, los dientes y las chimeneas van en un grupo: una caja los descarta a la vez.
	body := []SDF{hall, Array(tooth, V(-0.68, -0.1, 0), V(0.34, 0, 0), [3]int{5, 1, 1})}
	if m := lv / 2; m > 0 { // chimeneas, de la más lejana a la más cercana
		chimney := Bounded(Cylinder(0.05, 0.2), 0.21)
		body = append(body, Array(chimney, V(0.55-0.35*float64(m-1), 0, -0.25), V(0.35, 0, 0), [3]int{m, 1, 1}))
	}
	parts := []SDF{bldBase, Clip(Union(body...), V(0.9, 0.85, 0.5))}
	for k := range 2 {
		s := t + float64(k)*math.Pi
		th1 := 0.5 * math.Sin(s*0.9)
		th2 := -0.3 + 0.9*math.Sin(s*1.7+1)
		e := V(math.Sin(th1), math.Cos(th1), 0).Scale(0.32)
		f := e.Add(V(math.Sin(th1+th2), math.Cos(th1+th2), 0).Scale(0.28))
		arm := Union(Capsule(V(0, 0, 0), e, 0.04), Capsule(e, f, 0.032), Translate(Sphere(0.05), f))
		parts = append(parts, Translate(Bounded(arm, 0.66), V(-0.35+0.7*float64(k), -0.15, 0)))
	}
	return Union(parts...)
}

// lab: cúpula sobre una base, con una antena que gira.
func lab(lv int, t float64) SDF {
	c := V(0, -0.74, 0) // centro de la cúpula
	dome := Translate(Bounded(Intersect(Sphere(0.55), Translate(Box(V(1, 1, 1)), V(0, 1, 0))), 0.56), c)
	plinth := Translate(Bounded(Cylinder(0.62, 0.08), 0.63), V(0, -0.82, 0))
	antenna := Bounded(Union(
		Capsule(V(0, -0.19, 0), V(0, 0.5, 0), 0.03),
		Translate(RotateY(Box(V(0.2, 0.015, 0.015)), t*2), V(0, 0.5, 0)),
		Translate(Sphere(0.04), V(0, 0.5, 0)),
	), 0.72)
	parts := []SDF{bldBase, Clip(Union(plinth, dome, antenna), V(0.66, 0.9, 0.66))}
	if lv > 0 { // un módulo por nivel, repartidos en el anillo
		parts = append(parts, Radial(Translate(Bounded(Box(V(0.07, 0.06, 0.07)), 0.12), V(0.72, -0.78, 0)), lv))
	}
	return Union(parts...)
}

// ferriteStore: contenedores apilados; más niveles, más columnas y más alturas.
func ferriteStore(lv int, t float64) SDF {
	cols := 2 + min(lv/3, 1)
	rows := 1 + lv/2
	box := Bounded(RoundBox(V(0.26, 0.14, 0.4), 0.03), 0.5)
	stack := Array(box, V(-float64(cols-1)*0.28, -0.71, 0), V(0.56, 0.3, 0), [3]int{cols, rows, 1})
	return Union(bldBase, stack)
}

// siliconStore: bóveda acorazada con puerta circular y un volante que gira.
func siliconStore(lv int, t float64) SDF {
	parts := []SDF{
		bldBase,
		Translate(Bounded(RoundBox(V(0.55, 0.5, 0.42), 0.18), 0.92), V(0, -0.4, 0)), // aristas muy redondeadas: sin cara plana enorme
		Translate(Bounded(RotateX(Cylinder(0.26, 0.04), math.Pi/2), 0.27), V(0, -0.4, 0.44)),
		Translate(Bounded(RotateX(Torus(0.3, 0.04), math.Pi/2), 0.35), V(0, -0.4, 0.46)),
	}
	spoke := Bounded(Box(V(0.24, 0.035, 0.035)), 0.3)
	var wheel []SDF
	for k := range 3 {
		a := t*0.8 + float64(k)*2*math.Pi/3
		wheel = append(wheel, RotateZ(spoke, a))
	}
	parts = append(parts, Translate(Bounded(Union(wheel...), 0.3), V(0, -0.4, 0.48)))
	if lv > 0 { // remaches en el anillo de la puerta
		stud := Translate(Bounded(Sphere(0.03), 0.04), V(0.37, 0, 0))
		parts = append(parts, Translate(RotateX(Radial(stud, min(lv, 6)), math.Pi/2), V(0, -0.4, 0.44)))
	}
	return Union(parts...)
}

// plasmaTank: tanques esféricos y cilíndricos alternos sobre una tubería.
func plasmaTank(lv int, t float64) SDF {
	n := 1 + lv/2
	x0 := -float64(n-1) / 2 * 0.4 // x del primer tanque
	parts := []SDF{bldBase}
	if n > 1 { // una cápsula de longitud 0 da NaN
		parts = append(parts, Bounded(Capsule(V(-0.2*float64(n-1), -0.7, 0), V(0.2*float64(n-1), -0.7, 0), 0.03), 0.2*float64(n-1)+0.03))
	}
	// Tanques esféricos en los índices pares y cilíndricos en los impares.
	parts = append(parts,
		Array(Bounded(Sphere(0.2), 0.21), V(x0, -0.45, 0), V(0.8, 0, 0), [3]int{(n + 1) / 2, 1, 1}))
	if n > 1 {
		parts = append(parts, Array(Bounded(Cylinder(0.17, 0.3), 0.35), V(x0+0.4, -0.45, 0), V(0.8, 0, 0), [3]int{n / 2, 1, 1}))
	}
	stand := Bounded(Union(
		Capsule(V(0, -0.7, 0), V(0, -0.6, 0), 0.03),
		Capsule(V(0, -0.2, 0), V(0, 0, 0), 0.03),
		Translate(Sphere(0.04), V(0, 0.02, 0)),
	), 0.75)
	parts = append(parts, Array(stand, V(x0, 0, 0), V(0.4, 0, 0), [3]int{n, 1, 1}))
	return Union(parts[0], Clip(Union(parts[1:]...), V(1, 0.8, 0.3))) // 5 tanques: ±1 en x
}

package art

import "math"

// Modelos 3D de los nueve edificios de ACTIVOS. Cada modelo es un bldFn: dado el
// nivel (ya acotado a bldCap) y el instante t, devuelve su SDF. Building le añade
// el giro común, la obra en curso y el andamio.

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
				body = Union(Intersect(body, growCut(p)), bldCage)
			}
			return turn(body, t)
		},
	}
}

// turn gira el modelo despacio sobre Y, con una inclinación fija en X para que se
// lea el volumen.
func turn(s SDF, t float64) SDF { return RotateX(RotateY(s, t*0.4), 0.4) }

// growCut es el medio espacio por debajo de la altura p (0..1) de la obra: lo que
// queda por encima se corta, así el edificio crece desde la base.
func growCut(p float64) SDF {
	top := -bldR + 2*bldR*max(p, 0.01)
	half := (top + bldR) / 2
	return Translate(Box(V(bldR, half, bldR)), V(0, top-half, 0))
}

// bldCage es el andamio de la obra: una caja de alambre hecha con doce cápsulas.
var bldCage = cage(0.85, 0.012)

func cage(s, r float64) SDF {
	var parts []SDF
	for _, a := range []float64{-s, s} {
		for _, b := range []float64{-s, s} {
			parts = append(parts,
				Capsule(V(a, -s, b), V(a, s, b), r),
				Capsule(V(-s, a, b), V(s, a, b), r),
				Capsule(V(a, b, -s), V(a, b, s), r))
		}
	}
	return Union(parts...)
}

// bldBase es la plataforma sobre la que se asientan los edificios (tope en y = -0.85).
var bldBase = Translate(RoundBox(V(0.6, 0.03, 0.6), 0.02), V(0, -0.88, 0))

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
	parts := []SDF{bldBase, Translate(Box(V(0.12, 0.08, 0.12)), V(0, top+0.06, 0))}
	for _, x := range []float64{-0.2, 0.2} {
		for _, z := range []float64{-0.2, 0.2} {
			parts = append(parts, Translate(Box(V(0.03, (top-bot)/2, 0.03)), V(x, (top+bot)/2, z)))
		}
	}
	// Un piso por nivel: marco hueco que une las patas.
	floor := Bounded(Box(V(0.24, 0.025, 0.24)), 0.3)
	for i := range 1 + lv {
		y := bot + (top-bot)*float64(i+1)/float64(1+lv)
		parts = append(parts, Translate(floor, V(0, y, 0)))
	}
	// La broca cuelga del tope con su cable y sube y baja.
	yb := -0.025 + 0.425*math.Sin(t*1.5)
	bit := Union(
		Cylinder(0.05, 0.08),
		Capsule(V(0, -0.08, 0), V(0, -0.22, 0), 0.045),
		Capsule(V(0, -0.22, 0), V(0, -0.32, 0), 0.015),
	)
	parts = append(parts, Translate(bit, V(0, yb, 0)), Capsule(V(0, top, 0), V(0, yb+0.1, 0), 0.02))
	return Union(parts...)
}

// siliconMine: una drusa de cristales hexagonales que brota de un montículo.
func siliconMine(lv int, t float64) SDF {
	parts := []SDF{bldBase, Translate(RoundBox(V(0.7, 0.1, 0.7), 0.06), V(0, -0.78, 0))}
	n := 3 + lv
	for i := range n {
		a := float64(i)*2*math.Pi/float64(n) + 0.3
		r := 0.22 + 0.06*float64(i%3)
		h := 0.4 + 0.15*float64((i*2)%3)
		tilt := 0.2 + 0.1*float64(i%2)
		crystal := Bounded(hexPrism(0.12, h), math.Hypot(0.14, h))
		off := V(r, -0.7+h, 0).RotY(a)
		parts = append(parts, Translate(RotateY(RotateZ(crystal, -tilt), a), off))
	}
	return Union(parts...)
}

// plasmaExtractor: esfera de contención con anillos que giran y un mástil.
func plasmaExtractor(lv int, t float64) SDF {
	c := V(0, -0.1, 0) // centro de la esfera de contención
	parts := []SDF{
		bldBase,
		Translate(Cylinder(0.25, 0.07), V(0, -0.78, 0)),
		Translate(Sphere(0.42), c),
		Capsule(V(0, -0.78, 0), V(0, 0.95, 0), 0.025),
		Translate(Sphere(0.05), V(0, 0.95, 0)),
	}
	ring := Bounded(Torus(0.6, 0.04), 0.66)
	rings := 2 + lv/3
	for i := range rings {
		tilt := float64(i) * math.Pi / float64(rings)
		spin := t * (0.5 + 0.25*float64(i))
		parts = append(parts, Translate(RotateX(RotateZ(ring, tilt), spin), c))
	}
	return Union(parts...)
}

// gridPlant: reactor con aletas radiales y un toro que pulsa sobre el núcleo.
func gridPlant(lv int, t float64) SDF {
	parts := []SDF{
		Translate(Cylinder(0.4, 0.06), V(0, -0.8, 0)),
		Translate(Cylinder(0.3, 0.55), V(0, -0.2, 0)),
		Translate(Torus(0.36+0.04*math.Sin(2*t), 0.04), V(0, 0.36, 0)),
	}
	n := 4 + lv
	fin := Bounded(Box(V(0.22, 0.4, 0.03)), 0.5)
	for i := range n {
		a := float64(i) * 2 * math.Pi / float64(n)
		parts = append(parts, RotateY(Translate(fin, V(0.5, -0.2, 0)), a))
	}
	return Union(parts...)
}

// factory: nave con tejado en dientes de sierra y dos brazos articulados.
func factory(lv int, t float64) SDF {
	parts := []SDF{bldBase, Translate(Box(V(0.85, 0.3, 0.45)), V(0, -0.5, 0))}
	tooth := Bounded(Box(V(0.17, 0.12, 0.45)), 0.5)
	for i := range 5 {
		x := -0.68 + 0.34*float64(i)
		parts = append(parts, Translate(RotateZ(tooth, -0.5), V(x, -0.1, 0)))
	}
	for j := range lv / 2 {
		parts = append(parts, Translate(Cylinder(0.05, 0.2), V(0.55-0.35*float64(j), 0, -0.25)))
	}
	for k, bx := range []float64{-0.35, 0.35} {
		s := t + float64(k)*math.Pi
		th1 := 0.5 * math.Sin(s*0.9)
		th2 := -0.3 + 0.9*math.Sin(s*1.7+1)
		b := V(bx, -0.15, 0)
		e := b.Add(V(math.Sin(th1), math.Cos(th1), 0).Scale(0.32))
		f := e.Add(V(math.Sin(th1+th2), math.Cos(th1+th2), 0).Scale(0.28))
		parts = append(parts, Capsule(b, e, 0.04), Capsule(e, f, 0.032), Translate(Sphere(0.05), f))
	}
	return Union(parts...)
}

// lab: cúpula sobre una base, con una antena que gira.
func lab(lv int, t float64) SDF {
	c := V(0, -0.74, 0) // centro de la cúpula
	dome := Intersect(Sphere(0.55), Translate(Box(V(1, 1, 1)), V(0, 1, 0)))
	parts := []SDF{
		bldBase,
		Translate(Cylinder(0.62, 0.08), V(0, -0.82, 0)),
		Translate(dome, c),
		Capsule(V(0, -0.19, 0), V(0, 0.5, 0), 0.02),
		Translate(RotateY(Box(V(0.2, 0.015, 0.015)), t*2), V(0, 0.5, 0)),
		Translate(Sphere(0.04), V(0, 0.5, 0)),
	}
	pod := Bounded(Box(V(0.07, 0.06, 0.07)), 0.12)
	for i := range lv {
		a := float64(i) * 2 * math.Pi / bldCap
		parts = append(parts, Translate(pod, V(0.72*math.Cos(a), -0.78, 0.72*math.Sin(a))))
	}
	return Union(parts...)
}

// ferriteStore: contenedores apilados; más niveles, más columnas y más alturas.
func ferriteStore(lv int, t float64) SDF {
	cols := 2 + min(lv/3, 1)
	rows := 1 + lv/2
	box := Bounded(Box(V(0.26, 0.14, 0.4)), 0.5)
	var parts []SDF
	for c := range cols {
		x := (float64(c) - float64(cols-1)/2) * 0.56
		for r := range rows {
			parts = append(parts, Translate(box, V(x, -0.71+0.3*float64(r), 0)))
		}
	}
	return Union(append(parts, bldBase)...)
}

// siliconStore: bóveda acorazada con puerta circular y un volante que gira.
func siliconStore(lv int, t float64) SDF {
	parts := []SDF{
		bldBase,
		Translate(RoundBox(V(0.55, 0.5, 0.42), 0.1), V(0, -0.4, 0)),
		Translate(RotateX(Cylinder(0.26, 0.04), math.Pi/2), V(0, -0.4, 0.44)),
		Translate(RotateX(Torus(0.3, 0.03), math.Pi/2), V(0, -0.4, 0.46)),
	}
	spoke := Bounded(Box(V(0.24, 0.025, 0.03)), 0.3)
	for k := range 3 {
		a := t*0.8 + float64(k)*2*math.Pi/3
		parts = append(parts, Translate(RotateZ(spoke, a), V(0, -0.4, 0.48)))
	}
	stud := Bounded(Sphere(0.025), 0.03)
	for i := range min(lv, 6) {
		a := float64(i) * 2 * math.Pi / 6
		parts = append(parts, Translate(stud, V(0.37*math.Cos(a), -0.4+0.37*math.Sin(a), 0.44)))
	}
	return Union(parts...)
}

// plasmaTank: tanques esféricos y cilíndricos alternos sobre una tubería.
func plasmaTank(lv int, t float64) SDF {
	n := 1 + lv/2
	parts := []SDF{bldBase}
	if n > 1 { // una cápsula de longitud 0 da NaN
		parts = append(parts, Capsule(V(-0.2*float64(n-1), -0.7, 0), V(0.2*float64(n-1), -0.7, 0), 0.03))
	}
	for i := range n {
		x := (float64(i) - float64(n-1)/2) * 0.4
		if i%2 == 0 {
			parts = append(parts, Translate(Bounded(Sphere(0.2), 0.22), V(x, -0.45, 0)))
		} else {
			parts = append(parts, Translate(Cylinder(0.17, 0.3), V(x, -0.45, 0)))
		}
		parts = append(parts,
			Capsule(V(x, -0.7, 0), V(x, -0.6, 0), 0.03),
			Capsule(V(x, -0.2, 0), V(x, 0, 0), 0.03),
			Translate(Sphere(0.04), V(x, 0.02, 0)))
	}
	return Union(parts...)
}

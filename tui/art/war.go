package art

import "math"

// Modelos 3D de las defensas y la escena de batalla del M4. Como los edificios, las
// defensas se asientan sobre bldBase y giran despacio; las piezas repetidas van con
// Array o Radial, y las pequeñas, envueltas en Bounded.

// defR es el radio de la esfera envolvente de una defensa.
const defR = 1.0

// defModels son los modelos de defensa: dado el instante t, devuelven su SDF sobre
// la base (sin girar).
var defModels = map[string]func(t float64) SDF{
	"laser_turret":    laserTurret,
	"ion_cannon":      ionCannon,
	"gauss_cannon":    gaussCannon,
	"plasma_launcher": plasmaLauncher,
	"shield_dome":     shieldDome,
}

// Defense es el modelo 3D de la defensa id (laser_turret, ion_cannon, gauss_cannon,
// plasma_launcher, shield_dome). Name = "defense:" + id. Un id desconocido da un
// cilindro ("defense:?").
func Defense(id string) Scene {
	model, name := defCylinder, "defense:?"
	if m, ok := defModels[id]; ok {
		model, name = m, "defense:"+id
	}
	return Scene{
		Name:   name,
		Radius: defR,
		Build: func(t float64) SDF {
			return turn(Union(bldBase, model(t)), t)
		},
	}
}

// laserTurret: torreta baja con un cañón fino que oscila en elevación y en guiñada.
func laserTurret(t float64) SDF {
	mount := Translate(Bounded(Cylinder(0.2, 0.1), 0.23), V(0, -0.62, 0))
	head := Translate(Bounded(RoundBox(V(0.14, 0.1, 0.14), 0.03), 0.25), V(0, -0.44, 0))
	barrel := Bounded(RotateZ(Capsule(V(0, 0, 0), V(0.38, 0, 0), 0.03), 0.25*math.Sin(t*2)), 0.42)
	gun := RotateY(Union(head, Translate(barrel, V(0, -0.44, 0))), 0.6*math.Sin(t*0.9))
	return Union(mount, gun)
}

// ionCannon: emisor vertical con un anillo que pulsa alrededor de la boca.
func ionCannon(t float64) SDF {
	emitter := Translate(Bounded(Cylinder(0.08, 0.3), 0.32), V(0, -0.45, 0))
	pulse := 0.5 + 0.5*math.Sin(t*2.5)
	ring := Translate(Bounded(Torus(0.36+0.04*pulse, 0.05), 0.46), V(0, -0.2, 0))
	tip := Translate(Bounded(Sphere(0.05+0.02*pulse), 0.08), V(0, -0.12, 0))
	return Union(emitter, ring, tip)
}

// gauss: el cañón es un cilindro largo en X con anillos aceleradores repartidos.
func gaussCannon(t float64) SDF {
	mount := Translate(Bounded(Box(V(0.2, 0.12, 0.15)), 0.3), V(0, -0.66, 0))
	barrel := alongX(0.06, 0.5)
	ring := Bounded(RotateZ(Torus(0.1, 0.02), math.Pi/2), 0.13)
	rings := Array(ring, V(-0.4, 0, 0), V(0.13, 0, 0), [3]int{7, 1, 1})
	gun := RotateZ(Bounded(Union(barrel, rings), 0.56), 0.25*math.Sin(t*0.7))
	return Union(mount, Translate(gun, V(0, -0.35, 0)))
}

// plasmaLauncher: pesado. Un núcleo esférico que pulsa entre dos brazos, con un
// cañón grueso que sale por delante.
func plasmaLauncher(t float64) SDF {
	base := Translate(Bounded(RoundBox(V(0.4, 0.12, 0.4), 0.04), 0.6), V(0, -0.66, 0))
	pulse := 0.16 + 0.02*math.Sin(t*3)
	core := Translate(Bounded(Sphere(pulse), 0.2), V(0, -0.2, 0))
	cannon := Translate(Bounded(alongX(0.09, 0.3), 0.32), V(0.15, -0.2, 0))
	parts := []SDF{base, core, cannon}
	for _, s := range []float64{-1, 1} {
		arm := Capsule(V(0, -0.55, s*0.32), V(0, -0.2, s*0.1), 0.05)
		parts = append(parts, Bounded(arm, 0.7))
	}
	return Union(parts...)
}

// shieldDome: media esfera hueca sobre la base. Una ondulación recorre la superficie
// alrededor del eje Y.
func shieldDome(t float64) SDF {
	const cy = -0.8 // centro de la esfera: el corte en y = cy deja la media de arriba
	shell := Subtract(Sphere(0.75), Sphere(0.7))
	half := Translate(Box(V(1, 1, 1)), V(0, 1, 0))
	dome := Translate(Intersect(shell, half), V(0, cy, 0))
	wave := func(p Vec3) float64 {
		return 0.02 * math.Sin(4*math.Atan2(p.Z, p.X)-3*t)
	}
	return Displace(dome, 0.02, wave)
}

// defCylinder es el modelo de los ids desconocidos.
func defCylinder(float64) SDF {
	return Translate(Bounded(Cylinder(0.3, 0.35), 0.47), V(0, -0.5, 0))
}

// Battle es la escena de una batalla: dos formaciones enfrentadas en el eje X, el
// atacante a la izquierda y el defensor a la derecha, con trazas de disparo que
// cruzan el espacio entre ellos. Cada bando muestra una nave por unidad viva, hasta
// maxShips; con 0, no aparece. Name = "battle".
func Battle(att, def int) Scene {
	sc := Scene{
		Name:    "battle",
		Radius:  1.2,
		Accents: 0.03,
		Build: func(t float64) SDF {
			na, nd := clampShips(att), clampShips(def)
			// Un solo bando (el otro ya cayó): centrado y más grande, que es lo que queda.
			if na == 0 || nd == 0 {
				f := fleet(max(na, nd))
				if na == 0 {
					f = RotateY(f, math.Pi)
				}
				return RotateX(RotateY(Scale(f, 1.7), 0.3*math.Sin(t*0.35)), 0.35)
			}
			var parts []SDF
			if na > 0 {
				parts = append(parts, Translate(fleet(na), V(-battleGap, 0, 0)))
			}
			if nd > 0 {
				parts = append(parts, Translate(RotateY(fleet(nd), math.Pi), V(battleGap, 0, 0)))
			}
			if na > 0 && nd > 0 {
				parts = append(parts, Bounded(Union(traces(t)...), 0.4))
			}
			// La cámara se mece despacio alrededor de la batalla: una vuelta completa
			// taparía un bando detrás del otro.
			return RotateX(RotateY(Union(parts...), 0.3*math.Sin(t*0.35)), 0.35)
		},
	}
	sc.Fit.X, sc.Fit.Y = 0.95, 0.5
	return sc
}

// maxShips es el número de naves que se dibujan por bando, como mucho.
const maxShips = 6

// battleGap es la distancia de cada formación al centro (la franja de disparo).
const battleGap = 0.36

// shipL es la longitud de una nave en cuña; su proa mira a +X.
const shipL = 0.22

var shipWedge = wedge(shipL, 0.085, 0.07)

func clampShips(n int) int { return min(max(n, 0), maxShips) }

// wedge es una cuña: un triángulo en el plano XZ (proa en +X, alas en -X) extruido
// en Y. Es la intersección de tres semiespacios; sin raíces, y válida como cota.
func wedge(l, w, h float64) SDF {
	norm := hypot(w, 1.6*l)
	return func(p Vec3) float64 {
		back := -p.X - 0.6*l
		wing := (w*p.X + 1.6*l*math.Abs(p.Z) - w*l) / norm
		return max(back, wing, math.Abs(p.Y)-h)
	}
}

// fleet es una formación en V de n naves con la proa en +X: la nave 0 delante y
// el resto en filas detrás, alternando lados (impares a +Z). Cada punto solo mira
// las naves de su fila y de las dos vecinas, a ambos lados: una unión de las n
// costaba el doble por píxel.
func fleet(n int) SDF {
	const dx, dz = 0.14, 0.18
	return Bounded(func(p Vec3) float64 {
		d := math.Inf(1)
		// Filas cercanas, pero siempre de las que existen: fuera de la formación
		// cuentan las últimas (si no, la distancia sería infinita y el rayo se perdería).
		last := n / 2
		row := min(int(math.Round(math.Abs(p.Z)/dz)), last)
		for l := max(row-1, 0); l <= min(row+1, last); l++ {
			for _, side := range [2]float64{1, -1} {
				k := 0
				if l > 0 {
					k = 2 * l
					if side > 0 {
						k--
					}
				}
				if k >= n || (l == 0 && side < 0) {
					continue
				}
				d = min(d, shipWedge(p.Sub(V(-dx*float64(l), 0, side*dz*float64(l)))))
			}
		}
		return d
	}, 0.8)
}

// traces son un disparo de cada bando que cruza el espacio entre ellos, con medio
// ciclo de desfase. Cada uno es una cápsula fina.
func traces(t float64) []SDF {
	a, b := V(-battleGap+shipL, 0, 0), V(battleGap-shipL, 0, 0)
	return []SDF{
		streak(a, b, fract(t*0.9)),
		streak(b, a, fract(t*0.9+0.5)),
	}
}

// streak es una cápsula fina de longitud fija en la posición u (0 a 1) del trazo.
func streak(from, to Vec3, u float64) SDF {
	p := from.Lerp(to, u)
	d := to.Sub(from).Norm().Scale(0.06)
	return Capsule(p.Sub(d), p.Add(d), 0.025)
}

// fract es la parte fraccionaria de x, en [0, 1).
func fract(x float64) float64 { return x - math.Floor(x) }

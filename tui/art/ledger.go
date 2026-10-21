package art

import "math"

// Ledger es LEDGER-7, la IA contable: un ojo mecánico con iris y pupila, rodeado
// de anillos finos. Mira alrededor siguiendo una curva de Lissajous lenta. talk
// (0..1) dice que está hablando: la pupila pulsa, los anillos se separan y
// sube el parpadeo de acentos.
func Ledger(talk float64) Scene {
	talk = min(max(talk, 0), 1)
	return Scene{
		Name:    "ledger",
		Radius:  1.6,
		Accents: 0.02 + 0.1*talk,
		Build: func(t float64) SDF {
			// Pupila: pulsa rápido mientras habla, y en silencio tiene su tamaño fijo.
			pr := 0.2 + 0.04*talk*math.Sin(t*11)
			// Mirada: dos senos lentos con fases distintas (Lissajous).
			gx := 0.4 * math.Sin(0.31*t)
			gy := 0.5 * math.Sin(0.23*t+1.3)

			// Ojo: esfera con un iris (cilindro corto restado en la cara -Z, que
			// mira a cámara) y una pupila dentro. El aro del iris marca el borde.
			iris := Translate(RotateX(Cylinder(0.42, 0.3), math.Pi/2), V(0, 0, -0.8))
			rim := Translate(RotateX(Torus(0.42, 0.04), math.Pi/2), V(0, 0, -0.68))
			pupil := Translate(Bounded(Sphere(pr), pr*1.3), V(0, 0, -0.6))
			eye := Bounded(Union(Subtract(Sphere(0.8), iris), rim, pupil), 0.85)

			// Anillos finos en ejes distintos. Se separan del ojo al hablar.
			R := 1.35 + 0.1*talk
			ring := Torus(R, 0.045)
			rings := Bounded(Union(
				RotateX(ring, t*0.22),
				RotateZ(RotateX(ring, math.Pi/2), t*0.17),
				RotateZ(RotateX(ring, 0.6), t*0.13+1),
			), R+0.06)

			// Inclinación fija para que se vea el volumen; el ojo mira alrededor.
			return RotateX(Union(rings, RotateX(RotateY(eye, gy), gx)), 0.4)
		},
	}
}

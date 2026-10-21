package art

import "math"

// PlanetState es lo que el planeta del RESUMEN refleja del juego.
type PlanetState struct {
	Mines   int // suma de niveles de minas → más luces de extracción (acentos)
	Factory int // nivel de fábrica → módulos en órbita
	Grid    int // nivel del Nodo de la Red → grosor del anillo
}

// Planet es la filial: un planeta con relieve que gira, un anillo inclinado y
// módulos orbitando. Es la escena de referencia para escribir las demás.
func Planet(st PlanetState) Scene {
	mods := min(st.Factory, 4) + 1
	ring := 0.022 + 0.006*float64(min(st.Grid, 5))
	module := Bounded(RoundBox(V(0.1, 0.07, 0.07), 0.025), 0.14)
	ground := Displace(Sphere(1), 0.07, func(p Vec3) float64 { return 0.07 * Noise3(p.Scale(3)) })
	return Scene{
		Name:    "planet",
		Radius:  1.7,
		Accents: min(0.015+0.01*float64(st.Mines), 0.12),
		Build: func(t float64) SDF {
			// El cuerpo gira sobre su eje (inclinado); el anillo y los módulos, en
			// un plano inclinado distinto, para que se lea la profundidad.
			tilt := func(v Vec3) Vec3 { return v.RotX(0.45).RotZ(0.2) }
			parts := []SDF{
				RotateX(RotateY(ground, t*0.25), 0.35),
				RotateZ(RotateX(Torus(1.45, ring), 0.45), 0.2),
			}
			for i := range mods {
				a := t*0.6 + float64(i)*2*math.Pi/float64(mods)
				pos := tilt(V(math.Cos(a)*1.45, 0, math.Sin(a)*1.45))
				parts = append(parts, Translate(module, pos))
			}
			return Union(parts...)
		},
	}
}

package art

// Stubs del M4: W4 los sustituye por los modelos de verdad. Las firmas y los Name
// no cambian.

// Defense es el modelo 3D de la defensa id (laser_turret, ion_cannon,
// gauss_cannon, plasma_launcher, shield_dome). Name = "defense:" + id.
func Defense(id string) Scene {
	return Scene{Name: "defense:" + id, Radius: 0.8,
		Build: func(t float64) SDF { return turn(Cylinder(0.4, 0.4), t) }}
}

// Battle es la escena de una batalla: dos formaciones enfrentadas con trazas de
// disparo. att y def son las unidades vivas de cada bando (0..n); la escena las
// escala para que se note quién va perdiendo. Name = "battle".
func Battle(att, def int) Scene {
	return Scene{Name: "battle", Radius: 1,
		Build: func(t float64) SDF {
			return Union(Translate(Sphere(0.3), V(-0.6, 0, 0)), Translate(Sphere(0.3), V(0.6, 0, 0)))
		}}
}

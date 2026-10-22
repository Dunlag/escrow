package art

// CorpLogo es el logo 3D de una corporación rival para su ficha:
//   - htm (Halvorsen-Tessaly Mining): un asteroide tallado atravesado por un taladro.
//   - obs (Obsidian Mutual): un escudo de obsidiana facetado.
//   - kiru (Kiru Logistics): anillos de rutas con un contenedor en órbita.
//
// Un id desconocido da una esfera.
func CorpLogo(id string) Scene {
	// TODO(M5 W3)
	return Scene{
		Name:   "corp:" + id,
		Radius: 1,
		Build:  func(t float64) SDF { return Sphere(0.8) },
	}
}

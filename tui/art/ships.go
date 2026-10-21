package art

// TODO(W3): modelos de las 5 naves. Provisional: una cápsula, para que FLOTA
// (W2) compile mientras tanto. La firma es definitiva.

// Ship es el modelo 3D de la nave id (small_cargo, large_cargo, colony_ship,
// recycler, probe). Name = "ship:" + id.
func Ship(id string) Scene {
	return Scene{
		Name:   "ship:" + id,
		Radius: 1.2,
		Build: func(t float64) SDF {
			return RotateY(Capsule(V(-0.8, 0, 0), V(0.8, 0, 0), 0.3), t*0.4)
		},
	}
}

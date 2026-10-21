package art

import (
	"fmt"
	"math"
)

// Galaxia: un disco fino con 2 o 3 brazos en espiral logarítmica y un bulbo
// central achatado. Los 60 sistemas de la galaxia se reparten a lo largo de los
// brazos según su número; el sistema seleccionado lleva una esfera que pulsa y la
// filial propia (home), un toro.

const (
	galaxyR       = 1.3  // radio del disco
	galaxyCore    = 0.2  // radio donde nacen los brazos (a de la espiral)
	galaxyPitch   = 0.4  // b de la espiral: el ángulo del brazo es ln(r/a)/b
	galaxySystems = 60   // sistemas por galaxia (balance.json)
	galaxyTilt    = 0.5  // inclinación fija del disco (rad)
	galaxySpin    = 0.35 // velocidad de giro (rad/s de animación)
)

// Galaxy es la escena de la galaxia g vista desde el sistema sel. home es el
// sistema de tu filial, o 0 si está en otra galaxia (sin marcador).
func Galaxy(g, sel, home int) Scene {
	arms := 2 + g%2 // 3 brazos en las galaxias impares, 2 en las pares
	phase := 0.9 * float64(g)
	disc := galaxyDisc(arms)
	return Scene{
		Name:    fmt.Sprintf("galaxy:%d", g),
		Radius:  1.45,
		Accents: 0.04,
		Build: func(t float64) SDF {
			parts := []SDF{disc, galaxyBulge}
			if s := sel; s >= 1 && s <= galaxySystems {
				pos := systemPos(s, arms).Add(V(0, 0.14, 0))
				pulse := 0.05 + 0.015*math.Sin(t*4)
				parts = append(parts, Translate(Bounded(Sphere(pulse), 0.08), pos))
			}
			if s := home; s >= 1 && s <= galaxySystems {
				pos := systemPos(s, arms).Add(V(0, 0.14, 0))
				parts = append(parts, Translate(Bounded(Torus(0.09, 0.02), 0.12), pos))
			}
			// Giro sobre el eje del disco y la inclinación fija para que se lea el volumen.
			return RotateX(RotateY(Union(parts...), t*galaxySpin+phase), galaxyTilt)
		},
	}
}

// galaxyDisc es el disco con los brazos: sobresalen del plano y se estrechan en el
// centro. Es una cota inferior de la distancia (se multiplica por 0,8) para que el
// rayo no atraviese el borde de un brazo.
func galaxyDisc(arms int) SDF {
	return func(p Vec3) float64 {
		r := hypot(p.X, p.Z)
		da := armDist(r, math.Atan2(p.Z, p.X), arms)
		w := 0.04 + 0.12*r/galaxyR // los brazos se ensanchan hacia fuera
		on := max(0, 1-da/w)       // 1 dentro del brazo, 0 fuera
		dy := math.Abs(p.Y) - (0.015 + 0.16*on)
		return 0.8 * max(dy, r-galaxyR)
	}
}

// galaxyBulge es el bulbo central: una esfera de radio 0,34 estirada ×3 en Y.
// Dividir por 3 mantiene la cota inferior de la distancia.
func galaxyBulge(p Vec3) float64 {
	q := V(p.X, p.Y*3, p.Z)
	return (q.Len() - 0.34) / 3
}

// armDist es la distancia de arco de (r, θ) al brazo más cercano de una espiral
// logarítmica con arms brazos.
func armDist(r, th float64, arms int) float64 {
	per := 2 * math.Pi / float64(arms)
	x := th - math.Log(max(r, 0.02)/galaxyCore)/galaxyPitch
	x -= per * math.Round(x/per)
	return r * math.Abs(x)
}

// systemPos es el punto del plano del disco donde está el sistema s (1–60): el
// brazo es (s-1) mod arms y el radio crece con (s-1) div arms.
func systemPos(s, arms int) Vec3 {
	arm, k := (s-1)%arms, (s-1)/arms
	perArm := float64((galaxySystems + arms - 1) / arms)
	r := galaxyCore + (galaxyR-galaxyCore)*(float64(k)+0.5)/perArm
	th := math.Log(r/galaxyCore)/galaxyPitch + 2*math.Pi*float64(arm)/float64(arms)
	return V(r*math.Cos(th), 0, r*math.Sin(th))
}

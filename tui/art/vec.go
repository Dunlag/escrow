// Package art dibuja modelos 3D en la terminal: raymarching de SDF (funciones de
// distancia con signo) sobre una rejilla de 2×4 subpíxeles por celda (braille),
// con sombreado híbrido braille + glifos. Todo es puro y determinista: mismo
// (escena, t, tamaño) → mismas celdas.
package art

import "math"

// Vec3 es un vector 3D. Y es "arriba"; la cámara mira hacia +Z.
type Vec3 struct{ X, Y, Z float64 }

// V construye un Vec3.
func V(x, y, z float64) Vec3 { return Vec3{x, y, z} }

func (a Vec3) Add(b Vec3) Vec3             { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3             { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(k float64) Vec3        { return Vec3{a.X * k, a.Y * k, a.Z * k} }
func (a Vec3) Dot(b Vec3) float64          { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a Vec3) Len() float64                { return math.Sqrt(a.Dot(a)) }
func (a Vec3) Abs() Vec3                   { return Vec3{math.Abs(a.X), math.Abs(a.Y), math.Abs(a.Z)} }
func (a Vec3) Max(k float64) Vec3          { return Vec3{max(a.X, k), max(a.Y, k), max(a.Z, k)} }
func (a Vec3) MaxComp() float64            { return max(a.X, a.Y, a.Z) }
func (a Vec3) Mul(b Vec3) Vec3             { return Vec3{a.X * b.X, a.Y * b.Y, a.Z * b.Z} }
func (a Vec3) Lerp(b Vec3, t float64) Vec3 { return a.Add(b.Sub(a).Scale(t)) }

// Norm devuelve el vector unitario (o el cero si a es cero).
func (a Vec3) Norm() Vec3 {
	if l := a.Len(); l > 0 {
		return a.Scale(1 / l)
	}
	return a
}

// RotX, RotY y RotZ giran el vector ang radianes alrededor de cada eje.
func (a Vec3) RotX(ang float64) Vec3 {
	s, c := math.Sincos(ang)
	return Vec3{a.X, c*a.Y - s*a.Z, s*a.Y + c*a.Z}
}

func (a Vec3) RotY(ang float64) Vec3 {
	s, c := math.Sincos(ang)
	return Vec3{c*a.X + s*a.Z, a.Y, -s*a.X + c*a.Z}
}

func (a Vec3) RotZ(ang float64) Vec3 {
	s, c := math.Sincos(ang)
	return Vec3{c*a.X - s*a.Y, s*a.X + c*a.Y, a.Z}
}

package fx

import (
	"math"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestBar(t *testing.T) {
	for _, c := range []struct {
		p    float64
		w    int
		want string
	}{
		{0, 4, " ░░░"},
		{1, 4, "████"},
		{0.5, 4, "██ ░"},
		{0.5625, 4, "██▎░"}, // 0.5625·32 = 18 octavos → 2 llenas + 2/8
		{2, 3, "███"},       // se recorta a 1
		{-1, 3, " ░░"},      // se recorta a 0
		{0.5, 0, ""},
	} {
		got := Bar(c.p, c.w)
		if got != c.want {
			t.Errorf("Bar(%v,%d) = %q, quiero %q", c.p, c.w, got, c.want)
		}
		if c.w > 0 && utf8.RuneCountInString(got) != c.w {
			t.Errorf("Bar(%v,%d) mide %d runas", c.p, c.w, utf8.RuneCountInString(got))
		}
	}
}

func TestTypewriter(t *testing.T) {
	for _, c := range []struct {
		s          string
		frame, cps int
		want       string
	}{
		{"ñandú", 0, 30, ""},
		{"ñandú", -4, 30, ""},
		{"ñandú", 1, 30, "ñ"},
		{"ñandú", 2, 30, "ña"},
		{"ñandú", 4, 30, "ñand"},
		{"ñandú", 5, 30, "ñandú"},
		{"ñandú", 100, 30, "ñandú"},
		{"hola", 5, 0, ""},
		{"", 5, 30, ""},
	} {
		got := Typewriter(c.s, c.frame, c.cps)
		if got != c.want {
			t.Errorf("Typewriter(%q,%d,%d) = %q, quiero %q", c.s, c.frame, c.cps, got, c.want)
		}
	}

	// Progresivo: cada fotograma muestra igual o más, y siempre es prefijo de s.
	s := "Filial Kepler-4 perdida: ñu, mañana."
	prev := ""
	for f := 0; f <= 60; f++ {
		got := Typewriter(s, f, 40)
		if !strings.HasPrefix(s, got) || utf8.RuneCountInString(got) < utf8.RuneCountInString(prev) {
			t.Fatalf("frame %d: %q no es prefijo creciente de %q", f, got, s)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("frame %d: UTF-8 roto %q", f, got)
		}
		prev = got
	}
	if prev != s {
		t.Errorf("al final %q, quiero %q", prev, s)
	}
}

func TestGlitch(t *testing.T) {
	const text = "Filial Kepler-4\nimpacto −0,3 %"
	for _, c := range []struct {
		name      string
		intensity float64
		same      bool
	}{
		{"cero", 0, true},
		{"negativa", -1, true},
		{"uno", 1, false},
		{"media", 0.5, false},
	} {
		got := Glitch(text, c.intensity, 7)
		if same := got == text; same != c.same {
			t.Errorf("%s: igual=%v, quiero %v (%q)", c.name, same, c.same, got)
		}
		if got != Glitch(text, c.intensity, 7) {
			t.Errorf("%s: no es determinista", c.name)
		}
	}

	for _, seed := range []int64{0, 1, 42} {
		got := Glitch(text, 0.6, seed)
		lines, want := strings.Split(got, "\n"), strings.Split(text, "\n")
		if len(lines) != len(want) {
			t.Fatalf("seed %d: %d líneas, quiero %d", seed, len(lines), len(want))
		}
		for i := range want {
			if n, m := utf8.RuneCountInString(lines[i]), utf8.RuneCountInString(want[i]); n != m {
				t.Errorf("seed %d línea %d: %d runas, quiero %d", seed, i, n, m)
			}
		}
		// Espacios y saltos de línea no se tocan.
		for i, r := range []rune(text) {
			if unicode.IsSpace(r) && []rune(got)[i] != r {
				t.Errorf("seed %d: espacio %d alterado", seed, i)
			}
		}
	}
	if Glitch(text, 0.6, 1) == Glitch(text, 0.6, 2) {
		t.Error("semillas distintas dan lo mismo")
	}
}

func TestRoller(t *testing.T) {
	for _, c := range []struct {
		name   string
		start  float64
		target float64
	}{
		{"sube", 0, 100},
		{"baja", 500, 12},
		{"cero a cero", 0, 0},
		{"casi llegado", 99.8, 100},
	} {
		r := Roller{Pos: c.start}
		for f := 0; f < 60; f++ {
			v := r.Step(c.target)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("%s frame %d: valor %v", c.name, f, v)
			}
		}
		if d := math.Abs(r.Pos - c.target); d >= 0.005*math.Max(1, math.Abs(c.target-c.start)) {
			t.Errorf("%s: tras 60 fotogramas en %v, quiero %v", c.name, r.Pos, c.target)
		}
	}

	// El valor cero es usable: sin construir nada, el primer Step ya muestra algo.
	var z Roller
	if v := z.Step(10); v <= 0 || v >= 10 {
		t.Errorf("valor cero: primer paso en %v", v)
	}

	// Por debajo de 0,5 salta y para.
	r := Roller{Pos: 99.7, vel: 3}
	if v := r.Step(100); v != 100 || r.vel != 0 {
		t.Errorf("snap: pos %v vel %v", v, r.vel)
	}
}

func TestStarfieldSize(t *testing.T) {
	for _, c := range []struct{ w, h int }{{1, 1}, {10, 5}, {40, 12}, {80, 24}, {200, 60}} {
		for _, frame := range []int{0, 7, 123} {
			got := Starfield(c.w, c.h, frame, 99)
			lines := strings.Split(got, "\n")
			if len(lines) != c.h {
				t.Fatalf("%dx%d: %d líneas", c.w, c.h, len(lines))
			}
			for i, l := range lines {
				if n := utf8.RuneCountInString(l); n != c.w {
					t.Fatalf("%dx%d línea %d: %d runas", c.w, c.h, i, n)
				}
				for _, r := range l {
					if !strings.ContainsRune("·∙+* ", r) {
						t.Fatalf("%dx%d: runa inesperada %q", c.w, c.h, r)
					}
				}
			}
			if strings.HasSuffix(got, "\n") {
				t.Errorf("%dx%d: acaba en salto de línea", c.w, c.h)
			}
		}
	}
	for _, c := range []struct{ w, h int }{{0, 5}, {5, 0}, {-1, 3}, {3, -1}} {
		if got := Starfield(c.w, c.h, 0, 1); got != "" {
			t.Errorf("%dx%d: %q, quiero vacío", c.w, c.h, got)
		}
	}
}

func TestStarfieldDeterministic(t *testing.T) {
	a := Starfield(80, 24, 5, 42)
	if a != Starfield(80, 24, 5, 42) {
		t.Error("misma semilla y fotograma, distinto resultado")
	}
	if a == Starfield(80, 24, 5, 43) {
		t.Error("semillas distintas, mismo campo")
	}
}

func TestStarfieldMoves(t *testing.T) {
	// Parallax: las capas se desplazan cada 8, 4 y 2 fotogramas. Entre 0 y 1 nada se
	// mueve; en 2 se mueven las cercanas; en 8 se mueven las tres.
	for _, c := range []struct {
		frame int
		same  bool
	}{
		{1, true},
		{2, false},
		{8, false},
	} {
		got := Starfield(80, 24, c.frame, 42) == Starfield(80, 24, 0, 42)
		if got != c.same {
			t.Errorf("frame %d igual a 0 = %v, quiero %v", c.frame, got, c.same)
		}
	}
}

func TestStarfieldDensity(t *testing.T) {
	for _, c := range []struct{ w, h int }{{80, 24}, {200, 60}} {
		got := Starfield(c.w, c.h, 0, 3)
		stars := strings.Count(got, "·") + strings.Count(got, "∙") +
			strings.Count(got, "+") + strings.Count(got, "*")
		d := float64(stars) / float64(c.w*c.h)
		if d < 0.03 || d > 0.05 {
			t.Errorf("%dx%d: densidad %.3f fuera de 3–5 %%", c.w, c.h, d)
		}
	}
}

func BenchmarkStarfield(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Starfield(200, 60, i, 42)
	}
}

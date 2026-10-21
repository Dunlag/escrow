package fx

import (
	"testing"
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

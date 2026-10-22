package tui

import (
	"math"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// openMarket abre CORPORACIONES con el mercado abierto y devuelve su formulario.
func openMarket(t *testing.T, w, h int) (*Model, *marketForm) {
	t.Helper()
	m, _ := game(t)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.cur = len(m.screens) - 1
	c := m.screens[m.cur].(*corpsScreen)
	c.market.open = true
	return m, &c.market
}

// inner es la zona útil del panel (donde caen los clics relativos).
func inner(m *Model) rect {
	_, _, panel, _ := layout(m.w, m.h)
	return panel.inner()
}

// clickAt hace un clic en (x, y) relativo a la zona útil del panel.
func clickAt(m *Model, x, y int) {
	in := inner(m)
	m.Update(click(in.x+x, in.y+y))
}

func special(c rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: c} }

func typeDigits(m *Model, s string) {
	for _, r := range s {
		m.Update(key(string(r)))
	}
}

func TestMarketEscCloses(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	m.Update(special(tea.KeyEscape))
	if f.open {
		t.Fatal("esc no cierra el mercado")
	}
	if m.screens[m.cur].(*corpsScreen).capturing(m) {
		t.Fatal("cerrado el mercado, la pantalla sigue capturando teclas")
	}
}

func TestMarketCapturesDigitsNotScreens(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	m.Update(key("1")) // con el mercado abierto, "1" es una cifra y no cambia de pantalla
	if f.amt != 1 || m.cur != len(m.screens)-1 {
		t.Fatalf("amt %v, pantalla %d: el mercado no captura las teclas", f.amt, m.cur)
	}
}

func TestMarketTradeMovesResources(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	p := m.Planet()
	p.Res[engine.Ferrite] = 5000
	before := p.Res
	value, fee, _ := m.U.Market(m.U.Player(PlayerID))
	want := math.Floor(1000 * value[engine.Ferrite] / value[engine.Silicon] * (1 - fee))

	typeDigits(m, "1000")
	m.Update(special(tea.KeyEnter))

	if p.Res[engine.Ferrite] != before[engine.Ferrite]-1000 {
		t.Fatalf("Ferrita %v, quiero %v", p.Res[engine.Ferrite], before[engine.Ferrite]-1000)
	}
	if got := p.Res[engine.Silicon] - before[engine.Silicon]; got != want {
		t.Fatalf("recibido %v, quiero %v", got, want)
	}
	if f.amt != 0 {
		t.Fatalf("la cantidad no vuelve a 0: %v", f.amt)
	}
	if last := m.led.lines[len(m.led.lines)-1].text; !strings.Contains(last, "confirma el cambio") {
		t.Fatalf("sin frase de confirmación: %q", last)
	}
}

func TestMarketSameResourceSkips(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	m.Update(special(tea.KeyTab)) // campo: recurso que se entrega
	for range 4 {
		m.Update(special(tea.KeyRight))
		if g, tt := f.pair(); g == tt {
			t.Fatalf("mismo recurso en los dos lados: %d", g)
		}
	}
	m.Update(special(tea.KeyTab)) // campo: recurso que se recibe
	for range 4 {
		m.Update(special(tea.KeyLeft))
		if g, tt := f.pair(); g == tt {
			t.Fatalf("mismo recurso en los dos lados: %d", tt)
		}
	}
}

func TestMarketInsufficientFundsChangesNothing(t *testing.T) {
	m, _ := openMarket(t, 160, 45)
	p := m.Planet()
	before := p.Res
	n := len(m.led.lines)
	typeDigits(m, "999999999999")
	m.Update(special(tea.KeyEnter))
	if p.Res != before {
		t.Fatalf("con fondos insuficientes cambió: %v → %v", before, p.Res)
	}
	if len(m.led.lines) == n {
		t.Fatal("con fondos insuficientes no hay aviso")
	}
}

func TestMarketEmbargoRejects(t *testing.T) {
	m, _ := openMarket(t, 160, 45)
	kiru := m.U.Player("kiru")
	if kiru.Hostility == nil {
		kiru.Hostility = map[string]float64{}
	}
	kiru.Hostility[PlayerID] = 100

	p := m.Planet()
	before := p.Res
	typeDigits(m, "100")
	m.Update(special(tea.KeyEnter))

	if p.Res != before {
		t.Fatalf("con embargo cambió: %v → %v", before, p.Res)
	}
	if last := m.led.lines[len(m.led.lines)-1].text; !strings.Contains(last, "no comercia") {
		t.Fatalf("no avisa del embargo: %q", last)
	}
	if s := ansi.Strip(m.screens[m.cur].view(m, inner(m).w, inner(m).h)); !strings.Contains(s, "EMBARGO") {
		t.Fatal("la pantalla no muestra el embargo")
	}
}

func TestMarketMaxButtonAndBackspace(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	m.Update(key("m"))
	if want := math.Floor(m.Planet().Res[engine.Ferrite]); f.amt != want {
		t.Fatalf("m: %v, quiero %v", f.amt, want)
	}
	f.amt = 0
	typeDigits(m, "57")
	m.Update(special(tea.KeyBackspace))
	if f.amt != 5 {
		t.Fatalf("backspace: %v, quiero 5", f.amt)
	}
}

func TestMarketSwapKeyAndControl(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	m.Update(key("s"))
	if g, tt := f.pair(); g != engine.Silicon || tt != engine.Ferrite {
		t.Fatalf("tecla s: %d por %d", g, tt)
	}
	clickAt(m, rowSwapX+1, rowButton) // [⇄]
	if g, tt := f.pair(); g != engine.Ferrite || tt != engine.Silicon {
		t.Fatalf("[⇄]: %d por %d", g, tt)
	}
}

func TestMarketMouseFieldsAndButton(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	clickAt(m, 2, rowRecv) // campo de recibo
	if f.focus != fGet {
		t.Fatalf("clic en RECIBO: campo %d", f.focus)
	}
	p := m.Planet()
	p.Res[engine.Ferrite] = 5000
	before := p.Res
	typeDigits(m, "100")
	clickAt(m, 2, rowButton) // [ CAMBIAR ] ejecuta, como Enter
	if p.Res[engine.Ferrite] != before[engine.Ferrite]-100 || p.Res[engine.Silicon] <= before[engine.Silicon] {
		t.Fatalf("CAMBIAR no ejecutó el cambio: %v → %v", before, p.Res)
	}
}

func TestMarketViewerClicksAreNotActions(t *testing.T) {
	m, f := openMarket(t, 160, 45)
	lw, _ := splitViewer(inner(m).w)
	clickAt(m, lw+2, rowButton) // encima del visor 3D
	if g, _ := f.pair(); g != engine.Ferrite {
		t.Fatalf("un clic en el visor cambió el mercado: %d", g)
	}
}

func TestMarketFits(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 45}} {
		m, f := openMarket(t, sz[0], sz[1])
		typeDigits(m, "250")
		in := inner(m)
		fits(t, f.view(m, in.w, in.h), in.w, in.h)
	}
}

// TestDumpMarket dibuja el mercado a 160×45 y a 80×24 sin color: TUI_DUMP=1 go test -run DumpMarket -v ./tui
func TestDumpMarket(t *testing.T) {
	if os.Getenv("TUI_DUMP") == "" {
		t.Skip("TUI_DUMP=1 para ver el mercado")
	}
	for _, sz := range [][2]int{{160, 45}, {80, 24}} {
		m, _ := openMarket(t, sz[0], sz[1])
		typeDigits(m, "1500")
		t.Logf("%dx%d\n%s", sz[0], sz[1], ansi.Strip(m.View().Content))
	}
}

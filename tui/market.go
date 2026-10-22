package tui

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// kiruID es la franquicia de Kiru Logistics, la corporación del mercado.
const kiruID = "kiru"

// Campos del formulario, en orden de Tab.
const (
	fAmount = iota // cuánto se entrega
	fGive          // recurso que se entrega
	fGet           // recurso que se recibe
)

// Filas del formulario (relativas a la zona útil): los clics las usan.
const (
	rowFields = 10 // DOY: cantidad y recurso que se entrega
	rowRecv   = 11 // RECIBO: lo que se recibe y recurso
	rowButton = 12 // [ CAMBIAR ] y [⇄]
	rowSwapX  = 15 // columna donde empieza [⇄] en la fila de botones
)

// marketForm es el mercado de Kiru Logistics: "doy X de A → recibo Y de B" con
// los precios de engine.Market. Envía engine.CmdTrade. Esc lo cierra.
// Mientras está abierto quiere todas las teclas (capturing).
type marketForm struct {
	open  bool
	focus int     // campo activo (fAmount, fGive, fGet)
	amt   float64 // cantidad que se entrega
	give  int     // recurso que se entrega (ver pair)
	get   int     // recurso que se recibe
	set   bool    // give y get ya se han elegido; si no, Ferrita por Silicio
	scene viewer  // el logo 3D de Kiru
}

// pair devuelve los recursos elegidos (Ferrita por Silicio por defecto).
func (f *marketForm) pair() (int, int) {
	if !f.set {
		return engine.Ferrite, engine.Silicon
	}
	return f.give, f.get
}

func (f *marketForm) setPair(g, t int) { f.give, f.get, f.set = g, t, true }

// marketStep pasa al recurso siguiente (dir = ±1) sin repetir el otro lado.
func marketStep(r, dir, other int) int {
	r = (r + dir + 3) % 3
	if r == other {
		r = (r + dir + 3) % 3
	}
	return r
}

func (f *marketForm) update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		f.key(m, msg.String())
	case clickMsg:
		f.click(m, msg)
	}
	return nil
}

// key atiende una tecla. Con embargo se puede escribir igual (se ve en Dim): Enter
// lo rechaza el motor con ErrEmbargo, y así LEDGER-7 lo cuenta.
func (f *marketForm) key(m *Model, k string) {
	switch k {
	case "esc":
		f.open = false
		return
	case "enter":
		f.send(m)
		return
	case "tab", "down":
		f.focus = (f.focus + 1) % 3
		return
	case "shift+tab", "up":
		f.focus = (f.focus + 2) % 3
		return
	}
	g, t := f.pair()
	switch {
	case k == "left" || k == "right":
		dir := map[string]int{"left": -1, "right": 1}[k]
		switch f.focus {
		case fGive:
			f.setPair(marketStep(g, dir, t), t)
		case fGet:
			f.setPair(g, marketStep(t, dir, g))
		}
	case k == "backspace":
		f.amt = math.Floor(f.amt / 10)
	case k == "m":
		f.amt = math.Floor(m.Planet().Res[g])
		f.focus = fAmount
	case k == "s":
		f.setPair(t, g)
	case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
		if n := f.amt*10 + float64(k[0]-'0'); n <= 1e12 {
			f.amt = n
		}
		f.focus = fAmount
	}
}

// click: un clic en un campo lo enfoca (y en un recurso ya enfocado lo cambia);
// [ CAMBIAR ] ejecuta el cambio como Enter y [⇄] intercambia los lados. Los clics
// en el visor no son acciones.
func (f *marketForm) click(m *Model, c clickMsg) {
	_, _, panel, _ := layout(m.w, m.h)
	lw, _ := splitViewer(panel.inner().w)
	if c.X >= lw {
		return
	}
	g, t := f.pair()
	switch c.Y {
	case rowFields:
		if c.X < 24 {
			f.focus = fAmount
			return
		}
		if f.focus == fGive {
			f.setPair(marketStep(g, 1, t), t)
		}
		f.focus = fGive
	case rowRecv:
		if f.focus == fGet {
			f.setPair(g, marketStep(t, 1, g))
		}
		f.focus = fGet
	case rowButton:
		switch {
		case c.X < rowSwapX:
			f.send(m)
		case c.X < rowSwapX+3:
			f.setPair(t, g)
		}
	}
}

// send ejecuta el cambio. El resultado lo dice LEDGER-7; un fallo, sayErr (applyCmd).
func (f *marketForm) send(m *Model) {
	g, t := f.pair()
	value, fee, _ := m.U.Market(m.U.Player(PlayerID))
	got := math.Floor(f.amt * value[g] / value[t] * (1 - fee))
	err := m.applyCmd(engine.Command{Kind: engine.CmdTrade, Give: g, Get: t, Amount: f.amt})
	if err != nil {
		return
	}
	m.say(fmt.Sprintf("Kiru Logistics confirma el cambio: %s %s por %s %s. "+
		"La comisión ya iba incluida; Kiru siempre está encantada de servirle.",
		num(f.amt), resNames[g], num(got), resNames[t]))
	f.amt = 0
}

// exampleAmounts son las cantidades redondas de "CUÁNTO RECIBO".
var exampleAmounts = []float64{100, 1000, 10000, 100000, 1000000}

// view dibuja el mercado: la operación y los precios a la izquierda; las existencias
// de Kiru, bajo el visor.
func (f *marketForm) view(m *Model, w, h int) string {
	lw, vw := splitViewer(w)
	body := strings.Join(fit(f.body(m, lw, h), lw, h), "\n")
	return withViewerPanel(m, &f.scene, body, art.CorpLogo(kiruID), "run.corp(kiru)", f.panel(m, vw), w, h)
}

// body son las líneas de la columna de datos del mercado, w celdas de ancho.
func (f *marketForm) body(m *Model, w, h int) []string {
	th := m.th()
	kiru := m.U.Player(kiruID)
	value, fee, embargo := m.U.Market(m.U.Player(PlayerID))
	g, t := f.pair()
	got := math.Floor(f.amt * value[g] / value[t] * (1 - fee))
	p := m.Planet()

	// Filas fijas (ver rowFields…): con 16 líneas caben en 80×24.
	var b []string
	b = append(b, fg(th.Accent).Bold(true).Render("MERCADO · Kiru Logistics"))
	b = append(b, fg(th.Dim).Render("Comisión "+pctES(fee)+" · relación ")+kiruRelation(m, kiru))
	banner := ""
	if embargo {
		banner = fg(th.Bad).Bold(true).Reverse(true).Render(" EMBARGO · KIRU NO COMERCIA CON SU FRANQUICIA ")
	}
	b = append(b, banner)

	b = append(b, fg(th.Accent2).Bold(true).Render("PRECIOS · por 1000 entregados, con comisión"))
	head := "  " + cell(fg(th.Dim).Render("entregas ↓"), 12)
	for j := range resAbbr {
		head += cell(fg(th.Dim).Render(resAbbr[j]), 12)
	}
	b = append(b, head)
	for i := range resAbbr {
		row := "  " + cell(fg(th.Fg).Render(resAbbr[i]), 12)
		for j := range resAbbr {
			s := "—"
			if i != j {
				s = num(math.Floor(1000 * value[i] / value[j] * (1 - fee)))
			}
			st := fg(th.Fg)
			if i == g && j == t {
				st = fg(th.Accent).Bold(true)
			}
			row += cell(st.Render(s), 12)
		}
		b = append(b, row)
	}

	b = append(b, "", fg(th.Accent2).Bold(true).Render("OPERACIÓN")+
		fg(th.Dim).Render(fmt.Sprintf("  valor por 1000: FE %s · SQ %s · PL %s",
			num(value[0]*1000), num(value[1]*1000), num(value[2]*1000))))

	// Campos: el enfocado va en Accent; con embargo, todo en Dim.
	field := func(id int, text string) string {
		st := fg(th.Fg)
		switch {
		case embargo:
			st = fg(th.Dim)
		case f.focus == id:
			st = fg(th.Accent).Bold(true)
		}
		return st.Render(text)
	}
	b = append(b, "  DOY     "+
		field(fAmount, "["+cell(num(f.amt), 12)+"]")+
		fg(th.Dim).Render(" de  ")+
		field(fGive, "‹ "+cell(resNames[g], 16)+" ›"))
	b = append(b, "  RECIBO  "+
		fg(th.Good).Render("≈ "+cell(num(got), 12))+"  "+
		fg(th.Dim).Render(" de  ")+
		field(fGet, "‹ "+cell(resNames[t], 16)+" ›"))
	b = append(b, "  "+fg(th.Accent2).Bold(true).Render("[ CAMBIAR ]")+"  "+
		fg(th.Accent2).Render("[⇄]")+
		fg(th.Dim).Render(" s invierte · tab campo · ←→ recurso · m máx"))
	b = append(b, "")

	if p != nil {
		b = append(b, fg(th.Dim).Render("Tus existencias en "+p.Name+": "+resStockES(p.Res)))
	}
	kr := kiruStock(m)
	b = append(b, fg(th.Dim).Render("Existencias de Kiru: "+resStockES(kr)))

	// Cuánto recibe por cantidades redondas, con el par elegido y la comisión de ahora.
	b = append(b, "", fg(th.Accent2).Bold(true).Render("CUÁNTO RECIBO · "+resAbbr[g]+" por "+resAbbr[t]))
	for _, a := range exampleAmounts {
		r := math.Floor(a * value[g] / value[t] * (1 - fee))
		b = append(b, fg(th.Dim).Render(cell(num(a)+" "+resAbbr[g], 14)+"→ ")+fg(th.Fg).Render(num(r)+" "+resAbbr[t]))
	}

	// Lo que sobra de altura: las filiales de Kiru, de donde paga cada cambio. La guía
	// de precios va al final, para no dejar huecos bajo los datos.
	var depots []string
	for _, k := range m.U.PlanetsOf(kiruID) {
		depots = append(depots, fg(th.Dim).Render(fmt.Sprintf("%s  %s  %s", k.Name, k.Coords, resStockES(k.Res))))
	}
	guide := marketGuide(th, w)
	b = fill(th, b, h-len(guide), "FILIALES DE KIRU · de dónde paga", depots)
	return appendUpTo(b, h, guide)
}

// marketGuide explica cómo se fijan los precios, con las cifras de engine.Market.
func marketGuide(th Theme, w int) []string {
	paras := []string{
		"Kiru valora cada recurso por lo que le falta: con poca existencia lo paga mejor, hasta un 25 % más; con mucha, peor, hasta un 20 % menos.",
		"La comisión es el 5 % más un 1 % por cada 4 puntos de rencor. Con rencor de 80 o más, Kiru no comercia con su franquicia.",
		"Los precios de la tabla ya llevan la comisión. Usted entrega desde su filial; Kiru paga desde la suya con más existencias del recurso que usted recibe.",
		"Las existencias de Kiru bajan con cada cambio: si no le queda con qué pagar, el cambio se rechaza.",
	}
	out := []string{"", fg(th.Accent2).Bold(true).Render("CÓMO SE FIJAN LOS PRECIOS")}
	for _, p := range paras {
		for _, l := range wrapText(p, w) {
			out = append(out, fg(th.Dim).Render(l))
		}
	}
	return out
}

// panel va bajo el visor: las existencias de Kiru por recurso, con barras frente al
// mayor de los tres, y la comisión que cobra ahora.
func (f *marketForm) panel(m *Model, w int) []string {
	th := m.th()
	kr := kiruStock(m)
	_, fee, _ := m.U.Market(m.U.Player(PlayerID))
	top := max(kr[0], kr[1], kr[2])
	bw := max(w-17-1-10, 4)
	lines := []string{fg(th.Accent2).Bold(true).Render("EXISTENCIAS DE KIRU")}
	for i := range kr {
		p := 0.0
		if top > 0 {
			p = kr[i] / top
		}
		lines = append(lines, fg(th.Dim).Render(cell(resNames[i], 17))+fg(th.Accent2).Render(fx.Bar(p, bw))+" "+
			fg(th.Fg).Render(cellR(num(kr[i]), 10)))
	}
	lines = append(lines, "")
	for _, l := range wrapText("Comisión "+pctES(fee)+" · 5 % base y 1 % por cada 4 de rencor", w) {
		lines = append(lines, fg(th.Dim).Render(l))
	}
	return lines
}

// kiruStock suma las existencias de todas las filiales de Kiru.
func kiruStock(m *Model) engine.Resources {
	var kr engine.Resources
	for _, k := range m.U.PlanetsOf(kiruID) {
		for i := range kr {
			kr[i] += k.Res[i]
		}
	}
	return kr
}

// kiruRelation dice cómo le cae la franquicia a Kiru, con su rencor.
func kiruRelation(m *Model, kiru *engine.Player) string {
	th := m.th()
	if kiru == nil {
		return fg(th.Dim).Render("—")
	}
	h := engine.Hostility(kiru, PlayerID)
	label, st := "cordial", fg(th.Good)
	switch {
	case h >= 80:
		label, st = "hostil", fg(th.Bad).Bold(true)
	case h >= 50:
		label, st = "tensa", fg(th.Bad)
	case h >= 25:
		label, st = "fría", fg(th.Warn)
	}
	return st.Render(fmt.Sprintf("%s (rencor %s / 100)", label, num(h)))
}

// resStockES formatea las existencias de un recurso por cada tipo.
func resStockES(r engine.Resources) string {
	return fmt.Sprintf("FE %s · SQ %s · PL %s", num(r[0]), num(r[1]), num(r[2]))
}

// pctES formatea una fracción como porcentaje al estilo español: 5,0 %.
func pctES(f float64) string {
	return strings.Replace(fmt.Sprintf("%.1f %%", f*100), ".", ",", 1)
}

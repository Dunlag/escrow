package tui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// Secciones de FLOTA. Se alternan con a, d, s y v.
const (
	secYard    = iota // ASTILLERO
	secDefense        // DEFENSA
	secSend           // ENVIAR
	secFlight         // EN VUELO
)

var (
	secNames = [4]string{"ASTILLERO", "DEFENSA", "ENVIAR", "EN VUELO"}
	secKeys  = [4]string{"a", "d", "s", "v"}
)

// Campos del formulario ENVIAR. Las filas de naves van primero (una por tipo
// disponible en la filial); después, estos.
const (
	fShip = iota
	fDest
	fMission
	fSpeed
	fCargo // tres filas: Ferrita, Silicio cuántico y Plasma
	fConfirm
)

var missionNames = map[string]string{
	engine.MissionTransport: "Transporte",
	engine.MissionDeploy:    "Despliegue",
	engine.MissionColonize:  "Colonización",
	engine.MissionRecycle:   "Reestructuración",
	engine.MissionSpy:       "Due diligence",
	engine.MissionAttack:    "Adquisición hostil",
}

// fleetEvents son los eventos de flota que van al historial de ENVIAR y EN VUELO.
var fleetEvents = []string{engine.EvDelivered, engine.EvDeployed, engine.EvColonized, engine.EvNoLicense,
	engine.EvOccupied, engine.EvRecycled, engine.EvReport, engine.EvReturned}

// fleetScreen es FLOTA: astillero, envío de flotas y flotas en vuelo.
type fleetScreen struct {
	sec    int  // secYard, secDefense, secSend o secFlight
	ready  bool // formulario inicializado
	typing bool // el siguiente dígito amplía el valor en vez de reemplazarlo
	free   bool // Esc o Enter soltaron el foco numérico hasta el siguiente movimiento
	yard   yardForm
	dfn    yardForm // DEFENSA: cursor y cantidad propios; la cola es la del astillero
	send   sendForm
	fl     flightList
	art    viewer
}

type yardForm struct{ cur, count, top int } // nave enfocada en el astillero, cuántas construir y la primera de la lista que se ve

type sendForm struct {
	focus   int // campo enfocado (ver fieldAt)
	seg     int // segmento del destino enfocado: 0 = G, 1 = S, 2 = P
	to      engine.Coords
	mission string // la preferida; se ajusta a las válidas para el destino
	speed   int
	cargo   engine.Resources
	ships   map[string]int
	shipID  string // última nave enfocada: la que muestra el visor
}

type flightList struct{ cur, top int }

// sendPlan es el resumen en vivo del formulario ENVIAR.
type sendPlan struct {
	ships   map[string]int
	mission string
	valid   []string
	dist    float64
	dur     time.Duration
	fuel    float64
	cap     float64
	missing []string
}

func (*fleetScreen) title() string { return "FLOTA" }

func (s *fleetScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	s.sync(m)
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		s.key(m, msg.String())
	case clickMsg:
		s.click(m, msg)
	}
	return nil
}

// capturing: con el foco en un número, FLOTA quiere todas las teclas (1-7, [ ], tab, q).
// Esc o Enter lo sueltan (ver keyCapturer en app.go).
func (s *fleetScreen) capturing(m *Model) bool {
	s.sync(m) // puede que aún no se haya dibujado tras abrirse con un borrador
	return s.focusNumeric(m)
}

// focusNumeric dice si el foco está en algo que recibe dígitos: la cantidad del
// astillero o un campo numérico de ENVIAR.
func (s *fleetScreen) focusNumeric(m *Model) bool {
	if s.free {
		return false
	}
	switch s.sec {
	case secYard, secDefense:
		return true
	case secSend:
		kind, _ := fieldAt(len(s.avail(m)), s.send.focus)
		return numeric(kind)
	}
	return false
}

func (s *fleetScreen) view(m *Model, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	s.sync(m)
	lw, vw, sc, label := s.split(m, w)
	below := s.below(m, w, h) // nil si no hay visor o no caben las filas del panel
	lines := append([]string{s.tabs(m)}, s.body(m, lw, h-1, below != nil)...)
	body := strings.Join(fit(lines, lw, h), "\n")
	if vw == 0 {
		return body
	}
	return withViewerPanel(m, &s.art, body, sc, label, below, w, h)
}

// panelOn dice si el panel de datos cabe bajo el visor en un panel de w×h (ver
// withViewerPanel): con visor y al menos 4 filas libres.
func (s *fleetScreen) panelOn(m *Model, w, h int) bool {
	_, vw, _, _ := s.split(m, w)
	return vw > 0 && h-min(h, vw/2) >= 4
}

// below es el panel de datos bajo el visor: la ficha de lo elegido en la sección
// (nave, defensa, manifiesto o flota). nil si no hay panel.
func (s *fleetScreen) below(m *Model, w, h int) []string {
	if !s.panelOn(m, w, h) {
		return nil
	}
	_, vw, _, _ := s.split(m, w)
	budget := h - min(h, vw/2)
	switch s.sec {
	case secYard, secDefense:
		return itemInfo(m, s.buySel(), vw, budget, true)
	case secSend:
		return s.sendBelow(m, s.plan(m), vw, budget)
	}
	return s.flightBelow(m, vw, budget)
}

// sync prepara el formulario la primera vez y consume el borrador que deja GALAXIA.
func (s *fleetScreen) sync(m *Model) {
	if !s.ready {
		s.ready = true
		s.yard.count, s.dfn.count = 1, 1
		s.send = sendForm{to: m.Planet().Coords, mission: engine.MissionTransport, speed: 100,
			ships: map[string]int{}}
	}
	if d := m.draft; d != nil {
		s.sec = secSend
		s.send.to, s.send.mission, s.send.seg, s.send.focus = d.To, d.Mission, 0, 0
		m.draft = nil
	}
}

// split reparte el ancho w entre el cuerpo (lw) y el visor (vw; 0 = sin visor).
func (s *fleetScreen) split(m *Model, w int) (lw, vw int, sc art.Scene, label string) {
	sc, label, ok := s.scene(m)
	if !ok {
		return w, 0, sc, label
	}
	lw, vw = splitViewer(w)
	return lw, vw, sc, label
}

// scene es el modelo 3D de la nave seleccionada en la sección activa.
func (s *fleetScreen) scene(m *Model) (art.Scene, string, bool) {
	p := m.Planet()
	switch s.sec {
	case secYard:
		id := engine.Data.Ships[clampi(s.yard.cur, 0, len(engine.Data.Ships)-1)].ID
		return art.Ship(id), fmt.Sprintf("run.%s(x%d)", id, p.Ships[id]), true
	case secDefense:
		id := engine.Data.Defenses[clampi(s.dfn.cur, 0, len(engine.Data.Defenses)-1)].ID
		return art.Defense(id), "run.defense(" + id + ")", true
	case secSend:
		avail := s.avail(m)
		if len(avail) == 0 {
			return art.Scene{}, "", false
		}
		id := s.send.shipID
		if !slices.Contains(avail, id) {
			id = avail[0]
		}
		return art.Ship(id), fmt.Sprintf("run.%s(x%d)", id, s.send.ships[id]), true
	}
	fs := s.flights(m)
	if len(fs) == 0 {
		return art.Scene{}, "", false
	}
	f := fs[clampi(s.fl.cur, 0, len(fs)-1)]
	id := bigShip(f.Ships)
	if id == "" {
		return art.Scene{}, "", false
	}
	return art.Ship(id), fmt.Sprintf("run.%s(x%d)", id, f.Ships[id]), true
}

// body dibuja la sección activa en w×h (sin la barra de pestañas). Con panel, la ficha
// de lo elegido va bajo el visor y no se repite aquí.
func (s *fleetScreen) body(m *Model, w, h int, panel bool) []string {
	switch s.sec {
	case secYard, secDefense:
		return s.buyBody(m, w, h, panel)
	case secSend:
		return s.sendBody(m, w, h)
	}
	return s.flightBody(m, w, h)
}

// tabs dibuja la barra de pestañas; la activa va en negativo.
func (s *fleetScreen) tabs(m *Model) string {
	th := m.th()
	var b strings.Builder
	for i := range secNames {
		if i == s.sec {
			b.WriteString(lipgloss.NewStyle().Foreground(th.Bg).Background(th.Accent).Bold(true).Render(tabLabel(i)))
		} else {
			b.WriteString(fg(th.Dim).Render(tabLabel(i)))
		}
		b.WriteString(" ")
	}
	return b.String()
}

func tabLabel(i int) string { return " " + secKeys[i] + " " + secNames[i] + " " }

// tabAt dice qué pestaña cae en la columna x.
func tabAt(x int) (int, bool) {
	at := 0
	for i := range secNames {
		wd := lipgloss.Width(tabLabel(i)) + 1
		if x >= at && x < at+wd {
			return i, true
		}
		at += wd
	}
	return 0, false
}

// ---- ASTILLERO y DEFENSA ----

// wideShipW es el ancho del cuerpo desde el que ASTILLERO pone ataque, escudo y casco
// en la fila. Si no cabe, van en el detalle de la nave elegida.
const wideShipW = 84

// buyItems son las naves (ASTILLERO) o las defensas (DEFENSA) que se encargan.
func buyItems(sec int) []engine.ItemDef {
	if sec == secDefense {
		return engine.Data.Defenses
	}
	return engine.Data.Ships
}

// buyForm es el cursor y la cantidad de la sección de compra activa.
func (s *fleetScreen) buyForm() *yardForm {
	if s.sec == secDefense {
		return &s.dfn
	}
	return &s.yard
}

// isDefenseName dice si name es el de una defensa (EvShipsBuilt lleva el nombre).
func isDefenseName(name string) bool {
	for _, d := range engine.Data.Defenses {
		if d.Name == name {
			return true
		}
	}
	return false
}

// buyChrome son las líneas fijas de ASTILLERO y DEFENSA antes de la lista: la cola (2),
// la cantidad (1) y la cabecera de la tabla (1).
const buyChrome = 4

// buySel es el ítem enfocado en la sección de compra activa.
func (s *fleetScreen) buySel() engine.ItemDef {
	items := buyItems(s.sec)
	return items[clampi(s.buyForm().cur, 0, len(items)-1)]
}

// buyRowH son las líneas de cada ítem de la lista: con panel, tres (la tercera dice para
// qué sirve, y así la columna se llena); sin él, dos (la ficha va debajo de la lista).
func buyRowH(panel bool) int {
	if panel {
		return 3
	}
	return 2
}

// buyLayout dice cuántos ítems caben en la lista de un cuerpo de w×h y qué ficha va en
// la columna debajo de ella. Con panel, la ficha va bajo el visor; sin él, en la columna,
// con sitio para dos ítems como mínimo.
func (s *fleetScreen) buyLayout(m *Model, w, h int, panel bool) (vis int, info []string) {
	room := h - buyChrome - 1 // la última línea son las teclas
	if !panel {
		info = itemInfo(m, s.buySel(), w, max(room-2*buyRowH(false), 0), false)
		room -= len(info)
	}
	return max(room/buyRowH(panel), 1), info
}

// buyVis son las filas de la lista que caben en la pantalla actual (para el cursor y el ratón).
func (s *fleetScreen) buyVis(m *Model) int {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _, _, _ := s.split(m, in.w)
	vis, _ := s.buyLayout(m, lw, in.h-1, s.panelOn(m, in.w, in.h))
	return vis
}

// buyBody dibuja ASTILLERO o DEFENSA: la cola (compartida, p.Yard), la cantidad, la lista
// (con scroll, para que el cursor siempre se vea), las teclas y, si no hay panel, la
// ficha del ítem elegido. El historial ocupa lo que sobre.
func (s *fleetScreen) buyBody(m *Model, w, h int, panel bool) []string {
	th := m.th()
	p := m.Planet()
	def := s.sec == secDefense
	items := buyItems(s.sec)
	y := s.buyForm()
	y.cur = clampi(y.cur, 0, len(items)-1)
	sel := items[y.cur]
	vis, info := s.buyLayout(m, w, h, panel)
	y.top = scrollTop(y.cur, y.top, len(items), vis)

	cola, idle := "COLA", "COLA · astillero libre: ninguna nave en cola"
	if def {
		cola, idle = "COLA compartida con ASTILLERO", "COLA compartida con ASTILLERO · libre"
	}
	var top []string
	if j := p.Yard; j != nil {
		unit := m.U.Duration(p, j.Item, 1)
		left := max(j.End.Sub(m.U.Now), 0)
		prog := 1 - float64(left)/float64(unit)
		top = append(top,
			fg(th.Fg).Render(fmt.Sprintf("%s · %s · faltan %d", cola, shipName(j.Item), j.Count)),
			fg(th.Accent2).Render(fx.Bar(prog, 16))+" "+fg(th.Fg).Render("siguiente en "+dur(left)))
	} else {
		top = append(top, fg(th.Dim).Render(idle), "")
	}

	unit := m.U.Duration(p, sel.ID, 1)
	top = append(top, fmt.Sprintf("Cantidad %s  coste %s  tiempo %s",
		fg(th.Accent).Bold(true).Render("‹ "+num(float64(y.count))+" ›"),
		costStr(th, scaleRes(engine.Cost(sel.ID, 1), y.count), p.Res),
		dur(unit*time.Duration(y.count))))

	top = append(top, fg(th.Dim).Render(s.buyHead(w)))
	for i := y.top; i < min(y.top+vis, len(items)); i++ {
		top = append(top, s.buyRow(m, i == y.cur, items[i], w, panel)...)
	}
	top = append(top, fg(th.Dim).Render("↵ construir · ↑↓ elegir · 0-9 +/- cantidad · esc libera"))
	top = append(top, info...)

	title, built := "HISTORIAL DEL ASTILLERO", func(name string) bool { return !isDefenseName(name) }
	if def {
		title, built = "HISTORIAL DE DEFENSAS", isDefenseName
	}
	hist := history(m, func(ev engine.Event) bool {
		return ev.Kind == engine.EvShipsBuilt && ev.Coords == p.Coords && built(ev.Detail)
	})
	return fill(th, top, h, title, hist)
}

// buyHead es la cabecera de la tabla de compra.
func (s *fleetScreen) buyHead(w int) string {
	if s.sec == secDefense {
		return "  " + cell("DEFENSA", 16) + " " + cell("EN", 4) + " " + cell("ATQ", 7) + " " +
			cell("ESC", 7) + " " + cell("CASCO", 7) + " TIEMPO/U"
	}
	head := "  " + cell("NAVE", 18) + " " + cell("EN", 5) + " " + cell("VEL", 9) + " " + cell("CARGA", 8) + " TIEMPO/U"
	if w >= wideShipW {
		head += " " + cell("ATQ", 7) + " " + cell("ESC", 7) + " CASCO"
	}
	return head
}

// buyRow son las líneas de un ítem: la fila (cuántos hay, stats y tiempo), el coste con
// si cumple los requisitos y, con panel, para qué sirve.
func (s *fleetScreen) buyRow(m *Model, sel bool, d engine.ItemDef, w int, panel bool) []string {
	th := m.th()
	p, pl := m.Planet(), m.U.Player(PlayerID)
	cur, name := "  ", fg(th.Fg)
	if sel {
		cur, name = fg(th.Accent).Bold(true).Render("▸ "), fg(th.Accent).Bold(true)
	}
	st, _ := engine.Def(d.ID)
	var row string
	if s.sec == secDefense {
		row = cur + cell(name.Render(d.Name), 16) + " " + cell(num(float64(p.Defense[d.ID])), 4) + " " +
			cell(num(st.Attack), 7) + " " + cell(num(st.Shield), 7) + " " + cell(num(st.Hull), 7) + " " +
			dur(m.U.Duration(p, d.ID, 1))
	} else {
		row = cur + cell(name.Render(d.Name), 18) + " " +
			cell(num(float64(p.Ships[d.ID])), 5) + " " +
			cell(speedStr(engine.ShipSpeed(pl, d.ID)), 9) + " " +
			cell(num(d.Cargo), 8) + " " + dur(m.U.Duration(p, d.ID, 1))
		if w >= wideShipW {
			row += " " + cell(num(st.Attack), 7) + " " + cell(num(st.Shield), 7) + " " + num(st.Hull)
		}
	}
	// La segunda línea es corta: lo que pide cada ítem va completo en la ficha.
	req := fg(th.Good).Render("✓ listo")
	if len(engine.Missing(pl, p, d.ID)) > 0 {
		req = fg(th.Bad).Render("✗ faltan requisitos")
	}
	if d.Max > 0 {
		req = fg(th.Accent2).Render(fmt.Sprintf("máx. %d · ", d.Max)) + req
	}
	out := []string{row, "    " + costStr(th, engine.Cost(d.ID, 1), p.Res) + "  " + req}
	if panel {
		use := "—"
		if pur := itemPurposes(d, true); len(pur) > 0 {
			use = strings.Join(pur, " · ")
		}
		out = append(out, "    "+fg(th.Dim).Render(use))
	}
	return out
}

// itemPurposes dice para qué sirve un ítem, a partir de sus datos. Compacto (para la
// lista): el fuego rápido cuenta los objetivos en vez de nombrarlos.
func itemPurposes(d engine.ItemDef, compact bool) []string {
	var out []string
	switch ids := byName(d.Rapidfire); {
	case len(ids) == 1 && !compact:
		out = append(out, fmt.Sprintf("fuego rápido contra %s (×%d)", defName(ids[0]), d.Rapidfire[ids[0]]))
	case len(ids) == 1:
		out = append(out, "fuego rápido contra "+defName(ids[0]))
	case len(ids) > 1 && compact:
		out = append(out, fmt.Sprintf("fuego rápido contra %d tipos", len(ids)))
	case len(ids) > 1:
		var targets []string
		for _, id := range ids {
			targets = append(targets, fmt.Sprintf("%s (×%d)", defName(id), d.Rapidfire[id]))
		}
		out = append(out, "fuego rápido contra "+strings.Join(targets, ", "))
	}
	if d.Cargo > 0 {
		out = append(out, "carga "+num(d.Cargo))
	}
	if d.Max > 0 {
		out = append(out, fmt.Sprintf("máx. %d por filial", d.Max))
	}
	return out
}

// itemInfo es la ficha de un ítem en w columnas, como mucho budget líneas: stats,
// propulsión, para qué sirve, requisitos y la descripción. Cada bloque se parte en
// líneas; un bloque que no cabe entero se deja fuera, para que ningún texto acabe cortado.
func itemInfo(m *Model, d engine.ItemDef, w, budget int, title bool) []string {
	th := m.th()
	p, pl := m.Planet(), m.U.Player(PlayerID)
	st, _ := engine.Def(d.ID)
	var blocks [][]string
	if title {
		blocks = append(blocks, wrapText(fg(th.Accent).Bold(true), d.Name, w))
	}
	stats := fmt.Sprintf("ATQ %s · ESC %s · CASCO %s", num(st.Attack), num(st.Shield), num(st.Hull))
	if d.Speed > 0 {
		stats += fmt.Sprintf(" · VEL %s · plasma base %s", speedStr(engine.ShipSpeed(pl, d.ID)), num(d.Fuel))
	}
	blocks = append(blocks, wrapText(fg(th.Dim), stats, w))
	if d.Drive != "" {
		drive, _ := engine.Def(d.Drive)
		blocks = append(blocks, wrapText(fg(th.Dim), fmt.Sprintf("Propulsión: %s nv %d", drive.Name, pl.Research[d.Drive]), w))
	}
	if pur := itemPurposes(d, false); len(pur) > 0 {
		blocks = append(blocks, wrapText(fg(th.Fg), "Sirve para: "+strings.Join(pur, " · "), w))
	}
	req := wrapText(fg(th.Dim), "requisitos cumplidos", w)
	if miss := engine.Missing(pl, p, d.ID); len(miss) > 0 {
		req = wrapText(fg(th.Bad), "requiere: "+strings.Join(miss, ", "), w)
	}
	blocks = append(blocks, req)
	if d.Desc != "" {
		blocks = append(blocks, wrapText(fg(th.Dim).Italic(true), "“"+d.Desc+"”", w))
	}
	return fitBlocks(budget, blocks...)
}

// wrapText parte s en líneas de w celdas por palabras (una palabra más larga que w va
// sola en su línea) y pone cada línea con st.
func wrapText(st lipgloss.Style, s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	for _, l := range strings.Split(lipgloss.NewStyle().Width(w).Render(s), "\n") {
		out = append(out, st.Render(strings.TrimRight(l, " ")))
	}
	return out
}

// kv pone "clave  valor" en w columnas: la clave en Dim (en la primera línea) y el
// valor partido en líneas, sangradas bajo la clave.
func kv(th Theme, k, v string, w int) []string {
	const keyW = 12
	lines := wrapText(fg(th.Fg), v, max(w-keyW, 8))
	for i := range lines {
		if i == 0 {
			lines[i] = fg(th.Dim).Render(cell(k, keyW-1)) + " " + lines[i]
		} else {
			lines[i] = strings.Repeat(" ", keyW) + lines[i]
		}
	}
	return lines
}

// fitBlocks une los bloques mientras quepan en n líneas. El primero que no cabe entero
// corta la lista: así ningún texto queda partido por la mitad.
func fitBlocks(n int, blocks ...[]string) []string {
	var out []string
	for _, b := range blocks {
		if len(out)+len(b) > n {
			break
		}
		out = append(out, b...)
	}
	return out
}

// scrollTop devuelve la primera fila de una lista de n elementos, con rows filas
// visibles, que deja cur a la vista partiendo de top.
func scrollTop(cur, top, n, rows int) int {
	top = min(top, max(n-rows, 0))
	if cur < top {
		top = cur
	}
	if cur >= top+rows {
		top = cur - rows + 1
	}
	return clampi(top, 0, max(n-rows, 0))
}

// resList pone los recursos con su abreviatura: "FE 1.000 · SQ 0 · PL 0".
func resList(r engine.Resources) string {
	var parts []string
	for i, v := range r {
		parts = append(parts, resAbbr[i]+" "+num(v))
	}
	return strings.Join(parts, " · ")
}

// sendBelow es el manifiesto de ENVIAR bajo el visor: destino, naves, carga, combustible y llegada.
func (s *fleetScreen) sendBelow(m *Model, pr sendPlan, w, budget int) []string {
	th := m.th()
	blocks := [][]string{{fg(th.Accent2).Bold(true).Render("MANIFIESTO")}}
	if len(pr.ships) == 0 {
		blocks = append(blocks, wrapText(fg(th.Dim), "Elija naves: aquí verá el manifiesto, la carga, el combustible y la llegada.", w))
		return fitBlocks(budget, blocks...)
	}
	blocks = append(blocks,
		kv(th, "Destino", s.send.to.String()+" · "+missionNames[pr.mission], w),
		kv(th, "Naves", shipsSummary(pr.ships), w),
		kv(th, "Carga", resList(s.send.cargo), w),
		kv(th, "Combustible", num(pr.fuel)+" PL, se paga al salir", w),
		kv(th, "Llegada", loreDate(m.U.Now.Add(pr.dur))+" · vuelta "+loreDate(m.U.Now.Add(2*pr.dur)), w))
	return fitBlocks(budget, blocks...)
}

// flightBelow es la flota elegida en EN VUELO: misión, ruta, naves, carga y llegada.
func (s *fleetScreen) flightBelow(m *Model, w, budget int) []string {
	th := m.th()
	fs := s.flights(m)
	if len(fs) == 0 {
		return nil
	}
	f := fs[clampi(s.fl.cur, 0, len(fs)-1)]
	title, end, key := missionNames[f.Mission], f.Arrive, "Llegada"
	if f.Owner != PlayerID {
		title = attackLabel(m, f)
	}
	if f.Back {
		end, key = f.Return, "Vuelta"
	}
	_, left, _ := legProgress(m, f)
	from, to := "?", f.To.String()
	if o := m.U.Planet(f.Origin); o != nil {
		from = o.Name
	}
	if t := m.U.PlanetAt(f.To); t != nil {
		to += " " + t.Name
	}
	blocks := [][]string{
		wrapText(fg(th.Accent).Bold(true), title, w),
		kv(th, "Ruta", from+" → "+to, w),
		kv(th, "Naves", shipsSummary(f.Ships), w),
		kv(th, "Carga", resList(f.Cargo), w),
	}
	if f.Owner == PlayerID {
		blocks = append(blocks, kv(th, "Plasma", "pagado al salir; no vuelve con la flota", w))
	}
	blocks = append(blocks, kv(th, key, loreDate(end)+" · faltan "+dur(left), w))
	return fitBlocks(budget, blocks...)
}

func (s *fleetScreen) buyKey(m *Model, k string, d int, digit bool) {
	y := s.buyForm()
	if digit {
		y.count = typeDigit(y.count, d, 1, 9999, s.typing)
		s.typing = true
		return
	}
	switch k {
	case "up", "k":
		y.cur--
	case "down", "j":
		y.cur++
	case "+":
		y.count = min(y.count+1, 9999)
	case "-":
		y.count = max(y.count-1, 1)
	case "backspace":
		y.count = max(y.count/10, 1)
	case "enter":
		s.build(m)
	}
	y.cur = clampi(y.cur, 0, len(buyItems(s.sec))-1)
	y.top = scrollTop(y.cur, y.top, len(buyItems(s.sec)), s.buyVis(m))
}

// build encarga la tanda de la nave o defensa enfocada. Las defensas comparten la
// cola del astillero, y el motor avisa si la cúpula ya está.
func (s *fleetScreen) build(m *Model) {
	y := s.buyForm()
	id := buyItems(s.sec)[y.cur].ID
	if err := m.applyCmd(engine.Command{Kind: engine.CmdBuildShips, Item: id, Count: y.count}); err == nil {
		m.say(fmt.Sprintf("%s × %d en cola. Primera unidad en %s.", shipName(id), y.count,
			dur(m.U.Duration(m.Planet(), id, 1))))
	}
}

// ---- ENVIAR ----

// sendBody: el formulario a la izquierda y el resumen en vivo a la derecha.
func (s *fleetScreen) sendBody(m *Model, w, h int) []string {
	th := m.th()
	pr := s.plan(m)
	avail := s.avail(m)
	left := s.fields(m, avail, pr)
	right := s.summary(m, pr)
	fw := min(34, w*5/9)

	var top []string
	for i := range max(len(left), len(right)) {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		top = append(top, cell(l, fw)+" "+r)
	}
	top = append(top, fg(th.Dim).Render("↑↓ campo · ←→ valor · 0-9 · m máx · : segmento · esc libera"))
	return fill(th, top, h, "HISTORIAL DE FLOTAS", history(m, func(ev engine.Event) bool {
		return slices.Contains(fleetEvents, ev.Kind)
	}))
}

// fields dibuja las filas del formulario, una por línea (ver fieldAt).
func (s *fleetScreen) fields(m *Model, avail []string, pr sendPlan) []string {
	th := m.th()
	p := m.Planet()
	sd := &s.send
	focus := func(f int) string {
		if f == sd.focus {
			return fg(th.Accent).Bold(true).Render("▸ ")
		}
		return "  "
	}
	var out []string
	for i, id := range avail {
		name := fg(th.Fg)
		if i == sd.focus {
			name = fg(th.Accent).Bold(true)
		}
		cnt := fg(th.Dim)
		if sd.ships[id] > 0 {
			cnt = fg(th.Fg)
		}
		out = append(out, focus(i)+cell(name.Render(shipName(id)), 18)+" "+cnt.Render(fmt.Sprintf("%d/%d", sd.ships[id], p.Ships[id])))
	}

	k := len(avail)
	seg := []string{fmt.Sprint(sd.to.G), fmt.Sprint(sd.to.S), fmt.Sprint(sd.to.P)}
	for i := range seg {
		st := fg(th.Fg)
		if sd.focus == k && i == sd.seg {
			st = fg(th.Accent).Bold(true)
		}
		seg[i] = st.Render(seg[i])
	}
	out = append(out, focus(k)+"Destino  "+strings.Join(seg, fg(th.Dim).Render(":")))
	out = append(out, focus(k+1)+"Misión    ‹ "+missionNames[pr.mission]+" ›")
	out = append(out, focus(k+2)+fmt.Sprintf("Velocidad ‹ %d %% › ", sd.speed)+fx.Bar(float64(sd.speed)/100, 8))
	for r, name := range resNames {
		out = append(out, focus(k+3+r)+cell(name, 16)+" ‹ "+num(sd.cargo[r])+" ›")
	}
	confirm := fg(th.Accent2).Render("[ Confirmar ]")
	if sd.focus == k+6 {
		confirm = fg(th.Accent).Bold(true).Render("[ Confirmar ]")
	}
	return append(out, focus(k+6)+confirm)
}

// summary es el resumen en vivo: destino, tiempos, consumo, capacidad y lo que falta.
func (s *fleetScreen) summary(m *Model, pr sendPlan) []string {
	th := m.th()
	sd := &s.send
	var out []string
	if t := m.U.PlanetAt(sd.to); t != nil {
		owner := t.Owner
		if o := m.U.Player(t.Owner); o != nil {
			owner = o.Name
		}
		out = append(out, fg(th.Accent).Bold(true).Render(t.Name), fg(th.Dim).Render("Dueño: "+owner))
	} else {
		out = append(out, fg(th.Dim).Render("Posición vacía · "+m.U.SystemName(sd.to.G, sd.to.S)), "")
	}

	capName := "Capacidad"
	if pr.mission == engine.MissionAttack {
		capName = "Botín máx."
	}
	row := func(k, v string) string {
		return fg(th.Dim).Render(fmt.Sprintf("%-10s", k)) + " " + fg(th.Fg).Render(v)
	}
	dash := func(f func() string) string {
		if len(pr.ships) == 0 {
			return "—"
		}
		return f()
	}
	out = append(out, "",
		row("Distancia", num(pr.dist)),
		row("Ida", dash(func() string { return dur(pr.dur) })),
		row("Llegada", dash(func() string { return loreDate(m.U.Now.Add(pr.dur)) })),
		row("Regreso", dash(func() string { return loreDate(m.U.Now.Add(2 * pr.dur)) })),
		row("Consumo", dash(func() string { return num(pr.fuel) + " PL" })),
		row(capName, num(pr.cap)),
		row("Carga", num(sumRes(sd.cargo))),
		"")
	if pr.mission == engine.MissionAttack && !s.spied(m) {
		out = append(out, fg(th.Dim).Render("Sin due diligence previa: compra a ciegas"))
	}
	if len(pr.missing) == 0 {
		return append(out, fg(th.Good).Render("Listo para enviar."))
	}
	for _, t := range pr.missing {
		out = append(out, fg(th.Bad).Render(t))
	}
	return out
}

// plan calcula el resumen del formulario con las naves y el destino actuales.
func (s *fleetScreen) plan(m *Model) sendPlan {
	p, pl, sd := m.Planet(), m.U.Player(PlayerID), &s.send
	pr := sendPlan{ships: sd.chosen(), valid: missionsFor(m.U.PlanetAt(sd.to))}
	pr.mission = pick(pr.valid, sd.mission)
	pr.dist = engine.Distance(p.Coords, sd.to)
	pr.cap = engine.CargoCapacity(pr.ships)
	if len(pr.ships) > 0 {
		pr.dur = m.U.FlightTime(pl, pr.ships, p.Coords, sd.to, sd.speed)
		pr.fuel = engine.Fuel(pr.ships, p.Coords, sd.to, sd.speed)
	}
	pr.missing = s.missing(m, pr)
	return pr
}

// missing lista lo que impide enviar. El motor tiene la última palabra; esto es el aviso.
func (s *fleetScreen) missing(m *Model, pr sendPlan) []string {
	p, sd := m.Planet(), &s.send
	if len(pr.ships) == 0 {
		return []string{"Elija al menos una nave."}
	}
	var out []string
	if sd.to == p.Coords && pr.mission != engine.MissionRecycle {
		out = append(out, "El destino es la propia filial.")
	}
	switch pr.mission {
	case engine.MissionColonize:
		if pr.ships["colony_ship"] == 0 {
			out = append(out, "Colonizar exige una Colonizadora.")
		}
	case engine.MissionRecycle:
		if pr.ships["recycler"] == 0 {
			out = append(out, "Reestructuración exige un Reciclador.")
		}
	case engine.MissionSpy:
		if n := sumShips(pr.ships); pr.ships["probe"] != n {
			out = append(out, "Due diligence: sólo satélites")
		}
	}
	if sumRes(sd.cargo) > pr.cap {
		out = append(out, "La carga excede la capacidad: "+num(pr.cap))
	}
	need := sd.cargo
	need[engine.Plasma] += pr.fuel
	for r := range need {
		if p.Res[r] < need[r] {
			out = append(out, "Falta "+resAbbr[r]+" "+num(need[r]-p.Res[r]))
		}
	}
	return out
}

// fieldAt dice qué campo es el f-ésimo de un formulario con n filas de naves.
func fieldAt(n, f int) (kind, idx int) {
	switch {
	case f < n:
		return fShip, f
	case f == n:
		return fDest, 0
	case f == n+1:
		return fMission, 0
	case f == n+2:
		return fSpeed, 0
	case f < n+6:
		return fCargo, f - n - 3
	}
	return fConfirm, 0
}

func numeric(kind int) bool {
	return kind == fShip || kind == fDest || kind == fSpeed || kind == fCargo
}

func (s *fleetScreen) sendKey(m *Model, k string, d int, digit bool) {
	sd := &s.send
	avail := s.avail(m)
	n := len(avail)
	kind, idx := fieldAt(n, sd.focus)
	pr := s.plan(m)
	switch {
	case digit && numeric(kind):
		v, lo, hi := s.num(m, avail, kind, idx)
		s.setNum(m, avail, kind, idx, typeDigit(v, d, lo, hi, s.typing))
		s.typing = true
		return
	case k == "up" || k == "k":
		sd.focus--
	case k == "down" || k == "j":
		sd.focus++
	case k == "left":
		s.step(m, avail, pr, kind, idx, -1)
	case k == "right":
		s.step(m, avail, pr, kind, idx, 1)
	case k == "backspace" && numeric(kind):
		v, lo, _ := s.num(m, avail, kind, idx)
		s.setNum(m, avail, kind, idx, max(v/10, lo))
	case k == "m":
		s.fillMax(m, avail, pr, kind, idx)
	case k == ":" && kind == fDest:
		sd.seg = (sd.seg + 1) % 3
	case k == "enter" && kind == fConfirm:
		s.launch(m)
	}
	sd.focus = clampi(sd.focus, 0, n+6)
	if kind, idx = fieldAt(n, sd.focus); kind == fShip {
		sd.shipID = avail[idx]
	}
}

// num lee el valor numérico de un campo y sus límites.
func (s *fleetScreen) num(m *Model, avail []string, kind, idx int) (v, lo, hi int) {
	p, sd := m.Planet(), &s.send
	switch kind {
	case fShip:
		id := avail[idx]
		return sd.ships[id], 0, p.Ships[id]
	case fDest:
		g := engine.Data.Galaxy
		switch sd.seg {
		case 0:
			return sd.to.G, 1, g.Galaxies
		case 1:
			return sd.to.S, 1, g.Systems
		}
		return sd.to.P, 1, g.Positions
	case fSpeed:
		return sd.speed, 10, 100
	}
	return int(sd.cargo[idx]), 0, math.MaxInt32
}

func (s *fleetScreen) setNum(m *Model, avail []string, kind, idx, v int) {
	sd := &s.send
	switch kind {
	case fShip:
		sd.ships[avail[idx]] = v
	case fDest:
		switch sd.seg {
		case 0:
			sd.to.G = v
		case 1:
			sd.to.S = v
		default:
			sd.to.P = v
		}
	case fSpeed:
		sd.speed = v
	default:
		sd.cargo[idx] = float64(v)
	}
}

// step cambia un campo una unidad (un paso propio para velocidad y carga) o, en la misión, la siguiente.
func (s *fleetScreen) step(m *Model, avail []string, pr sendPlan, kind, idx, dir int) {
	switch kind {
	case fMission:
		s.send.mission = cycleMission(pr.valid, pr.mission, dir)
		return
	case fConfirm:
		return
	}
	v, lo, hi := s.num(m, avail, kind, idx)
	by := 1
	switch kind {
	case fSpeed:
		by = 10
	case fCargo:
		by = 1000
	}
	s.setNum(m, avail, kind, idx, clampi(v+dir*by, lo, hi))
}

// fillMax pone el máximo: todas las naves de la filial, o la carga que cabe.
func (s *fleetScreen) fillMax(m *Model, avail []string, pr sendPlan, kind, idx int) {
	switch kind {
	case fShip:
		s.setNum(m, avail, kind, idx, m.Planet().Ships[avail[idx]])
	case fCargo:
		s.setNum(m, avail, kind, idx, int(s.maxCargo(m, pr, idx)))
	}
}

// maxCargo es lo máximo que cabe del recurso r: el hueco de las naves, lo que hay
// en la filial y, para el Plasma, lo que no se lleva el combustible.
func (s *fleetScreen) maxCargo(m *Model, pr sendPlan, r int) float64 {
	sd := &s.send
	room := pr.cap - (sumRes(sd.cargo) - sd.cargo[r])
	have := m.Planet().Res[r]
	if r == engine.Plasma {
		have -= pr.fuel
	}
	return math.Max(0, math.Floor(math.Min(room, have)))
}

// launch manda la flota. Si sale bien, LEDGER-7 lo anuncia y FLOTA pasa a EN VUELO.
func (s *fleetScreen) launch(m *Model) {
	pr := s.plan(m)
	if len(pr.ships) == 0 {
		m.say("LEDGER-7: ninguna nave en el manifiesto. Una flota vacía es una nómina.")
		return
	}
	c := engine.Command{Kind: engine.CmdSendFleet, Ships: pr.ships, To: s.send.to, Mission: pr.mission,
		Cargo: s.send.cargo, Speed: s.send.speed}
	if err := m.applyCmd(c); err != nil {
		return
	}
	f := m.U.Fleets[len(m.U.Fleets)-1]
	m.say(fmt.Sprintf("Flota en misión de %s hacia %s. Llega el %s.", strings.ToLower(missionNames[pr.mission]),
		s.send.to, loreDate(f.Arrive)))
	s.send.ships, s.send.cargo = map[string]int{}, engine.Resources{}
	s.sec = secFlight
	s.fl.cur = slices.Index(s.flights(m), f)
}

// avail son los tipos de nave que tiene la filial, en el orden del balance.
func (s *fleetScreen) avail(m *Model) []string {
	p := m.Planet()
	var out []string
	for _, d := range engine.Data.Ships {
		if p.Ships[d.ID] > 0 {
			out = append(out, d.ID)
		}
	}
	return out
}

// chosen son las naves elegidas (sin los tipos a cero).
func (sd *sendForm) chosen() map[string]int {
	out := map[string]int{}
	for id, n := range sd.ships {
		if n > 0 {
			out[id] = n
		}
	}
	return out
}

// missionsFor lista las misiones válidas hacia el planeta t (nil = posición vacía).
func missionsFor(t *engine.Planet) []string {
	switch {
	case t != nil && t.Owner == PlayerID:
		return []string{engine.MissionTransport, engine.MissionDeploy, engine.MissionRecycle}
	case t == nil:
		return []string{engine.MissionColonize, engine.MissionRecycle}
	}
	return []string{engine.MissionSpy, engine.MissionAttack, engine.MissionRecycle}
}

// pick devuelve want si es válida, o la primera válida.
func pick(valid []string, want string) string {
	if slices.Contains(valid, want) {
		return want
	}
	return valid[0]
}

// cycleMission pasa de cur a la siguiente (dir = 1) o anterior (-1) misión válida.
func cycleMission(valid []string, cur string, dir int) string {
	i := slices.Index(valid, cur)
	return valid[(i+dir+len(valid))%len(valid)]
}

// ---- EN VUELO ----

// flightRows son las flotas que caben en h líneas (cada una ocupa 3, con separación).
func flightRows(h int) int { return max((h-2)/4, 1) }

// flightBody: las flotas del jugador y, debajo, las naves estacionadas.
func (s *fleetScreen) flightBody(m *Model, w, h int) []string {
	th := m.th()
	fs := s.flights(m)
	vis := flightRows(h)
	s.fl.cur = clampi(s.fl.cur, 0, max(len(fs)-1, 0))
	s.fl.scroll(len(fs), vis)

	var top []string
	if len(fs) == 0 {
		top = append(top, fg(th.Dim).Render("LEDGER-7: sin flotas en vuelo. El tribunal lo nota, y lo anota."), "")
	}
	for i := s.fl.top; i < min(s.fl.top+vis, len(fs)); i++ {
		if i > s.fl.top {
			top = append(top, "")
		}
		top = append(top, s.flightRow(m, fs[i], i == s.fl.cur)...)
	}
	if len(fs) > 0 {
		top = append(top, fg(th.Dim).Render("↑↓ elegir · x cancelar la ida · clic en la elegida, también"))
	}
	return fill(th, top, h, "ESTACIONADAS Y OBJETIVOS", s.hangars(m))
}

// flightRow dibuja una flota en tres líneas: misión y ruta, naves y carga, y tramo.
func (s *fleetScreen) flightRow(m *Model, f *engine.Fleet, sel bool) []string {
	if f.Owner != PlayerID {
		return s.raidRow(m, f, sel)
	}
	th := m.th()
	cur, name := "  ", fg(th.Fg)
	if sel {
		cur, name = fg(th.Accent).Bold(true).Render("▸ "), fg(th.Accent).Bold(true)
	}
	from := "?"
	if o := m.U.Planet(f.Origin); o != nil {
		from = o.Name
	}
	to := f.To.String()
	if t := m.U.PlanetAt(f.To); t != nil {
		to += " " + t.Name
	}
	var cargo float64
	for _, v := range f.Cargo {
		cargo += v
	}
	prog, left, label := legProgress(m, f)
	return []string{
		cur + name.Render(cell(missionNames[f.Mission], 15)) + " " + from + " → " + to,
		fg(th.Dim).Render("    " + shipsSummary(f.Ships) + " · carga " + num(cargo)),
		"    " + fg(th.Accent2).Render(fx.Bar(prog, 16)) + " " + fg(th.Fg).Render(label+" "+dur(left)),
	}
}

// legProgress dice cuánto del tramo actual lleva la flota y cuánto le queda. Un
// regreso dura lo que duró la ida (o lo que llevaba volando si se canceló).
func legProgress(m *Model, f *engine.Fleet) (prog float64, left time.Duration, label string) {
	start, end := f.Depart, f.Arrive
	label = "ida, llega en"
	if f.Back {
		total := f.Return.Sub(f.Depart) / 2
		start, end = f.Return.Add(-total), f.Return
		label = "regreso, en"
	}
	total := end.Sub(start)
	left = max(end.Sub(m.U.Now), 0)
	if total <= 0 {
		return 1, left, label
	}
	return min(max(1-float64(left)/float64(total), 0), 1), left, label
}

func (s *fleetScreen) flightKey(m *Model, k string) {
	switch k {
	case "up", "k":
		s.fl.cur--
	case "down", "j":
		s.fl.cur++
	case "x":
		s.cancelFlight(m)
	}
}

// cancelFlight hace volver la flota elegida si va de ida. Las de regreso no se cancelan.
func (s *fleetScreen) cancelFlight(m *Model) {
	fs := s.flights(m)
	if len(fs) == 0 {
		return
	}
	f := fs[clampi(s.fl.cur, 0, len(fs)-1)]
	if f.Owner != PlayerID {
		m.say("LEDGER-7: una incursión de la ACU no se cancela. Se defiende, o se paga.")
		return
	}
	if f.Back {
		m.say("LEDGER-7: esa flota ya vuelve a casa. El regreso no se cancela, se paga.")
		return
	}
	if err := m.applyCmd(engine.Command{Kind: engine.CmdCancelFleet, Fleet: f.ID}); err == nil {
		m.say("Ida cancelada. La flota vuelve; el Plasma gastado no.")
	}
}

// flights son las flotas del jugador, en orden de salida, y al final las incursiones
// de la ACU que vienen hacia sus filiales.
func (s *fleetScreen) flights(m *Model) []*engine.Fleet {
	var out []*engine.Fleet
	for _, f := range m.U.Fleets {
		if f.Owner == PlayerID {
			out = append(out, f)
		}
	}
	return append(out, incomingAttacks(m)...)
}

// raidRow dibuja un ataque que viene hacia el jugador (incursión de la ACU o
// corporación) en tres líneas: quién, a qué filial, con qué y cuánto falta.
func (s *fleetScreen) raidRow(m *Model, f *engine.Fleet, sel bool) []string {
	th := m.th()
	cur := "  "
	if sel {
		cur = fg(th.Accent).Bold(true).Render("▸ ")
	}
	to := f.To.String()
	if t := m.U.PlanetAt(f.To); t != nil {
		to = t.Name
	}
	from := "?"
	if o := m.U.Planet(f.Origin); o != nil {
		from = o.Name
	}
	prog, left, _ := legProgress(m, f)
	return []string{
		cur + fg(th.Bad).Bold(true).Render(attackLabel(m, f)+" → "+to+", llega en "+dur(left)),
		fg(th.Dim).Render("    " + shipsSummary(f.Ships) + " · desde " + from),
		"    " + fg(th.Bad).Render(fx.Bar(prog, 16)) + " " + fg(th.Dim).Render("ida · no se cancela"),
	}
}

// raidAlert es el aviso de la barra superior: la cuenta atrás de la incursión más
// próxima. Parpadea cada medio segundo (15 fotogramas de 1/30 s) cambiando de color,
// sin cambiar de ancho. "" si no viene ninguna.
func raidAlert(m *Model) string {
	rs := incomingAttacks(m)
	if len(rs) == 0 {
		return ""
	}
	th := m.th()
	st := fg(th.Bad).Bold(true)
	if (m.frame/15)%2 == 1 {
		st = fg(th.Dim)
	}
	left := max(rs[0].Arrive.Sub(m.U.Now), 0)
	label := "INCURSIÓN" // a 80 columnas no cabe más
	if rs[0].Owner != "acu" {
		label = "ATAQUE " + corpShort(m, rs[0].Owner)
	}
	return "  " + st.Render("⚠ "+label+" "+dur(left))
}

// attackLabel nombra un ataque entrante: "INCURSIÓN ACU" o "ATAQUE OBS".
func attackLabel(m *Model, f *engine.Fleet) string {
	if f.Owner == "acu" {
		return "INCURSIÓN ACU"
	}
	return "ATAQUE " + corpShort(m, f.Owner)
}

// corpShort es el nombre corto de una franquicia (OBS, HTM, KIRU) o su nombre.
func corpShort(m *Model, id string) string {
	switch id {
	case "htm", "obs", "kiru", "acu":
		return strings.ToUpper(id)
	}
	if pl := m.U.Player(id); pl != nil {
		return pl.Name
	}
	return id
}

// incomingAttacks son los ataques (incursiones de la ACU o de corporaciones) que
// van hacia una filial del jugador, por orden de llegada. Los que vuelven no cuentan.
func incomingAttacks(m *Model) []*engine.Fleet {
	var out []*engine.Fleet
	for _, f := range m.U.Fleets {
		if f.Owner == PlayerID || f.Mission != engine.MissionAttack || f.Back {
			continue
		}
		if t := m.U.PlanetAt(f.To); t != nil && t.Owner == PlayerID {
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b *engine.Fleet) int { return a.Arrive.Compare(b.Arrive) })
	return out
}

// spied dice si hay un informe de due diligence sobre el destino de ENVIAR.
func (s *fleetScreen) spied(m *Model) bool {
	for _, r := range m.U.Player(PlayerID).Reports {
		if r.Kind == engine.ReportSpy && r.Coords == s.send.to {
			return true
		}
	}
	return false
}

// hangars es lo aparcado en cada filial y, debajo, los objetivos más cercanos.
func (s *fleetScreen) hangars(m *Model) []string {
	th := m.th()
	pl := m.U.Player(PlayerID)
	var out []string
	for _, p := range m.U.PlanetsOf(PlayerID) {
		out = append(out, fg(th.Accent2).Render(p.Name)+" "+fg(th.Dim).Render(p.Coords.String()))
		if sumShips(p.Ships) == 0 {
			out = append(out, fg(th.Dim).Render("  sin naves"))
		}
		for _, d := range engine.Data.Ships {
			if n := p.Ships[d.ID]; n > 0 {
				out = append(out, fmt.Sprintf("  %s ×%d · vel %s · carga %s", d.Name, n,
					speedStr(engine.ShipSpeed(pl, d.ID)), num(d.Cargo*float64(n))))
			}
		}
	}
	out = append(out, "", fg(th.Accent2).Render("OBJETIVOS MÁS CERCANOS"))
	for _, t := range nearest(m, 5) {
		owner := t.Owner
		if o := m.U.Player(t.Owner); o != nil {
			owner = o.Name
		}
		out = append(out, fmt.Sprintf("  %s %s · %s · dist. %s", t.Coords, t.Name, owner,
			num(engine.Distance(m.Planet().Coords, t.Coords))))
	}
	return out
}

// nearest son las k filiales ajenas más cercanas a la seleccionada (empates, en orden de la partida).
func nearest(m *Model, k int) []*engine.Planet {
	from := m.Planet().Coords
	var others []*engine.Planet
	for _, p := range m.U.Planets {
		if p.Owner != PlayerID {
			others = append(others, p)
		}
	}
	slices.SortStableFunc(others, func(a, b *engine.Planet) int {
		return cmp.Compare(engine.Distance(from, a.Coords), engine.Distance(from, b.Coords))
	})
	return others[:min(k, len(others))]
}

func (l *flightList) scroll(n, rows int) {
	l.cur = clampi(l.cur, 0, max(n-1, 0))
	if l.cur < l.top {
		l.top = l.cur
	}
	if l.cur >= l.top+rows {
		l.top = l.cur - rows + 1
	}
	l.top = clampi(l.top, 0, max(n-rows, 0))
}

// ---- teclas y clics ----

func (s *fleetScreen) key(m *Model, k string) {
	d, digit := digitKey(k)
	if !digit {
		s.typing = false
	}
	switch k {
	case "esc":
		s.free = true
		return
	case "up", "down", "left", "right", "k", "j":
		s.free = false
	}
	if i := slices.Index(secKeys[:], k); i >= 0 {
		s.sec, s.free = i, false
		return
	}
	switch s.sec {
	case secYard, secDefense:
		s.buyKey(m, k, d, digit)
	case secSend:
		s.sendKey(m, k, d, digit)
	default:
		s.flightKey(m, k)
	}
	if k == "enter" {
		s.free = true
	}
}

// click: la barra elige sección; en cada sección, el clic elige la fila y, en la
// ya elegida, hace lo mismo que su tecla principal. Los clics en el visor no son acciones.
func (s *fleetScreen) click(m *Model, c clickMsg) {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _, _, _ := s.split(m, in.w)
	if c.X >= lw {
		return
	}
	if c.Y == 0 {
		if i, ok := tabAt(c.X); ok {
			s.sec = i
		}
		return
	}
	y := c.Y - 1 // línea del cuerpo
	switch s.sec {
	case secYard, secDefense:
		f := s.buyForm()
		items, vis := buyItems(s.sec), s.buyVis(m)
		f.top = scrollTop(f.cur, f.top, len(items), vis) // el clic no espera a dibujar
		k := (y - buyChrome) / buyRowH(s.panelOn(m, in.w, in.h))
		if y >= buyChrome && k < vis && f.top+k < len(items) {
			if row := f.top + k; row == f.cur {
				s.build(m)
			} else {
				f.cur = row
			}
		}
	case secSend:
		avail := s.avail(m)
		kind, idx := fieldAt(len(avail), y)
		if y < 0 || y >= len(avail)+7 {
			return
		}
		if y == s.send.focus {
			if kind == fConfirm {
				s.launch(m)
			} else {
				s.step(m, avail, s.plan(m), kind, idx, 1)
			}
		}
		s.send.focus, s.typing = y, false
	default:
		fs := s.flights(m)
		i := s.fl.top + y/4
		if y < 0 || y%4 == 3 || i >= len(fs) {
			return
		}
		if i == s.fl.cur {
			s.cancelFlight(m)
		}
		s.fl.cur = i
	}
}

// ---- utilidades ----

// applyCmd envía c al motor como jugador, con la filial seleccionada. Como m.apply,
// pero con todos los campos del comando (cantidad, naves, destino…).
func (m *Model) applyCmd(c engine.Command) error {
	c.Player, c.Planet = PlayerID, m.Planet().ID
	if err := m.U.Apply(c, m.now()); err != nil {
		m.sayErr(err)
		return err
	}
	m.led.prev = m.snap()
	return nil
}

// fill pone top y, si cabe, un titular con el historial debajo (sin huecos).
func fill(th Theme, top []string, h int, title string, rows []string) []string {
	room := h - len(top) - 2
	if room <= 0 {
		return top
	}
	top = append(top, "", fg(th.Accent2).Bold(true).Render(title))
	if len(rows) == 0 {
		return append(top, fg(th.Dim).Render("Sin movimientos todavía."))
	}
	return append(top, rows[:min(len(rows), room)]...)
}

// fit deja como mucho h líneas, cada una de w celdas.
func fit(lines []string, w, h int) []string {
	lines = lines[:min(len(lines), h)]
	for i, l := range lines {
		lines[i] = ansi.TruncateWc(l, w, "")
	}
	return lines
}

// history lista los eventos del jugador que cumplen ok, del más reciente al más antiguo.
func history(m *Model, ok func(engine.Event) bool) []string {
	evs := m.U.Player(PlayerID).Events
	var out []string
	for i := len(evs) - 1; i >= 0; i-- {
		if ev := evs[i]; ok(ev) {
			out = append(out, fmt.Sprintf("%s  %s  %s", loreDate(ev.At), ev.Coords, evText(ev)))
		}
	}
	return out
}

func evText(ev engine.Event) string {
	switch ev.Kind {
	case engine.EvShipsBuilt:
		return ev.Detail + " lista en el astillero"
	case engine.EvDelivered:
		return "carga entregada en " + ev.Detail
	case engine.EvDeployed:
		return "naves desplegadas en " + ev.Detail
	case engine.EvColonized:
		return "filial fundada: " + ev.Detail
	case engine.EvNoLicense:
		return "colonia denegada: licencias agotadas"
	case engine.EvOccupied:
		return "posición ocupada por " + ev.Detail
	case engine.EvRecycled:
		return "escombros recogidos (FE/SQ " + ev.Detail + ")"
	case engine.EvReport:
		if ev.Detail == "" {
			return "informe de posición vacía"
		}
		return "informe de " + ev.Detail
	case engine.EvReturned:
		if name, ok := missionNames[ev.Detail]; ok {
			return "regresa la flota de " + strings.ToLower(name)
		}
	}
	return ev.Kind
}

// costStr escribe un coste; en Bad, lo que la filial no puede pagar.
func costStr(th Theme, c, have engine.Resources) string {
	var parts []string
	for i, v := range c {
		if v == 0 {
			continue
		}
		st := fg(th.Dim)
		if have[i] < v {
			st = fg(th.Bad)
		}
		parts = append(parts, st.Render(resAbbr[i]+" "+num(v)))
	}
	if len(parts) == 0 {
		return fg(th.Dim).Render("gratis")
	}
	return strings.Join(parts, " ")
}

func scaleRes(r engine.Resources, k int) engine.Resources {
	for i := range r {
		r[i] *= float64(k)
	}
	return r
}

func sumRes(r engine.Resources) float64 { return r[0] + r[1] + r[2] }

func sumShips(ships map[string]int) int {
	n := 0
	for _, v := range ships {
		n += v
	}
	return n
}

// shipsSummary: "Carguero ligero ×3 · Satélite espía ×4", en el orden del balance.
func shipsSummary(ships map[string]int) string {
	var parts []string
	for _, d := range engine.Data.Ships {
		if n := ships[d.ID]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s ×%d", d.Name, n))
		}
	}
	return strings.Join(parts, " · ")
}

// bigShip es la nave de más carga de un grupo ("" si no tiene naves).
func bigShip(ships map[string]int) string {
	best := ""
	var bestCargo float64
	for _, d := range engine.Data.Ships {
		if ships[d.ID] > 0 && (best == "" || d.Cargo > bestCargo) {
			best, bestCargo = d.ID, d.Cargo
		}
	}
	return best
}

func shipName(id string) string {
	if d, ok := engine.Def(id); ok {
		return d.Name
	}
	return id
}

// speedStr: 100 000 000 se lee como 100 M.
func speedStr(v float64) string {
	if v >= 1e6 {
		return num(v/1e6) + " M"
	}
	return num(v)
}

// digitKey reconoce las teclas 0-9.
func digitKey(k string) (int, bool) {
	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
		return int(k[0] - '0'), true
	}
	return 0, false
}

// typeDigit escribe el dígito d en v. Si cont (ya se estaba escribiendo), lo amplía;
// si no, lo reemplaza. Un número que se sale del rango empieza de nuevo con d.
func typeDigit(v, d, lo, hi int, cont bool) int {
	if cont {
		v = v*10 + d
	} else {
		v = d
	}
	if v > hi {
		v = d
	}
	return clampi(v, lo, hi)
}

func clampi(v, lo, hi int) int { return min(max(v, lo), hi) }

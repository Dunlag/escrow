package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
)

// galaxyScreen es GALAXIA: una galaxia, sistema a sistema. La tabla muestra las 15
// posiciones del sistema; debajo, el detalle de la fila y, con el espacio que sobre,
// pecios cercanos y tus filiales. Las acciones abren FLOTA con el destino puesto.
type galaxyScreen struct {
	g, s    int    // galaxia y sistema vistos (g = 0: sin empezar)
	row     int    // posición seleccionada, de 0 a Positions-1
	top     int    // primera fila de la tabla que se ve
	jumping bool   // campo "G:S" abierto (tecla /)
	buf     string // lo escrito en el campo
	art     viewer
}

// Columnas de la tabla. El ancho total es 64 (dataW): cabe junto al visor.
const (
	galaxyNameW = 16

	galaxyChrome = 8 // cabecera (2), títulos de tabla (1), hueco (1) y detalle (4)
	galaxyMaxRow = 15
)

func (*galaxyScreen) title() string { return "GALAXIA" }

// capturing dice si el campo de salto tiene el teclado: las teclas de pantalla
// (1-7, tab, q…) se escriben en él en vez de cambiar de pantalla.
func (s *galaxyScreen) capturing(*Model) bool { return s.jumping }

// sync arranca en la filial seleccionada la primera vez.
func (s *galaxyScreen) sync(m *Model) {
	if s.g == 0 {
		c := m.Planet().Coords
		s.g, s.s, s.row = c.G, c.S, c.P-1
	}
}

// coords es la posición seleccionada.
func (s *galaxyScreen) coords() engine.Coords {
	return engine.Coords{G: s.g, S: s.s, P: s.row + 1}
}

func (s *galaxyScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	s.sync(m)
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if s.jumping {
			s.typeJump(m, msg)
			return nil
		}
		switch msg.String() {
		case "left":
			s.s = wrap(s.s-1, engine.Data.Galaxy.Systems)
		case "right":
			s.s = wrap(s.s+1, engine.Data.Galaxy.Systems)
		case "pgup":
			s.g = wrap(s.g-1, engine.Data.Galaxy.Galaxies)
		case "pgdown":
			s.g = wrap(s.g+1, engine.Data.Galaxy.Galaxies)
		case "up", "k":
			s.row = max(s.row-1, 0)
		case "down", "j":
			s.row = min(s.row+1, engine.Data.Galaxy.Positions-1)
		case "h":
			s.goTo(m.Planet().Coords)
		case "/":
			s.jumping, s.buf = true, ""
		case "e", "c", "t", "r", "a":
			s.act(m, msg.String())
		}
	case clickMsg:
		_, _, panel, _ := layout(m.w, m.h)
		in := panel.inner()
		lw, _ := splitViewer(in.w)
		if msg.X >= lw {
			return nil // el visor no es una acción
		}
		s.jumping = false
		v := s.compose(m, lw, in.h)
		switch {
		case msg.Y >= v.rowY && msg.Y < v.rowY+v.rows:
			s.row = v.top + msg.Y - v.rowY
		case msg.Y == v.actY:
			for _, t := range v.acts {
				if msg.X >= t.x0 && msg.X < t.x1 {
					s.act(m, t.key)
				}
			}
		case msg.Y >= v.fillY && msg.Y < v.fillY+len(v.fill):
			if to := v.fill[msg.Y-v.fillY]; to.G != 0 {
				s.goTo(to)
			}
		}
	}
	return nil
}

// wrap suma d a v en 1..n, dando la vuelta en los extremos.
func wrap(v, n int) int { return (v-1+n)%n + 1 }

// goTo lleva la selección a la posición c.
func (s *galaxyScreen) goTo(c engine.Coords) {
	s.g, s.s, s.row = c.G, c.S, c.P-1
}

// typeJump escribe el campo G:S. Enter salta; Esc lo cierra.
func (s *galaxyScreen) typeJump(m *Model, msg tea.KeyPressMsg) {
	switch k := msg.String(); k {
	case "esc":
		s.jumping = false
	case "enter":
		s.jumping = false
		var g, sys int
		if n, err := fmt.Sscanf(s.buf, "%d:%d", &g, &sys); err != nil || n != 2 ||
			g < 1 || g > engine.Data.Galaxy.Galaxies || sys < 1 || sys > engine.Data.Galaxy.Systems {
			m.say("Esas coordenadas no existen en el registro. Pruebe G:S, p. ej. 1:30.")
			return
		}
		s.g, s.s = g, sys
	case "backspace":
		if n := len(s.buf); n > 0 {
			s.buf = s.buf[:n-1]
		}
	default:
		if t := msg.Text; len(t) == 1 && len(s.buf) < 5 && strings.ContainsAny(t, "0123456789:") {
			s.buf += t
		}
	}
}

// galaxyAct es una acción rápida sobre una posición. Si no vale, why dice por qué.
type galaxyAct struct {
	key, label, mission string
	ok                  bool
	why                 string
}

// acts son las acciones de la posición c, en el orden de la barra de detalle.
func (s *galaxyScreen) acts(m *Model, c engine.Coords) []galaxyAct {
	p := m.U.PlanetAt(c)
	mine := p != nil && p.Owner == PlayerID
	_, debris := m.U.Debris[c]
	return []galaxyAct{
		{"e", "espiar", engine.MissionSpy, !mine,
			"Esa filial es tuya. La due diligence sobre uno mismo no sale en el balance."},
		{"c", "colonizar", engine.MissionColonize, p == nil,
			"Posición ocupada: no se coloniza lo que ya tiene dueño."},
		{"t", "transporte", engine.MissionTransport, mine && p.ID != m.Planet().ID,
			"El transporte va a otra filial tuya, no a la seleccionada ni a ninguna ajena."},
		{"r", "reciclar", engine.MissionRecycle, debris,
			"Sin pecios no hay reestructuración que facturar."},
		{"a", "atacar", engine.MissionAttack, p != nil && !mine,
			"Sólo se ataca una filial ajena: la propia no se adquiere."},
	}
}

// act ejecuta la acción de la tecla key sobre la posición seleccionada: abre
// FLOTA, o LEDGER-7 explica por qué no.
func (s *galaxyScreen) act(m *Model, key string) {
	c := s.coords()
	for _, a := range s.acts(m, c) {
		if a.key != key {
			continue
		}
		if !a.ok {
			m.say(a.why)
			return
		}
		m.openFleet(c, a.mission)
		return
	}
}

// galaxyView es lo que se dibuja y dónde cae cada zona, para que el clic y el
// dibujo coincidan.
type galaxyView struct {
	lines     []string
	top, rows int // filas de la tabla visibles y primera visible
	rowY      int // línea de la primera fila
	actY      int // línea de las acciones
	acts      []galaxyTok
	fillY     int             // línea de la primera entrada de la parte baja
	fill      []engine.Coords // destino de cada línea de la parte baja (G = 0: ninguno)
}

// galaxyTok es una acción en la barra: sus columnas y su tecla.
type galaxyTok struct {
	x0, x1 int
	key    string
}

// compose compone la pantalla en w columnas y h líneas. Las filas de la tabla se
// recortan si la altura no alcanza (con desplazamiento); lo que sobra va a la parte
// baja (pecios cercanos y filiales).
func (s *galaxyScreen) compose(m *Model, w, h int) galaxyView {
	th := m.th()
	var v galaxyView
	rows := min(galaxyMaxRow, max(h-galaxyChrome, 3))
	v.rows = rows
	// Desplazamiento: la fila seleccionada siempre visible.
	s.top = min(max(s.top, 0), max(galaxyMaxRow-rows, 0))
	if s.row < s.top {
		s.top = s.row
	}
	if s.row >= s.top+rows {
		s.top = s.row - rows + 1
	}
	v.top = s.top

	sysName := m.U.SystemName(s.g, s.s)
	v.lines = append(v.lines, fitLine(fg(th.Accent).Bold(true).Render(
		fmt.Sprintf("SISTEMA %d:%d · %s", s.g, s.s, sysName)), w))
	v.lines = append(v.lines, fitLine(s.summary(m), w))

	head := joinCells([]string{cell("", 2), cell("#", 2), cell("", 1), cell("NOMBRE", galaxyNameW),
		cell("DUEÑO", 5), fmt.Sprintf("%5s", "CAMPO"), fmt.Sprintf("%6s", "TEMP"), "PECIOS"})
	v.lines = append(v.lines, fitLine(fg(th.Dim).Render(head), w))

	v.rowY = len(v.lines)
	for i := s.top; i < s.top+rows; i++ {
		v.lines = append(v.lines, fitLine(s.rowLine(m, i), w))
	}

	v.lines = append(v.lines, "")
	c := s.coords()
	home := m.Planet().Coords
	v.lines = append(v.lines, fitLine(s.detailTitle(m, c), w))
	v.lines = append(v.lines, fitLine(s.detailDist(m, c, home), w))

	v.actY = len(v.lines)
	actLine, toks := s.actionBar(m, c)
	v.acts = toks
	v.lines = append(v.lines, fitLine(actLine, w))
	hint := fg(th.Dim).Render("←→ sistema · PgUp/PgDn galaxia · ↑↓ fila · / G:S · h filial")
	if s.jumping {
		hint = fg(th.Accent2).Render("Ir a G:S ▸ "+s.buf+"▌") + fg(th.Dim).Render("   ↵ ir · esc cancelar")
	}
	v.lines = append(v.lines, fitLine(hint, w))

	// Lo que sobra de altura, con pecios cercanos y filiales.
	v.fillY = len(v.lines)
	room := h - len(v.lines)
	for _, l := range s.fillList(m) {
		if room <= 0 {
			break
		}
		v.lines = append(v.lines, fitLine(l.text, w))
		v.fill = append(v.fill, l.to)
		room--
	}
	if len(v.lines) > h {
		v.lines = v.lines[:h]
	}
	return v
}

// summary dice cuántas posiciones están ocupadas, cuántas libres y si hay pecios.
func (s *galaxyScreen) summary(m *Model) string {
	th := m.th()
	occ, debris := 0, false
	for p := 1; p <= engine.Data.Galaxy.Positions; p++ {
		c := engine.Coords{G: s.g, S: s.s, P: p}
		if m.U.PlanetAt(c) != nil {
			occ++
		}
		if _, ok := m.U.Debris[c]; ok {
			debris = true
		}
	}
	free := engine.Data.Galaxy.Positions - occ
	pec := fg(th.Dim).Render("sin pecios")
	if debris {
		pec = fg(th.Warn).Render("hay pecios ✱")
	}
	return fg(th.Fg).Render(fmt.Sprintf("ocupadas %d · libres %d · ", occ, free)) + pec
}

// rowLine dibuja la posición i del sistema en la tabla.
func (s *galaxyScreen) rowLine(m *Model, i int) string {
	th := m.th()
	c := engine.Coords{G: s.g, S: s.s, P: i + 1}
	p := m.U.PlanetAt(c)
	sel := i == s.row

	col := fg(th.Dim)
	glyph, name, owner, fields, temp := "·", "— libre —", "—", "?", "?"
	if p != nil {
		name, owner = p.Name, shortOwner(p.Owner)
		fields, temp = fmt.Sprint(p.Fields), fmt.Sprintf("%d°C", p.Temp)
		switch {
		case p.Owner == PlayerID:
			glyph, col = "◎", fg(th.Good)
		case p.Owner == "acu":
			glyph = "○"
		default:
			glyph, col = "◉", fg(th.Warn)
		}
	}
	if sel {
		col = fg(th.Accent).Bold(true)
	}

	cur := "  "
	if sel {
		cur = "▸ "
	}
	debris := ""
	if d, ok := m.U.Debris[c]; ok {
		debris = fmt.Sprintf("✱ Fe %s · SQ %s", num(d[engine.Ferrite]), num(d[engine.Silicon]))
	}
	return joinCells([]string{
		fg(th.Accent).Bold(true).Render(cur),
		col.Render(fmt.Sprintf("%2d", c.P)),
		col.Render(glyph),
		col.Render(cell(name, galaxyNameW)),
		col.Render(cell(owner, 5)),
		col.Render(fmt.Sprintf("%5s", fields)),
		col.Render(fmt.Sprintf("%6s", temp)),
		fg(th.Warn).Render(debris),
	})
}

// joinCells une celdas con un espacio entre cada una.
func joinCells(cs []string) string { return strings.Join(cs, " ") }

// shortOwner es el nombre corto de un dueño: TÚ para el jugador.
func shortOwner(id string) string {
	switch id {
	case PlayerID:
		return "TÚ"
	case "htm":
		return "HTM"
	case "obs":
		return "OBS"
	case "kiru":
		return "KIRU"
	case "acu":
		return "ACU"
	}
	return strings.ToUpper(id)
}

// detailTitle es la primera línea del detalle: qué hay en la posición.
func (s *galaxyScreen) detailTitle(m *Model, c engine.Coords) string {
	th := m.th()
	head := fg(th.Accent).Bold(true).Render(c.String())
	p := m.U.PlanetAt(c)
	if p == nil {
		return head + fg(th.Dim).Render("  — libre — · solo se sabe espiando: campos y temperatura son «?»")
	}
	owner := m.U.Player(p.Owner)
	name := p.Owner
	if owner != nil {
		name = owner.Name
	}
	col := fg(th.Fg)
	switch {
	case p.Owner == PlayerID:
		col = fg(th.Good)
	case p.Owner != "acu":
		col = fg(th.Warn)
	}
	return head + "  " + fg(th.Fg).Bold(true).Render(p.Name) + col.Render("  de "+name)
}

// detailDist es la segunda línea del detalle: distancia desde tu filial y tiempo de
// vuelo de un satélite espía al 100 %.
func (s *galaxyScreen) detailDist(m *Model, c, home engine.Coords) string {
	th := m.th()
	d := engine.Distance(home, c)
	fl := m.U.FlightTime(m.U.Player(PlayerID), map[string]int{"probe": 1}, home, c, 100)
	return fg(th.Fg).Render(fmt.Sprintf("Distancia desde %s: %s", home, num(d))) +
		fg(th.Dim).Render("  ·  satélite espía al 100 %: ") + fg(th.Fg).Render(dur(fl))
}

// actionBar dibuja las acciones de la posición y dónde cae cada una en la línea.
func (s *galaxyScreen) actionBar(m *Model, c engine.Coords) (string, []galaxyTok) {
	th := m.th()
	var b strings.Builder
	var toks []galaxyTok
	x := 0
	for i, a := range s.acts(m, c) {
		if i > 0 { // un espacio: cinco acciones caben en 64 columnas
			b.WriteString(" ")
			x++
		}
		label := "[" + a.key + "] " + a.label
		st := fg(th.Dim)
		if a.ok {
			st = fg(th.Accent2).Bold(true)
		}
		b.WriteString(st.Render(label))
		toks = append(toks, galaxyTok{x0: x, x1: x + len(label), key: a.key})
		x += len(label)
	}
	return b.String(), toks
}

// fillLine es una línea de la parte baja, con el destino al que lleva un clic.
type fillLine struct {
	text string
	to   engine.Coords
}

// fillList son los pecios de la galaxia más cercanos al sistema y tus filiales.
func (s *galaxyScreen) fillList(m *Model) []fillLine {
	th := m.th()
	// Un pecio representativo por sistema: el de la posición más baja.
	rep := map[int]engine.Coords{}
	for c := range m.U.Debris {
		if c.G != s.g || c.S == s.s {
			continue
		}
		if old, ok := rep[c.S]; !ok || c.P < old.P {
			rep[c.S] = c
		}
	}
	systems := make([]int, 0, len(rep))
	for sys := range rep {
		systems = append(systems, sys)
	}
	sort.Slice(systems, func(i, j int) bool {
		di, dj := abs(systems[i]-s.s), abs(systems[j]-s.s)
		if di != dj {
			return di < dj
		}
		return systems[i] < systems[j]
	})

	head := fg(th.Accent2).Bold(true)
	out := []fillLine{{text: head.Render("PECIOS EN LA GALAXIA " + fmt.Sprintf("%d", s.g) + ", POR CERCANÍA")}}
	if len(systems) == 0 {
		out = append(out, fillLine{text: fg(th.Dim).Render("  Ningún sistema con pecios en esta galaxia.")})
	}
	for _, sys := range systems {
		c := rep[sys]
		d := m.U.Debris[c]
		text := fmt.Sprintf("  %d:%-2d %s  ✱ Fe %s · SQ %s", s.g, sys,
			cell(m.U.SystemName(s.g, sys), 18), num(d[engine.Ferrite]), num(d[engine.Silicon]))
		out = append(out, fillLine{text: fg(th.Fg).Render(text), to: c})
	}

	// Historial: los informes de espionaje de esta galaxia, del más reciente.
	reps := m.U.Player(PlayerID).Reports
	out = append(out, fillLine{text: head.Render(fmt.Sprintf("INFORMES DE DUE DILIGENCE EN %d", s.g))})
	found := false
	for i := len(reps) - 1; i >= 0; i-- {
		r := reps[i]
		if r.Coords.G != s.g {
			continue
		}
		found = true
		who := "— libre —"
		if r.Target != "" {
			who = shortOwner(r.Owner)
		}
		text := fmt.Sprintf("  %s  %s  %-9s campos %d · %d°C", r.Coords, loreDate(r.At), who, r.Fields, r.Temp)
		out = append(out, fillLine{text: fg(th.Fg).Render(text), to: r.Coords})
	}
	if !found {
		out = append(out, fillLine{text: fg(th.Dim).Render("  Ningún informe de espionaje en esta galaxia.")})
	}

	out = append(out, fillLine{text: head.Render("TUS FILIALES")})
	for _, p := range m.U.PlanetsOf(PlayerID) {
		text := fmt.Sprintf("  %s  %s", p.Coords, p.Name)
		out = append(out, fillLine{text: fg(th.Good).Render(text), to: p.Coords})
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// fitLine recorta l a w celdas.
func fitLine(l string, w int) string {
	if ansi.StringWidthWc(l) > w {
		return ansi.TruncateWc(l, w, "")
	}
	return l
}

// view dibuja GALAXIA: la tabla y el detalle a la izquierda, el visor 3D a la derecha.
func (s *galaxyScreen) view(m *Model, w, h int) string {
	s.sync(m)
	if w <= 0 || h <= 0 {
		return ""
	}
	lw, vw := splitViewer(w)
	v := s.compose(m, lw, h)
	body := strings.Join(v.lines, "\n")
	home := 0
	if p := m.Planet(); p.Coords.G == s.g {
		home = p.Coords.S
	}
	label := fmt.Sprintf("run.galaxia(%d:%d)", s.g, s.s)
	var below []string
	if budget := h - min(h, vw/2); budget >= 4 {
		below = s.ficha(m, vw, budget)
	}
	return withViewerPanel(m, &s.art, body, art.Galaxy(s.g, s.s, home), label, below, w, h)
}

// ficha es el panel bajo el visor: la posición elegida, con su dueño, campos,
// temperatura, escombros y si hay informe de ella. Como mucho budget líneas.
func (s *galaxyScreen) ficha(m *Model, w, budget int) []string {
	th := m.th()
	c := s.coords()
	p := m.U.PlanetAt(c)
	blocks := [][]string{wrapStyled(fg(th.Accent).Bold(true), c.String(), w)}
	if p == nil {
		blocks = append(blocks,
			kv(th, "Dueño", "— libre —", w),
			kv(th, "Campos", "? · temperatura ?", w),
			kv(th, "Acción", "pulse c para colonizarla (hace falta una Colonizadora)", w))
	} else {
		owner := p.Owner
		if o := m.U.Player(p.Owner); o != nil {
			owner = o.Name
		}
		blocks = append(blocks,
			kv(th, "Filial", p.Name, w),
			kv(th, "Dueño", owner, w),
			kv(th, "Campos", fmt.Sprintf("%d · temperatura %d °C", p.Fields, p.Temp), w))
	}
	if d, ok := m.U.Debris[c]; ok {
		blocks = append(blocks, kv(th, "Escombros", resList(d), w))
	} else {
		blocks = append(blocks, kv(th, "Escombros", "ninguno", w))
	}
	informe := kv(th, "Informe", "ninguno: envíe un satélite espía (e) para averiguarlo", w)
	reps := m.U.Player(PlayerID).Reports
	for i := len(reps) - 1; i >= 0; i-- {
		if r := reps[i]; r.Coords == c {
			who := "vacía"
			if r.Target != "" {
				who = r.Target
			}
			informe = kv(th, "Informe", "del "+loreDate(r.At)+" · "+who+" · campos "+fmt.Sprint(r.Fields), w)
			break
		}
	}
	blocks = append(blocks, informe)
	return fitBlocks(budget, blocks...)
}

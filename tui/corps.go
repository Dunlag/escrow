package tui

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// corpsScreen es CORPORACIONES: el ranking de franquicias, la ficha de cada
// corporación rival (perfil, relación, logo 3D) y el mercado de Kiru.
type corpsScreen struct {
	sel    string     // id de la franquicia seleccionada (sigue a su franquicia al reordenar)
	market marketForm // formulario del mercado (tecla c con Kiru seleccionada)
	art    viewer     // el logo o la filial en 3D
}

// corpsIDs son las franquicias del ranking: el jugador y las corporaciones rivales.
// La ACU no compite por puntos.
var corpsIDs = []string{PlayerID, "htm", "obs", "kiru"}

// corpsRankH son las líneas del ranking: título, cabecera, una por franquicia y un hueco.
const corpsRankH = 7

// Columnas del ranking (sin contar el cursor ni la posición).
const (
	rkName  = 24
	rkPts   = 13
	rkTrend = 2
	rkHost  = 12
)

// corpProfile es el perfil de cada corporación rival, en el tono del lore (docs/LORE.md).
var corpProfile = map[string][]string{
	"htm": {
		"Expansionista. «Cada roca es un balance pendiente».",
		"Coloniza donde hay mineral y deja la factura al vecino.",
		"Ocupa primero y explica después, en el informe trimestral.",
	},
	"obs": {
		"Aseguradora con ejército privado. Te vende protección",
		"contra ellos mismos, y la prima sube con cada siniestro.",
		"Agresiva por contrato: el riesgo lo pagas tú.",
	},
	"kiru": {
		"Comerciante. Controla las rutas y odia la guerra,",
		"porque la guerra es mala para el negocio.",
		"Vende a quien paga. Si le atacas, deja de venderte.",
	},
}

func (s *corpsScreen) title() string { return "CORPORACIONES" }

// capturing: mientras el mercado está abierto quiere todas las teclas.
func (s *corpsScreen) capturing(m *Model) bool { return s.market.open }

// rankRow es una franquicia del ranking con sus puntos.
type rankRow struct {
	id  string
	pts engine.Points
}

// corpsRank ordena las franquicias por puntos totales, de mayor a menor. Los
// empates se quedan en el orden de corpsIDs.
func corpsRank(m *Model) []rankRow {
	rows := make([]rankRow, 0, len(corpsIDs))
	for _, id := range corpsIDs {
		if m.U.Player(id) != nil {
			rows = append(rows, rankRow{id, engine.Score(m.U, id)})
		}
	}
	slices.SortStableFunc(rows, func(a, b rankRow) int { return cmp.Compare(b.pts.Total, a.pts.Total) })
	return rows
}

// selected es la fila elegida; sin elección (o si ya no está), la primera.
func (s *corpsScreen) selected(rows []rankRow) rankRow {
	if i := slices.IndexFunc(rows, func(r rankRow) bool { return r.id == s.sel }); i >= 0 {
		return rows[i]
	}
	return rows[0]
}

// move mueve el cursor d filas dentro del ranking actual.
func (s *corpsScreen) move(m *Model, d int) {
	rows := corpsRank(m)
	cur := s.selected(rows).id
	i := slices.IndexFunc(rows, func(r rankRow) bool { return r.id == cur })
	s.sel = rows[clampi(i+d, 0, len(rows)-1)].id
}

func (s *corpsScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	if s.market.open {
		return s.market.update(m, msg)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			s.move(m, -1)
		case "down", "j":
			s.move(m, 1)
		case "c":
			s.openMarket(m)
		case "g":
			s.goGalaxy(m)
		}
	case clickMsg:
		s.click(m, msg)
	}
	return nil
}

// openMarket abre el mercado, solo con Kiru seleccionada.
func (s *corpsScreen) openMarket(m *Model) {
	if s.selected(corpsRank(m)).id != "kiru" {
		m.say("El mercado es cosa de Kiru Logistics. Los demás no venden: compran.")
		return
	}
	s.market.open = true
}

// goGalaxy lleva GALAXIA a la primera filial conocida de la franquicia elegida (la
// suya, si es el jugador).
func (s *corpsScreen) goGalaxy(m *Model) {
	id := s.selected(corpsRank(m)).id
	var c engine.Coords
	if known := knownFiliales(m, m.U.Player(id).Name); id == PlayerID {
		c = m.Planet().Coords
	} else if len(known) > 0 {
		c = known[0].Coords
	} else {
		m.say("No conozco ninguna filial suya. Espíela primero y lo veremos.")
		return
	}
	m.screens[scrGalaxyIndex(m)].(*galaxyScreen).goTo(c)
	m.cur = scrGalaxyIndex(m)
}

// scrGalaxyIndex es la posición de GALAXIA en el menú.
func scrGalaxyIndex(m *Model) int {
	for i, sc := range m.screens {
		if _, ok := sc.(*galaxyScreen); ok {
			return i
		}
	}
	return -1
}

// click: una fila del ranking elige esa franquicia; la línea de abajo, una acción.
// El visor (a la derecha de lw) no hace nada.
func (s *corpsScreen) click(m *Model, c clickMsg) {
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _ := splitViewer(in.w)
	rows := corpsRank(m)
	switch {
	case c.X >= lw:
	case c.Y == in.h-1:
		if k := reportAt(corpKeys(s.selected(rows).id), c.X); k != "" {
			s.act(m, k)
		}
	case c.Y >= 2 && c.Y < 2+len(rows):
		s.sel = rows[c.Y-2].id
	}
}

// act ejecuta la tecla de la línea de acciones sobre la franquicia elegida.
func (s *corpsScreen) act(m *Model, k string) {
	switch k {
	case "c":
		s.openMarket(m)
	case "g":
		s.goGalaxy(m)
	}
}

// corpKeys son las acciones de la ficha: el mercado solo con Kiru.
func corpKeys(id string) []reportKey {
	keys := []reportKey{{"g", "galaxia"}}
	if id == "kiru" {
		keys = append([]reportKey{{"c", "mercado"}}, keys...)
	}
	return keys
}

func (s *corpsScreen) view(m *Model, w, h int) string {
	if s.market.open {
		return s.market.view(m, w, h)
	}
	if w <= 0 || h <= 0 {
		return ""
	}
	lw, _ := splitViewer(w)
	rows := corpsRank(m)
	sel := s.selected(rows)
	lines := append(s.rankLines(m, rows, sel.id), s.ficha(m, sel, lw, h-corpsRankH)...)
	body := strings.Join(fit(lines, lw, h), "\n")
	sc, label := corpScene(m, sel.id)
	return withViewer(m, &s.art, body, sc, label, w, h)
}

// corpScene es el visor de la ficha: el logo de la corporación o la filial del jugador.
func corpScene(m *Model, id string) (art.Scene, string) {
	if id == PlayerID {
		p := m.Planet()
		bl := p.Buildings
		st := art.PlanetState{
			Mines:   bl["ferrite_mine"] + bl["silicon_mine"] + bl["plasma_extractor"],
			Factory: bl["factory"],
			Grid:    bl["grid_plant"],
		}
		return art.Planet(st), "run.filial(" + p.ID + ")"
	}
	return art.CorpLogo(id), "run.corp(" + id + ")"
}

// rankLines dibuja el ranking: título, cabecera, una fila por franquicia y un hueco.
func (s *corpsScreen) rankLines(m *Model, rows []rankRow, sel string) []string {
	th := m.th()
	dim := fg(th.Dim)
	head := "  " + cell("", 3) + " " + cell("CORPORACIÓN", rkName) + " " + cellR("PUNTOS", rkPts) + " " +
		cell("7D", rkTrend) + " " + cell("HOSTILIDAD", rkHost)
	lines := []string{fg(th.Accent2).Bold(true).Render("RANKING"), dim.Render(head)}
	for i, r := range rows {
		isSel := r.id == sel
		cur, st := "  ", fg(th.Fg)
		if isSel {
			cur, st = fg(th.Accent).Bold(true).Render("▸ "), fg(th.Fg).Bold(true)
		}
		trend, tc := trendOf(m, r.id)
		lines = append(lines, cur+cell(fmt.Sprintf("%d.", i+1), 3)+" "+rankName(m, r.id, isSel)+" "+
			cellR(st.Render(num(r.pts.Total)), rkPts)+" "+cell(fg(tc).Render(trend), rkTrend)+" "+hostCell(m, r.id))
	}
	return append(lines, "")
}

// rankName es el nombre completo si cabe en la columna; si no, el corto. El jugador
// lleva "(tú)" en Accent.
func rankName(m *Model, id string, sel bool) string {
	th := m.th()
	name := m.U.Player(id).Name
	if lipgloss.Width(name) > rkName {
		name = corpShort(m, id)
	}
	st := fg(th.Fg)
	if sel {
		st = st.Bold(true)
	}
	if id == PlayerID {
		return cell(st.Render(name)+fg(th.Accent).Render(" (tú)"), rkName)
	}
	return cell(st.Render(name), rkName)
}

// trendOf compara el último dato de puntos con el primero de los 7 días.
func trendOf(m *Model, id string) (string, color.Color) {
	th := m.th()
	sc := m.U.Player(id).Score
	n := len(sc)
	if n < 2 {
		return "—", th.Dim
	}
	switch d := sc[n-1] - sc[0]; {
	case d > 0:
		return "▲", th.Good
	case d < 0:
		return "▼", th.Bad
	}
	return "=", th.Dim
}

// hostCell es la barra de hostilidad hacia el jugador y su número. El jugador no
// tiene hostilidad hacia sí mismo.
func hostCell(m *Model, id string) string {
	if id == PlayerID {
		return cell(fg(m.th().Dim).Render("—"), rkHost)
	}
	return cell(hostBar(m, engine.Hostility(m.U.Player(id), PlayerID), 8), rkHost)
}

// hostBar es una barra corta de hostilidad (0-100) con su número, en el color de su nivel.
func hostBar(m *Model, h float64, w int) string {
	th := m.th()
	return fg(hostColor(th, h)).Render(fx.Bar(h/100, w)) + " " + fmt.Sprintf("%3.0f", h)
}

// hostColor: Good por debajo de 30, Warn por debajo de 60, Bad desde 60.
func hostColor(th Theme, h float64) color.Color {
	switch {
	case h < 30:
		return th.Good
	case h < 60:
		return th.Warn
	}
	return th.Bad
}

// relation es el texto de la relación según la hostilidad.
func relation(h float64) string {
	switch {
	case h < 30:
		return "Neutral"
	case h < 60:
		return "Recelosa"
	case h < 80:
		return "Hostil"
	}
	return "En guerra"
}

// ficha dibuja la ficha de la franquicia en n líneas. La última es la de acciones.
func (s *corpsScreen) ficha(m *Model, row rankRow, w, n int) []string {
	if n <= 0 {
		return nil
	}
	th := m.th()
	dim := fg(th.Dim)
	id := row.id
	pl := m.U.Player(id)

	head := fg(th.Accent2).Bold(true).Render(pl.Name)
	if id == PlayerID {
		head += " " + fg(th.Accent).Render("(tú)")
	} else {
		head += " " + dim.Render("("+corpShort(m, id)+")")
	}
	b := []string{head}
	if id == PlayerID {
		b = append(b, fg(th.Fg).Render("Tu franquicia. Nadie más firma tus balances."))
	} else {
		for _, l := range corpProfile[id] {
			b = append(b, fg(th.Fg).Italic(true).Render(l))
		}
	}
	b = append(append(b, ""), pointsLines(m, row.pts)...)

	var known []engine.Report
	nFiliales := len(m.U.PlanetsOf(id))
	if id == PlayerID {
		hostiles := 0
		for _, c := range corpsIDs[1:] {
			if engine.Hostility(m.U.Player(c), PlayerID) >= 60 {
				hostiles++
			}
		}
		b = append(b, dim.Render("Filiales: ")+fg(th.Fg).Render(num(float64(nFiliales))),
			dim.Render("Corporaciones hostiles (≥ 60): ")+fg(th.Fg).Render(num(float64(hostiles))))
	} else {
		h := engine.Hostility(pl, PlayerID)
		known = knownFiliales(m, pl.Name)
		b = append(b, dim.Render("Relación: ")+fg(hostColor(th, h)).Bold(true).Render(relation(h))+"  "+hostBar(m, h, 10))
		if id == "kiru" && h >= 80 {
			b = append(b, fg(th.Bad).Bold(true).Render("EMBARGO · Kiru Logistics no comercia con su franquicia."))
		}
		for _, f := range incomingAttacks(m) {
			if f.Owner == id {
				left := max(f.Arrive.Sub(m.U.Now), 0)
				b = append(b, fg(th.Bad).Bold(true).Render("ATAQUE EN CAMINO: "+shipsSummary(f.Ships)+", llega en "+dur(left)))
				break
			}
		}
		b = append(b, dim.Render("Filiales: ")+fg(th.Fg).Render(num(float64(nFiliales)))+
			dim.Render(" · conocidas: ")+fg(th.Fg).Render(num(float64(len(known)))))
	}

	// Lo que queda se reparte entre filiales conocidas y choques; las filiales no
	// pasan de la mitad mientras haya choques que contar.
	battles := battlesOf(m, pl.Name)
	avail := n - 1 - len(b) // sin contar la línea de acciones
	if id != PlayerID {
		avail -= 4 // dos títulos y dos huecos
	} else {
		avail -= 2
	}
	if avail >= 0 {
		kRows := 0
		if id != PlayerID {
			kRows = min(len(known), max(avail/2, avail-len(battles)))
			b = append(b, "", fg(th.Accent2).Bold(true).Render("FILIALES CONOCIDAS"))
			if len(known) == 0 {
				b = append(b, dim.Render("Ninguna todavía. Espíela para verla aquí."))
			}
			for _, r := range known[:kRows] {
				b = append(b, dim.Render(r.Coords.String())+"  "+fg(th.Fg).Render(r.Target))
			}
		}
		b = append(b, "", fg(th.Accent2).Bold(true).Render("ÚLTIMOS CHOQUES"))
		if len(battles) == 0 {
			b = append(b, dim.Render("Sin choques registrados."))
		}
		for _, r := range battles[:min(len(battles), avail-kRows)] {
			b = append(b, battleLine(m, r))
		}
	}

	if len(b) > n-1 {
		b = b[:n-1]
	}
	for len(b) < n-1 {
		b = append(b, "")
	}
	return append(b, reportActions(m, corpKeys(id)))
}

// pointsLines: los puntos por categoría en dos líneas, para que quepan a 80 columnas.
func pointsLines(m *Model, pt engine.Points) []string {
	th := m.th()
	item := func(label string, v float64) string {
		return fg(th.Dim).Render(cell(label, 14)) + fg(th.Fg).Render(cellR(num(v), 10))
	}
	sep := fg(th.Dim).Render("   ")
	return []string{item("Economía", pt.Economy) + sep + item("Investigación", pt.Research),
		item("Flota", pt.Fleet) + sep + item("Defensa", pt.Defense)}
}

// knownFiliales son las filiales de owner que aparecen en tus informes de espionaje,
// sin repetir coordenadas, de la más reciente a la más antigua.
func knownFiliales(m *Model, owner string) []engine.Report {
	var out []engine.Report
	seen := map[engine.Coords]bool{}
	for _, r := range reportList(m) {
		if r.Kind == engine.ReportSpy && r.Owner == owner && !seen[r.Coords] {
			seen[r.Coords] = true
			out = append(out, r)
		}
	}
	return out
}

// battlesOf son los combates en los que aparece franquicia (por nombre), de más a menos reciente.
func battlesOf(m *Model, name string) []engine.Report {
	var out []engine.Report
	for _, r := range reportList(m) {
		if isBattle(r) && (r.Battle.Attacker == name || r.Battle.Defender == name) {
			out = append(out, r)
		}
	}
	return out
}

// battleLine: fecha, coordenadas, resultado desde tu lado y el otro bando.
func battleLine(m *Model, r engine.Report) string {
	th := m.th()
	out, col := battleOutcome(m, r)
	return fg(th.Dim).Render(loreDate(r.At)) + "  " + fg(th.Dim).Render(r.Coords.String()) + "  " +
		fg(col).Bold(true).Render(out) + fg(th.Dim).Render(" vs ") + fg(th.Fg).Render(battleRival(m, r))
}

// cellR deja s en w celdas alineada a la derecha (cell, de assets.go, la alinea a la izquierda).
func cellR(s string, w int) string {
	s = ansi.TruncateWc(s, w, "")
	return strings.Repeat(" ", max(w-lipgloss.Width(s), 0)) + s
}

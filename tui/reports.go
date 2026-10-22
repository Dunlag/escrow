package tui

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
)

// reportsScreen es INFORMES: lo que los satélites espía han averiguado de otras
// posiciones y el resultado de los combates. Arriba, la lista (del más reciente al
// más antiguo); debajo, el detalle del elegido, que ocupa el resto de la altura. A la
// derecha, el visor 3D de la posición (o de la batalla, en un combate).
type reportsScreen struct {
	list itemList // cursor y desplazamiento de la lista
	art  viewer
	rep  replay // reproducción del combate elegido (reportsBattle.go)
}

// Umbrales de la valoración de LEDGER-7: botín en recursos y naves que cuentan
// como flota defendida.
const (
	reportLoot    = 20000
	reportGuarded = 10
)

// reportKey es una acción de la línea de abajo: tecla y texto. También se pulsa con clic.
type reportKey struct{ key, label string }

// reportKeys son las acciones de los informes de espionaje.
var reportKeys = []reportKey{{"e", "espiar de nuevo"}, {"c", "colonizar"}, {"g", "galaxia"}}

const reportSep = "  ·  "

func (*reportsScreen) title() string { return "INFORMES" }

// reportList devuelve los informes de la franquicia, del más reciente al más antiguo.
func reportList(m *Model) []engine.Report {
	rs := m.U.Player(PlayerID).Reports
	out := make([]engine.Report, 0, len(rs))
	for i := len(rs) - 1; i >= 0; i-- {
		out = append(out, rs[i])
	}
	return out
}

func (s *reportsScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	rs := reportList(m)
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	lw, _ := splitViewer(in.w)
	if len(rs) > 0 {
		s.split(m, rs, in.w, in.h) // ajusta el cursor y la reproducción al informe elegido
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch k := msg.String(); k {
		case "up", "k":
			s.list.cur--
		case "down", "j":
			s.list.cur++
		case "left", "right", "space", "r":
			s.replayKey(m, rs, k)
		case "e", "c", "g", "a", "x":
			if slices.ContainsFunc(s.acts(m, rs), func(a reportKey) bool { return a.key == k }) {
				s.act(m, k, rs)
			}
		}
	case clickMsg:
		lr, _ := s.split(m, rs, in.w, in.h)
		switch {
		case msg.X >= lw: // el visor no es una acción
		case msg.Y == in.h-1:
			if k := reportAt(s.acts(m, rs), msg.X); k != "" {
				s.act(m, k, rs)
			}
		case msg.Y < lr && s.list.top+msg.Y < len(rs):
			s.list.cur = s.list.top + msg.Y
		}
	}
	if len(rs) > 0 {
		lr, _ := s.split(m, rs, in.w, in.h)
		s.list.scroll(len(rs), lr)
	}
	return nil
}

// act ejecuta la acción de la tecla k sobre el informe elegido.
func (s *reportsScreen) act(m *Model, k string, rs []engine.Report) {
	if k == "g" {
		m.cur = scrGalaxy
		return
	}
	if len(rs) == 0 {
		return
	}
	r := s.selected(rs)
	switch k {
	case "e":
		m.openFleet(r.Coords, engine.MissionSpy)
	case "a":
		m.openFleet(r.Coords, engine.MissionAttack)
	case "x":
		m.openFleet(r.Coords, engine.MissionRecycle)
	case "c":
		if r.Target != "" {
			m.say("Esa posición ya tiene dueño. Colonizar sobre una filial ajena no figura en el reglamento.")
			return
		}
		m.openFleet(r.Coords, engine.MissionColonize)
	}
}

// acts son las acciones que aplican al informe elegido. Los de espionaje tienen siempre
// las mismas; los de combate, solo las que tienen sentido.
func (s *reportsScreen) acts(m *Model, rs []engine.Report) []reportKey {
	if len(rs) == 0 || !isBattle(s.selected(rs)) {
		return reportKeys
	}
	r := s.selected(rs)
	keys := []reportKey{{"e", "espiar"}}
	if r.Owner != m.U.Player(PlayerID).Name { // no se ataca lo propio
		keys = append(keys, reportKey{"a", "atacar"})
	}
	if sumRes(r.Debris) > 0 {
		keys = append(keys, reportKey{"x", "reciclar"})
	}
	return append(keys, reportKey{"g", "galaxia"})
}

// selected es el informe elegido (con el cursor dentro de rango).
func (s *reportsScreen) selected(rs []engine.Report) engine.Report {
	return rs[min(max(s.list.cur, 0), len(rs)-1)]
}

// split reparte la altura h del panel: la lista (lr filas, al menos 3 si las hay, y
// las que sobren sin quitar detalle) y el detalle, que ocupa el resto menos la
// línea de acciones. Devuelve las filas de la lista y las del detalle.
func (s *reportsScreen) split(m *Model, rs []engine.Report, w, h int) (lr, budget int) {
	if len(rs) == 0 {
		return 0, max(h-1, 0)
	}
	s.list.cur = min(max(s.list.cur, 0), len(rs)-1)
	s.rep.sync(m, reportID(rs[s.list.cur]))
	lw, _ := splitViewer(w)
	need := len(s.detail(m, rs[s.list.cur], lw, 1<<30, nil, false))
	lr = min(len(rs), max(3, h-1-need))
	return lr, max(h-1-lr, 0)
}

// reportID identifica un informe para saber si la reproducción es suya.
func reportID(r engine.Report) string {
	return fmt.Sprintf("%d|%s", r.At.UnixNano(), r.Coords.String())
}

func (s *reportsScreen) view(m *Model, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	rs := reportList(m)
	if len(rs) == 0 {
		return s.help(m, w, h)
	}
	lr, budget := s.split(m, rs, w, h)
	s.list.scroll(len(rs), lr)
	r := rs[s.list.cur]
	lw, _ := splitViewer(w)

	var b []string
	for i := s.list.top; i < s.list.top+lr; i++ {
		b = append(b, s.row(m, rs[i], i == s.list.cur, lw))
	}
	d := s.detail(m, r, lw, budget, sameSpot(rs, r), true)
	for len(d) < budget {
		d = append(d, "")
	}
	b = append(b, d...)
	b = append(b, cell(reportActions(m, s.acts(m, rs)), lw))
	scene, label := reportScene(r), fmt.Sprintf("run.report(%s)", r.Coords)
	if isBattle(r) {
		scene, label = battleScene(r, s.rep.at(m, len(r.Battle.Rounds)-1))
	}
	_, vw := splitViewer(w)
	var below []string
	if budget := h - min(h, vw/2); budget >= 4 && vw > 0 {
		below = s.summary(m, r, vw, budget)
	}
	return withViewerPanel(m, &s.art, strings.Join(b, "\n"), scene, label, below, w, h)
}

// summary es el resumen del informe elegido bajo el visor: objetivo, dueño, recursos,
// pecios y flota; en un combate, el resultado y el rival. Como mucho budget líneas.
func (s *reportsScreen) summary(m *Model, r engine.Report, w, budget int) []string {
	th := m.th()
	if isBattle(r) {
		text, c := battleOutcome(m, r)
		return fitBlocks(budget,
			wrapStyled(fg(c).Bold(true), text, w),
			kv(th, "Rival", battleRival(m, r), w),
			kv(th, "Fecha", loreDate(r.At)+" · "+r.Coords.String(), w),
			kv(th, "Botín", resList(r.Res), w))
	}
	target := r.Target
	if target == "" {
		target = "posición vacía"
	}
	owner := r.Owner
	if owner == "" {
		owner = "—"
	}
	blocks := [][]string{
		wrapStyled(fg(th.Accent).Bold(true), target+" · dueño "+owner, w),
		kv(th, "Posición", r.Coords.String()+" · "+loreDate(r.At), w),
		kv(th, "Campos", fmt.Sprintf("%d · %d °C · detalle %d", r.Fields, r.Temp, r.Detail), w),
		kv(th, "Recursos", resList(r.Res), w),
	}
	if sumRes(r.Debris) > 0 {
		blocks = append(blocks, kv(th, "Pecios", resList(r.Debris), w))
	}
	if r.Ships != nil {
		fleet := shipsSummary(r.Ships)
		if fleet == "" {
			fleet = "ninguna"
		}
		blocks = append(blocks, kv(th, "Flota", fleet, w))
	}
	return fitBlocks(budget, blocks...)
}

// row dibuja una fila de la lista: fecha, posición, objetivo y dueño.
func (s *reportsScreen) row(m *Model, r engine.Report, sel bool, w int) string {
	th := m.th()
	cursor, name := "  ", fg(th.Fg)
	if sel {
		cursor, name = fg(th.Accent).Bold(true).Render("▸ "), fg(th.Accent).Bold(true)
	}
	icon := fg(th.Accent2).Render("◉")
	target := name.Render(r.Target)
	if r.Target == "" {
		target = fg(th.Dim).Italic(true).Render("posición vacía")
	}
	owner := fg(th.Dim).Render("—")
	if r.Owner != "" {
		owner = fg(th.Dim).Render(r.Owner)
	}
	if isBattle(r) {
		text, c := battleOutcome(m, r)
		icon = fg(c).Render("⚔")
		target = name.Render("vs " + battleRival(m, r))
		owner = fg(c).Render(text)
	}
	const fixed = 2 + 2 + 16 + 1 + 10 + 1 + 1 // cursor, icono, fecha, posición y separadores
	tw := min(max(w-fixed-12, 8), 24)
	return cursor + icon + " " + cell(fg(th.Dim).Render(loreDate(r.At)), 16) + " " +
		cell(fg(th.Accent2).Render(r.Coords.String()), 10) + " " +
		cell(target, tw) + " " + cell(owner, max(w-fixed-tw, 0))
}

// detail arma el informe r en w columnas y, como mucho, budget líneas. Las listas
// que no caben se recortan con "+N más". Si sobra sitio, muestra los otros informes
// de la misma posición (hist).
func (s *reportsScreen) detail(m *Model, r engine.Report, w, budget int, hist []engine.Report, filler bool) []string {
	if isBattle(r) {
		return s.battle(m, r, w, budget)
	}
	th := m.th()
	target, owner := "posición vacía", "—"
	if r.Target != "" {
		target = r.Target
	}
	if r.Owner != "" {
		owner = r.Owner
	}
	head := []string{
		fg(th.Accent).Bold(true).Render("Objetivo  ") + fg(th.Fg).Render(target) +
			fg(th.Dim).Render("  ·  dueño ") + fg(th.Fg).Render(owner),
		fg(th.Dim).Render(fmt.Sprintf("Coordenadas %s · campos %d · temperatura %d °C · detalle %d",
			r.Coords, r.Fields, r.Temp, r.Detail)),
		"",
		fg(th.Accent2).Bold(true).Render("RECURSOS"),
		resLine(m, r.Res),
	}
	if r.Debris != (engine.Resources{}) {
		head = append(head, "", fg(th.Accent2).Bold(true).Render("PECIOS"), resLine(m, r.Debris))
	}

	note := func(known bool) string {
		switch {
		case r.Target == "":
			return "Posición vacía: nada que clasificar."
		case !known:
			return "Clasificado. Mejore Contrainteligencia o envíe más satélites."
		}
		return ""
	}
	nv := func(n int) string { return "nv " + strconv.Itoa(n) }
	act := section(m, "ACTIVOS", r.Buildings, note(r.Buildings != nil), w, nv)
	flota := section(m, "FLOTA", r.Ships, note(r.Ships != nil), w, func(n int) string { return "× " + strconv.Itoa(n) })
	idl := section(m, "I+D", r.Research, note(r.Research != nil), w, nv)

	blocks := [][]string{head, act, flota, idl, valuation(m, r, w)}
	total := len(blocks) - 1 // separadores en blanco
	flexRows := 0
	for _, b := range blocks {
		total += len(b)
	}
	for _, b := range blocks[1:4] {
		flexRows += len(b) - 1
	}
	if over := total - budget; over > 0 {
		per := max((flexRows-over)/3, 1)
		for i := 1; i <= 3; i++ {
			if rows := blocks[i][1:]; len(rows) > per {
				blocks[i] = append(blocks[i][:1:1], fitRows(m, rows, per)...)
			}
		}
	}

	var lines []string
	for i, b := range blocks {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, b...)
	}
	// Relleno con lo que sobra: cómo ver más detalle y, después, otros informes de la posición.
	fill := func(title string, rows []string) {
		if !filler {
			return
		}
		if n := min(len(rows), budget-len(lines)-2); n > 0 {
			lines = append(lines, "", fg(th.Accent2).Bold(true).Render(title))
			lines = append(lines, rows[:n]...)
		}
	}
	if r.Target != "" && r.Detail < 6 {
		hint := fmt.Sprintf("Detalle = Contrainteligencia + satélites / 2. Usted tiene %d de Contrainteligencia. ACTIVOS desde 2, FLOTA desde 4 e I+D desde 6.",
			m.U.Player(PlayerID).Research["counterintel"])
		fill("CÓMO VER MÁS", strings.Split(fg(th.Dim).Width(w).Render(hint), "\n"))
	}
	var others []string
	for _, x := range hist {
		others = append(others, fg(th.Dim).Render(loreDate(x.At))+"  "+resLine(m, x.Res))
	}
	fill("OTROS INFORMES DE ESTA POSICIÓN", others)
	return lines[:min(len(lines), budget)]
}

// section dibuja una lista de activos, naves o investigaciones: título y filas, en
// dos columnas si caben. Sin datos, una línea en Dim (note) o "Ninguno".
func section(m *Model, title string, counts map[string]int, note string, w int, label func(n int) string) []string {
	th := m.th()
	out := []string{fg(th.Accent2).Bold(true).Render(title)}
	var items []string
	for _, id := range byName(counts) {
		if n := counts[id]; n > 0 {
			items = append(items, fg(th.Fg).Render(defName(id))+" "+fg(th.Dim).Render(label(n)))
		}
	}
	switch {
	case note != "":
		out = append(out, fg(th.Dim).Italic(true).Render(note))
	case len(items) == 0:
		out = append(out, fg(th.Dim).Render("Ninguno"))
	default:
		out = append(out, grid(items, w)...)
	}
	return out
}

// grid pone las filas en dos columnas si caben en w; si no, una por línea.
func grid(items []string, w int) []string {
	cols, cw := 1, w
	if w >= 2*30+2 {
		cols, cw = 2, (w-2)/2
	}
	var out []string
	for i := 0; i < len(items); i += cols {
		line := cell(items[i], cw)
		if i+1 < len(items) && cols == 2 {
			line += "  " + cell(items[i+1], cw)
		}
		out = append(out, line)
	}
	return out
}

// fitRows deja n líneas: las primeras y, en la última, cuántas filas se han quedado fuera.
func fitRows(m *Model, rows []string, n int) []string {
	if len(rows) <= n {
		return rows
	}
	keep := max(n-1, 0)
	return append(rows[:keep:keep], fg(m.th().Dim).Render(fmt.Sprintf("+%d más", len(rows)-keep)))
}

// valuation es la frase de LEDGER-7 según el botín (suma de recursos) y la flota.
func valuation(m *Model, r engine.Report, w int) []string {
	loot := sumRes(r.Res)
	fleet := 0
	for _, n := range r.Ships {
		fleet += n
	}
	var text string
	switch {
	case r.Target == "":
		text = "Posición vacía apta para filial. Recomiendo colonizarla antes de que lo haga otra franquicia."
	case loot < reportLoot:
		text = "Botín escaso. No compensa el Plasma del viaje. Recomiendo no mencionarlo en la junta."
	case r.Ships != nil && fleet < reportGuarded:
		text = "Objetivo rentable y desprotegido. Recomiendo una adquisición hostil (M4)."
	default:
		text = "Objetivo rentable, pero con flota a la vista o sin clasificar. Antes de atacar, envíe más satélites."
	}
	return ledgerBlock(m, text, w)
}

// ledgerBlock pone la valoración LEDGER-7 text en w columnas, con su título.
func ledgerBlock(m *Model, text string, w int) []string {
	th := m.th()
	return append([]string{fg(th.Accent2).Bold(true).Render("VALORACIÓN LEDGER-7")},
		strings.Split(fg(th.Fg).Italic(true).Width(w).Render(text), "\n")...)
}

// resLine pone Ferrita, Silicio cuántico y Plasma con num.
func resLine(m *Model, v engine.Resources) string {
	th := m.th()
	var parts []string
	for i, a := range resAbbr {
		parts = append(parts, fg(th.Accent2).Render(a)+" "+fg(th.Fg).Render(num(v[i])))
	}
	return strings.Join(parts, "   ")
}

// help es la pantalla sin informes: cómo conseguirlos y lo que le falta a la filial
// para fabricar satélites espía. A la derecha, la filial en 3D.
func (s *reportsScreen) help(m *Model, w, h int) string {
	th := m.th()
	p := m.Planet()
	lw, _ := splitViewer(w)
	say := func(t string) []string {
		return strings.Split(fg(th.Fg).Width(lw).Render(t), "\n")
	}
	lines := []string{fg(th.Accent).Bold(true).Render("Sin informes de Due diligence.")}
	lines = append(lines, say("LEDGER-7: No tengo nada que archivar. Un informe es lo que se averigua de otra franquicia sin que ella lo note. Todavía no hemos espiado a nadie: qué tranquilidad, qué poco rentable.")...)
	lines = append(lines, "", fg(th.Accent2).Bold(true).Render("CÓMO CONSEGUIRLOS"))
	lines = append(lines, say("1. Astillero orbital. Sin astillero no hay naves.")...)
	lines = append(lines, say("2. Satélite espía. Fabríquelo en el astillero desde FLOTA.")...)
	lines = append(lines, say("3. Due diligence. Envíelo desde GALAXIA o FLOTA; el viaje cuesta Plasma.")...)

	pl := m.U.Player(PlayerID)
	probe, _ := engine.Def("probe")
	lines = append(lines, "", fg(th.Accent2).Bold(true).Render("REQUISITOS DEL SATÉLITE ESPÍA"))
	for _, req := range byName(probe.Requires) {
		have := p.Buildings[req] + pl.Research[req]
		st := fg(th.Good).Render("cumplido")
		if have < probe.Requires[req] {
			st = fg(th.Warn).Render("pendiente")
		}
		lines = append(lines, fmt.Sprintf("%-24s nv %d / %d  %s", defName(req), have, probe.Requires[req], st))
	}
	lines = append(lines, "", fg(th.Dim).Render("Plasma en "+p.Name+": "+num(p.Res[engine.Plasma])))

	bl := p.Buildings
	st := art.PlanetState{
		Mines:   bl["ferrite_mine"] + bl["silicon_mine"] + bl["plasma_extractor"],
		Factory: bl["factory"],
		Grid:    bl["grid_plant"],
	}
	body := strings.Join(lines[:min(len(lines), h)], "\n")
	return withViewer(m, &s.art, body, art.Planet(st), "run.filial("+p.ID+")", w, h)
}

// reportActions es la línea de acciones, la última del panel.
func reportActions(m *Model, keys []reportKey) string {
	th := m.th()
	var parts []string
	for _, k := range keys {
		parts = append(parts, fg(th.Accent).Bold(true).Render(k.key)+fg(th.Dim).Render(" "+k.label))
	}
	return strings.Join(parts, fg(th.Dim).Render(reportSep)) + fg(th.Dim).Render("  ·  ↑↓ elegir")
}

// reportAt devuelve la tecla de la acción bajo la columna x de la línea de acciones.
func reportAt(keys []reportKey, x int) string {
	at := 0
	for _, k := range keys {
		n := lipgloss.Width(k.key + " " + k.label)
		if x >= at && x < at+n {
			return k.key
		}
		at += n + lipgloss.Width(reportSep)
	}
	return ""
}

// reportScene es la filial espiada: las minas, la fábrica y la Red de su último informe.
// Sin edificios, un planeta desnudo.
func reportScene(r engine.Report) art.Scene {
	b := r.Buildings
	return art.Planet(art.PlanetState{
		Mines:   b["ferrite_mine"] + b["silicon_mine"] + b["plasma_extractor"],
		Factory: b["factory"],
		Grid:    b["grid_plant"],
	})
}

// sameSpot son los otros informes de la posición de r, del más reciente al más antiguo.
func sameSpot(rs []engine.Report, r engine.Report) []engine.Report {
	var out []engine.Report
	for _, x := range rs {
		if x.Coords == r.Coords && x.At != r.At {
			out = append(out, x)
		}
	}
	return out
}

// byName devuelve los ids de un mapa ordenados por nombre (para que la pantalla no cambie).
func byName(counts map[string]int) []string {
	ids := slices.Sorted(maps.Keys(counts))
	slices.SortStableFunc(ids, func(a, b string) int { return strings.Compare(defName(a), defName(b)) })
	return ids
}

// defName es el nombre de un edificio, investigación o nave.
func defName(id string) string {
	if d, ok := engine.Def(id); ok {
		return d.Name
	}
	return id
}

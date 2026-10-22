package tui

import (
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// ACTIVOS e I+D son la misma lista sobre distintos datos. itemList la dibuja y la
// gobierna; cada pantalla le pasa su listSpec.

// listDetail son las líneas que se reservan bajo la lista para la ficha del
// seleccionado (con su línea en blanco). La lista usa el resto, hasta que quepan
// todos sus elementos.
const listDetail = 12

var resAbbr = [3]string{"FE", "SQ", "PL"}

// wideRow es el ancho de datos desde el que la lista añade la columna de producción.
const wideRow = 81

// listSpec es lo que distingue ACTIVOS de I+D.
type listSpec struct {
	items  []engine.ItemDef
	level  func(m *Model, id string) int
	job    func(m *Model) *engine.Job // lo que está en cola
	build  string                     // comando de construir o investigar
	cancel string                     // comando de cancelar
	verb   string                     // "construir" o "investigar"
	// scene es el modelo 3D del elemento seleccionado (nil = sin visor).
	scene func(m *Model, id string, level int) art.Scene
	// effects dice qué da subir el elemento un nivel; pv es el antes y el después.
	effects func(m *Model, def engine.ItemDef, pv engine.Preview) []string
	// extra es el bloque de datos bajo la ficha: el contexto de toda la lista.
	extra func(m *Model, lw int) []string
}

// itemList es el cursor, el desplazamiento de la lista y su visor 3D.
type itemList struct {
	cur, top int
	art      viewer
}

// listRows son las filas de la lista para n elementos en un panel de h líneas.
func listRows(h, n int) int { return min(n, max(h-listDetail, 1)) }

// update aplica teclas (↑↓ jk, ↵, x) y clics. Las acciones van por m.apply.
func (l *itemList) update(m *Model, msg tea.Msg, sp listSpec) tea.Cmd {
	_, _, panel, _ := layout(m.w, m.h)
	rows := listRows(panel.inner().h, len(sp.items))
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			l.cur--
		case "down", "j":
			l.cur++
		case "enter":
			m.apply(sp.build, sp.items[l.cur].ID)
		case "x":
			id := sp.items[l.cur].ID
			if j := sp.job(m); j != nil && j.Item == id {
				m.apply(sp.cancel, id)
			} else {
				m.say("Ese elemento no está en cola. No cancelo lo que no se ha pedido.")
			}
		}
	case clickMsg:
		// Un clic en otra fila la selecciona; en la ya seleccionada, la ejecuta.
		// Los clics sobre el visor (a la derecha) no son filas.
		lw, _ := splitViewer(panel.inner().w)
		row := l.top + msg.Y
		if msg.X < lw && msg.Y < rows && row < len(sp.items) {
			if row == l.cur {
				m.apply(sp.build, sp.items[row].ID)
			}
			l.cur = row
		}
	}
	l.scroll(len(sp.items), rows)
	return nil
}

// view dibuja las filas visibles, la ficha del seleccionado y el bloque de datos,
// en w×h. El visor, si cabe, va a la derecha con los niveles siguientes debajo.
func (l *itemList) view(m *Model, sp listSpec, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	lw, _ := splitViewer(w)
	rows := listRows(h, len(sp.items))
	l.scroll(len(sp.items), rows)

	var b []string
	for i := l.top; i < min(l.top+rows, len(sp.items)); i++ {
		b = append(b, l.row(m, sp, i, lw))
	}
	def := sp.items[l.cur]
	b = append(b, "")
	b = append(b, l.detail(m, sp, def, lw)...)
	if sp.extra != nil {
		b = append(b, "")
		b = append(b, sp.extra(m, lw)...)
	}
	body := lipgloss.NewStyle().MaxWidth(lw).MaxHeight(h).Render(strings.Join(b, "\n"))
	if sp.scene == nil {
		return body
	}
	lvl := sp.level(m, def.ID)
	return withViewerPanel(m, &l.art, body, sp.scene(m, def.ID, lvl), fmt.Sprintf("run.%s(nv%d)", def.ID, lvl),
		levelTable(m, def.ID, lvl), w, h)
}

// detail es la ficha del elemento: lore, qué da subir un nivel, tiempo, requisitos
// y lo que desbloquea. Cada línea cabe en lw celdas.
func (l *itemList) detail(m *Model, sp listSpec, def engine.ItemDef, lw int) []string {
	th := m.th()
	lvl := sp.level(m, def.ID)
	pv := m.U.NextLevel(m.Planet(), def.ID)

	b := []string{fg(th.Accent).Bold(true).Render(def.Name) + fg(th.Dim).Render(fmt.Sprintf("  nv %d", lvl))}
	if def.Desc != "" {
		for _, s := range wrapText("“"+def.Desc+"”", lw) {
			b = append(b, fg(th.Dim).Italic(true).Render(s))
		}
	}
	if sp.effects != nil {
		for _, e := range sp.effects(m, def, pv) {
			b = append(b, wrapStyled(fg(th.Fg), e, lw)...)
		}
	}
	b = append(b, fg(th.Fg).Render("Tiempo: "+dur(pv.Time)))
	if miss := missing(m, def.ID); len(miss) > 0 {
		b = append(b, wrapStyled(fg(th.Warn), "Requiere: "+strings.Join(miss, ", "), lw)...)
	} else {
		b = append(b, fg(th.Good).Render("Requisitos cumplidos"))
	}
	if un := unlockNames(def.ID); len(un) > 0 {
		b = append(b, wrapStyled(fg(th.Fg), "Desbloquea: "+strings.Join(un, ", "), lw)...)
	}
	return append(b, fg(th.Dim).Render("↵ "+sp.verb+" · x cancelar · ↑↓ elegir"))
}

// row dibuja la fila i en una sola línea: cursor, nombre, nivel, producción (si
// hay ancho), coste del siguiente nivel y el estado: cola, requisitos, Red o, si
// no hay nada más que decir, cuánto tardará el siguiente nivel.
func (l *itemList) row(m *Model, sp listSpec, i, lw int) string {
	th := m.th()
	p := m.Planet()
	def := sp.items[i]
	lvl := sp.level(m, def.ID)
	miss := missing(m, def.ID)
	eff := redEff(m, p)

	base, name := fg(th.Fg), fg(th.Fg)
	if len(miss) > 0 {
		base, name = fg(th.Dim), fg(th.Dim)
	}
	cursor := "  "
	if i == l.cur {
		cursor = fg(th.Accent).Bold(true).Render("▸ ")
		name = fg(th.Accent).Bold(true)
	}

	// La última columna es lo que más importa en cada caso: progreso si está en
	// cola, requisitos si faltan, la Red si le falta y, si no, lo que tardará.
	tail := base.Render(dur(m.U.Duration(p, def.ID, lvl+1)))
	switch j := sp.job(m); {
	case j != nil && j.Item == def.ID:
		total := m.U.Duration(p, def.ID, j.Level)
		left := max(j.End.Sub(m.U.Now), 0)
		prog := min(max(1-float64(left)/float64(total), 0), 1)
		tail = fg(th.Accent2).Render(fx.Bar(prog, 10)) + " " + fg(th.Fg).Render(dur(left))
	case len(miss) > 0:
		tail = fg(th.Dim).Render(fmt.Sprintf("faltan %d", len(miss))) // los nombres, en la ficha
	case lvl > 0 && producer(def) && eff < 1:
		tail = fg(th.Warn).Render("falta Red")
	case def.Energy > 0 && eff < 1:
		tail = fg(th.Accent).Render("◆ recomendado")
	}

	var costs []string
	for r, v := range engine.Cost(def.ID, lvl+1) {
		if v == 0 {
			continue
		}
		st := base
		if p.Res[r] < v {
			st = fg(th.Bad)
		}
		costs = append(costs, st.Render(resAbbr[r]+" "+num(v)))
	}

	// Con poco ancho se va la producción y el coste cabe en menos; el estado siempre va.
	line := cursor + cell(name.Render(def.Name), 24) + " " + cell(base.Render(fmt.Sprintf("nv %d", lvl)), 5) + " "
	costW := 21
	if lw >= wideRow {
		line += cell(producedText(m, def, base), 12) + " "
		costW = 26
	}
	return line + cell(strings.Join(costs, " "), costW) + " " + tail
}

// producedText es lo que produce ahora mismo una mina o un extractor: su aporte a
// m.U.Rates(p), con la eficiencia de la Red. Vacío si el elemento no produce.
func producedText(m *Model, def engine.ItemDef, st lipgloss.Style) string {
	if !producer(def) {
		return ""
	}
	p := m.Planet()
	off := *p
	off.Buildings = maps.Clone(p.Buildings)
	off.Buildings[def.ID] = 0
	with, without := m.U.Rates(p), m.U.Rates(&off)
	for r := range def.Produces {
		if def.Produces[r] > 0 {
			return st.Render(fmt.Sprintf("+%s %s/h", num(with[r]-without[r]), resAbbr[r]))
		}
	}
	return ""
}

// producer dice si el edificio produce recursos (minas y extractor).
func producer(def engine.ItemDef) bool {
	return def.Produces[0] > 0 || def.Produces[1] > 0 || def.Produces[2] > 0
}

// redEff es la eficiencia de la Red de p: 1 si genera lo que consume.
func redEff(m *Model, p *engine.Planet) float64 {
	prod, cons := m.U.Energy(p)
	return efficiency(prod, cons)
}

func efficiency(prod, cons float64) float64 {
	if cons <= prod {
		return 1
	}
	return prod / cons
}

// pct pasa una fracción a porcentaje entero.
func pct(f float64) int { return int(math.Round(f * 100)) }

// scroll deja el cursor dentro de [0, n) y desplaza la lista para que siempre se vea.
func (l *itemList) scroll(n, rows int) {
	l.cur = min(max(l.cur, 0), n-1)
	if l.cur < l.top {
		l.top = l.cur
	}
	if l.cur >= l.top+rows {
		l.top = l.cur - rows + 1
	}
	l.top = min(l.top, max(n-rows, 0))
}

// missing lista los requisitos que faltan para construir o investigar id.
func missing(m *Model, id string) []string {
	return engine.Missing(m.U.Player(PlayerID), m.Planet(), id)
}

// cell ocupa exactamente w celdas: recorta lo que sobra y rellena lo que falta.
func cell(s string, w int) string {
	s = lipgloss.NewStyle().MaxWidth(w).Render(s)
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
}

// wrapText parte s en líneas de como mucho w celdas, por palabras.
func wrapText(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	return strings.Split(ansi.Wrap(s, w, ""), "\n")
}

// wrapStyled es wrapText con un estilo para cada línea.
func wrapStyled(st lipgloss.Style, s string, w int) []string {
	var out []string
	for _, l := range wrapText(s, w) {
		out = append(out, st.Render(l))
	}
	return out
}

// levelTable son los tres niveles siguientes de id, con su coste y su tiempo, y el
// tiempo de los tres juntos. Va bajo el visor.
func levelTable(m *Model, id string, lvl int) []string {
	th := m.th()
	p := m.Planet()
	b := []string{fg(th.Accent2).Bold(true).Render("PRÓXIMOS NIVELES")}
	var total time.Duration
	for l := lvl + 1; l <= lvl+3; l++ {
		var parts []string
		for r, v := range engine.Cost(id, l) {
			parts = append(parts, resAbbr[r]+" "+num(v))
		}
		t := m.U.Duration(p, id, l)
		total += t
		b = append(b, fg(th.Fg).Render(fmt.Sprintf("nv %-3d %-30s %s", l, strings.Join(parts, "  "), dur(t))))
	}
	return append(b, "", fg(th.Dim).Render("Los tres juntos: "+dur(total)))
}

// unlockNames son los nombres de lo que requiere id.
func unlockNames(id string) []string {
	var out []string
	for _, u := range engine.Unlocks(id) {
		if d, ok := engine.Def(u); ok {
			out = append(out, d.Name)
		}
	}
	return out
}

// assetsScreen es ACTIVOS: los edificios de la filial.
type assetsScreen struct{ list itemList }

func (*assetsScreen) title() string { return "ACTIVOS" }

func (s *assetsScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	return s.list.update(m, msg, assetsSpec)
}

func (s *assetsScreen) view(m *Model, w, h int) string {
	return s.list.view(m, assetsSpec, w, h)
}

var assetsSpec = listSpec{
	items:   engine.Data.Buildings,
	level:   func(m *Model, id string) int { return m.Planet().Buildings[id] },
	job:     func(m *Model) *engine.Job { return m.Planet().Build },
	build:   engine.CmdBuild,
	cancel:  engine.CmdCancelBuild,
	verb:    "construir",
	effects: buildEffects,
	extra:   planetExtra,
	scene: func(m *Model, id string, level int) art.Scene {
		progress := -1.0
		if j := m.Planet().Build; j != nil && j.Item == id {
			total := m.U.Duration(m.Planet(), id, j.Level)
			left := max(j.End.Sub(m.U.Now), 0)
			progress = min(max(1-float64(left)/float64(total), 0), 1)
		}
		return art.Building(id, level, progress)
	},
}

// buildEffects dice qué da subir un edificio: su producción, la Red, la capacidad
// o la velocidad que añade.
func buildEffects(_ *Model, def engine.ItemDef, pv engine.Preview) []string {
	var out []string
	// La ganancia de un productor cuenta con la Red de después de subirlo: el
	// consumo nuevo también baja la eficiencia.
	nextEff := efficiency(pv.NextProd, pv.NextCons)
	for r, v := range def.Produces {
		if v == 0 {
			continue
		}
		s := fmt.Sprintf("nv %d → %d: +%s %s/h", pv.Level-1, pv.Level, num(pv.NextRates[r]-pv.Rates[r]), resAbbr[r])
		if nextEff < 1 {
			s += fmt.Sprintf(" (con la Red actual al %d %%)", pct(nextEff))
		}
		out = append(out, s)
	}
	switch {
	case def.Energy > 0:
		out = append(out, fmt.Sprintf("Red generada +%s", num(pv.NextProd-pv.Prod)))
		if eff := efficiency(pv.Prod, pv.Cons); eff < 1 {
			out = append(out, fmt.Sprintf("◆ recomendado: la Red actual cubre el %d %% de lo que consume la filial", pct(eff)))
		}
	case def.Energy < 0:
		out = append(out, fmt.Sprintf("Red: consume +%s", num(pv.NextCons-pv.Cons)))
	}
	for r, v := range def.Stores {
		if v > 0 {
			out = append(out, fmt.Sprintf("Capacidad %s → %s %s", num(pv.Capacity[r]), num(pv.NextCap[r]), resNames[r]))
		}
	}
	switch def.ID {
	case "factory":
		out = append(out, fmt.Sprintf("obras un %d %% más rápidas", pct(pv.NextBuild/pv.BuildDiv-1)))
	case "shipyard":
		out = append(out, fmt.Sprintf("naves y defensas un %d %% más rápidas", pct(pv.NextYard/pv.YardDiv-1)))
	case "lab":
		out = append(out, fmt.Sprintf("investigaciones un %d %% más rápidas", pct(pv.NextLab/pv.LabDiv-1)))
	}
	return out
}

// planetExtra es el bloque bajo la ficha de ACTIVOS: la Red de la filial y lo que
// produce y almacena cada recurso. Así se ve por qué una mina trabaja al 0 %.
func planetExtra(m *Model, lw int) []string {
	th := m.th()
	p := m.Planet()
	prod, cons := m.U.Energy(p)
	eff := efficiency(prod, cons)

	b := []string{fg(th.Accent2).Bold(true).Render("RED DE LA FILIAL")}
	redSt := fg(th.Good)
	if eff < 1 {
		redSt = fg(th.Bad)
	}
	b = append(b, redSt.Render(fmt.Sprintf("generada %s · consumida %s · eficiencia %d %%", num(prod), num(cons), pct(eff))))
	b = append(b, "", fg(th.Accent2).Bold(true).Render("PRODUCCIÓN Y ALMACÉN"))
	rate, capa := m.U.Rates(p), engine.Capacity(p)
	for i, name := range resNames {
		fill := min(p.Res[i]/capa[i], 1)
		b = append(b, fmt.Sprintf("%-16s %12s  %s %3d %%", name, "+"+num(rate[i])+"/h",
			fg(th.Accent2).Render(fx.Bar(fill, 12)), pct(fill)))
	}
	if j := p.Build; j != nil {
		name := j.Item
		if d, ok := engine.Def(j.Item); ok {
			name = d.Name
		}
		left := max(j.End.Sub(m.U.Now), 0)
		b = append(b, wrapStyled(fg(th.Accent2), fmt.Sprintf("En obra: %s nv %d · restante %s", name, j.Level, dur(left)), lw)...)
	} else {
		b = append(b, fg(th.Dim).Render("Sin obras en curso: capacidad ociosa."))
	}

	// Por qué una mina no produce: sale aquí porque es lo que no se entiende al empezar.
	b = append(b, "", fg(th.Accent2).Bold(true).Render("CÓMO PRODUCE UNA MINA"))
	for _, s := range []string{
		"1. Consume Red: minas y extractor gastan Red mientras trabajan.",
		"2. La Red la da el Nodo de la Red, según su nivel.",
		"3. Si la Red no cubre lo que consumen, todos trabajan al % que haya.",
	} {
		b = append(b, wrapStyled(fg(th.Fg), s, lw)...)
	}
	switch {
	case prod == 0 && cons > 0:
		b = append(b, wrapStyled(fg(th.Warn), "Ahora mismo no hay Red: sin Nodo de la Red, las minas y el extractor no producen más que la renta base.", lw)...)
	case eff < 1:
		b = append(b, fg(th.Warn).Render(fmt.Sprintf("Ahora mismo la Red cubre el %d %% del consumo.", pct(eff))))
	default:
		b = append(b, fg(th.Good).Render("Ahora mismo la Red cubre el consumo: nada que arreglar."))
	}
	return b
}

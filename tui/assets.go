package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// ACTIVOS e I+D son la misma lista sobre distintos datos. itemList la dibuja y la
// gobierna; cada pantalla le pasa su listSpec.

// listDetail son las líneas bajo la lista: una en blanco y cuatro de detalle.
const listDetail = 5

var resAbbr = [3]string{"FE", "SQ", "PL"}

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
}

// itemList es el cursor, el desplazamiento de la lista y su visor 3D.
type itemList struct {
	cur, top int
	art      viewer
}

// update aplica teclas (↑↓ jk, ↵, x) y clics. Las acciones van por m.apply.
func (l *itemList) update(m *Model, msg tea.Msg, sp listSpec) tea.Cmd {
	_, _, panel, _ := layout(m.w, m.h)
	rows := listRows(panel.inner().h)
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

// view dibuja las filas visibles y el detalle del elemento seleccionado, en w×h.
func (l *itemList) view(m *Model, sp listSpec, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	th := m.th()
	rows := listRows(h)
	l.scroll(len(sp.items), rows)

	var b []string
	for i := l.top; i < min(l.top+rows, len(sp.items)); i++ {
		b = append(b, l.row(m, sp, i))
	}
	def := sp.items[l.cur]
	b = append(b, "",
		fg(th.Accent).Bold(true).Render(def.Name)+fg(th.Dim).Render(fmt.Sprintf("  nv %d", sp.level(m, def.ID))),
		fg(th.Dim).Italic(true).Render("“"+def.Desc+"”"),
	)
	if miss := missing(m, def.ID); len(miss) > 0 {
		b = append(b, fg(th.Warn).Render("Requisitos pendientes: "+strings.Join(miss, ", ")))
	} else {
		b = append(b, fg(th.Good).Render("Requisitos cumplidos"))
	}
	b = append(b, fg(th.Dim).Render("↵ "+sp.verb+" · x cancelar · ↑↓ elegir"))
	body := lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(strings.Join(b, "\n"))
	if sp.scene == nil {
		return body
	}
	lvl := sp.level(m, def.ID)
	return withViewer(m, &l.art, body, sp.scene(m, def.ID, lvl), fmt.Sprintf("run.%s(nv%d)", def.ID, lvl), w, h)
}

// row dibuja la fila i en una sola línea: cursor, nombre, nivel, duración del
// siguiente nivel, estado (barra de cola o requisitos) y coste del siguiente nivel.
func (l *itemList) row(m *Model, sp listSpec, i int) string {
	th := m.th()
	p := m.Planet()
	def := sp.items[i]
	lvl := sp.level(m, def.ID)
	miss := missing(m, def.ID)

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
	// cola, requisitos si faltan y, si no, lo que tardará.
	tail := base.Render(dur(m.U.Duration(p, def.ID, lvl+1)))
	switch j := sp.job(m); {
	case j != nil && j.Item == def.ID:
		total := m.U.Duration(p, def.ID, j.Level)
		left := max(j.End.Sub(m.U.Now), 0)
		prog := min(max(1-float64(left)/float64(total), 0), 1)
		tail = fg(th.Accent2).Render(fx.Bar(prog, 10)) + " " + fg(th.Fg).Render(dur(left))
	case len(miss) > 0:
		tail = fg(th.Dim).Render("requiere: " + strings.Join(miss, ", "))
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

	// Columnas por prioridad: en el panel mínimo (64 celdas, terminal de 80) caben
	// nombre, nivel, coste y duración; el progreso de la cola, en terminales más anchas
	// (y siempre en RESUMEN).
	return cursor +
		cell(name.Render(def.Name), 24) + " " +
		cell(base.Render(fmt.Sprintf("nv %d", lvl)), 5) + " " +
		cell(strings.Join(costs, " "), 22) + " " +
		tail
}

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

// listRows son las filas que caben en un panel de h líneas.
func listRows(h int) int { return max(h-listDetail, 1) }

// missing lista los requisitos que faltan para construir o investigar id.
func missing(m *Model, id string) []string {
	return engine.Missing(m.U.Player(PlayerID), m.Planet(), id)
}

// cell ocupa exactamente w celdas: recorta lo que sobra y rellena lo que falta.
func cell(s string, w int) string {
	s = lipgloss.NewStyle().MaxWidth(w).Render(s)
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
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
	items:  engine.Data.Buildings,
	level:  func(m *Model, id string) int { return m.Planet().Buildings[id] },
	job:    func(m *Model) *engine.Job { return m.Planet().Build },
	build:  engine.CmdBuild,
	cancel: engine.CmdCancelBuild,
	verb:   "construir",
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

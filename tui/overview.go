package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// overviewScreen es el RESUMEN: recursos, Red y colas de la filial, y debajo los
// OBJETIVOS de LEDGER-7. Bajo el visor, la producción y los almacenes.
type overviewScreen struct {
	rollers [3]fx.Roller // contadores que "ruedan" hacia el valor real
	art     viewer       // la filial en 3D
}

func (*overviewScreen) title() string { return "RESUMEN" }

// update: ↵ lleva a la pantalla del paso actual; un clic en su título, también.
func (s *overviewScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "enter" {
			overviewKey(m)
		}
	case clickMsg:
		in := s.inner(m)
		if lw, _ := splitViewer(in.w); msg.X < lw && msg.Y == s.guideRow(m, in) {
			overviewKey(m)
		}
	}
	return nil
}

// inner es la zona útil del panel, como la ve la pantalla al dibujarse.
func (s *overviewScreen) inner(m *Model) rect {
	_, _, panel, _ := layout(m.w, m.h)
	return panel.inner()
}

// guideRow es la fila de la columna de datos donde está el paso actual (-1 si no hay).
// Usa los valores reales de almacén: la altura no depende de ellos.
func (s *overviewScreen) guideRow(m *Model, in rect) int {
	lw, _ := splitViewer(in.w)
	if lw <= 0 || in.h <= 0 {
		return -1
	}
	_, cur := s.column(m, lw, in.h, m.Planet().Res)
	return cur
}

func (s *overviewScreen) view(m *Model, w, h int) string {
	p := m.Planet()
	lw, vw := splitViewer(w)
	var amt [3]float64
	for i := range amt {
		amt[i] = p.Res[i]
		if !m.Cfg.Calm {
			amt[i] = s.rollers[i].Step(amt[i])
		}
	}
	col, _ := s.column(m, lw, h, amt)
	st := art.PlanetState{
		Mines:   p.Buildings["ferrite_mine"] + p.Buildings["silicon_mine"] + p.Buildings["plasma_extractor"],
		Factory: p.Buildings["factory"],
		Grid:    p.Buildings["grid_plant"],
	}
	return withViewerPanel(m, &s.art, strings.Join(col, "\n"), art.Planet(st), "run.filial("+p.ID+")",
		below(m, vw), w, h)
}

// column dibuja la columna de datos en w×h celdas: recursos (con amt como cifras
// mostradas), Red, colas y OBJETIVOS en lo que sobre. Devuelve también la fila
// del paso actual (-1 si no hay ninguno).
func (s *overviewScreen) column(m *Model, w, h int, amt [3]float64) ([]string, int) {
	th := m.th()
	p := m.Planet()
	rate, capa := m.U.Rates(p), engine.Capacity(p)

	var b []string
	franchise := ""
	if pl := m.U.Player(PlayerID); pl != nil {
		franchise = pl.Name
	}
	used := 0
	for _, n := range p.Buildings {
		used += n
	}
	campos := fmt.Sprintf("%d/%d", used, p.Fields)
	if p.Fields == 0 {
		campos = fmt.Sprintf("%d (sin límite)", used)
	}
	b = append(b, fg(th.Accent).Bold(true).Render(p.Name)+fg(th.Dim).Render("  franquicia "+franchise),
		fg(th.Dim).Render(fmt.Sprintf("%s · campos %s · temperatura %d °C", p.Coords, campos, p.Temp)), "")

	b = append(b, fg(th.Accent2).Bold(true).Render("RECURSOS"))
	for i, name := range resNames {
		st := fg(th.Fg)
		if p.Res[i] > capa[i]*0.9 {
			st = fg(th.Warn)
		}
		b = append(b, fmt.Sprintf("%-16s %s %s %s",
			name,
			st.Render(fmt.Sprintf("%11s", num(amt[i]))), // se rellena antes de dar color
			fg(th.Accent2).Render(fx.Bar(p.Res[i]/capa[i], 16)),
			fg(th.Dim).Render(fmt.Sprintf("%12s", "+"+num(rate[i])+"/h")),
		))
	}

	prod, cons := m.U.Energy(p)
	eff := 1.0
	red := fg(th.Good)
	if cons > prod {
		eff = prod / cons
		red = fg(th.Bad)
	}
	b = append(b, "", fg(th.Accent2).Bold(true).Render("RED"),
		red.Render(fmt.Sprintf("generada %s · consumida %s · eficiencia %d %%", num(prod), num(cons), int(eff*100))))
	if cons > prod {
		for _, l := range wrapText(deficitLine(m, prod, cons), w) {
			b = append(b, fg(th.Bad).Bold(true).Render(l))
		}
	}

	b = append(b, "", fg(th.Accent2).Bold(true).Render("COLAS"))
	b = append(b, queueLines(m, "Obra", p.Build)...)
	b = append(b, queueLines(m, "I+D", m.U.Player(PlayerID).Lab)...)
	b = append(b, "")

	b = fit(b, w, h)
	guide, cur := guideLines(m, w, h-len(b))
	if cur >= 0 {
		cur += len(b)
	}
	return append(b, guide...), cur
}

// below es el panel bajo el visor (w celdas): lo que produce cada recurso, su
// almacén y cuánto tarda en llenarse, y la Red con su eficiencia.
func below(m *Model, w int) []string {
	th := m.th()
	p := m.Planet()
	rate, capa := m.U.Rates(p), engine.Capacity(p)
	b := []string{fg(th.Accent2).Bold(true).Render("PRODUCCIÓN REAL Y ALMACENES")}
	for i := range resNames {
		status := fg(th.Dim).Render("sin producción")
		switch {
		case p.Res[i] >= capa[i]:
			status = fg(th.Warn).Bold(true).Render("LLENO")
		case rate[i] > 0:
			hours := (capa[i] - p.Res[i]) / rate[i]
			left := "más de un año"
			if hours < 24*365 {
				left = dur(time.Duration(hours * float64(time.Hour)))
			}
			status = fg(th.Dim).Render("llena en " + left)
		}
		b = append(b, fmt.Sprintf("%-2s %11s/h  %s / %s  %s", resAbbr[i], "+"+num(rate[i]),
			num(p.Res[i]), num(capa[i]), status))
	}
	prod, cons := m.U.Energy(p)
	eff, red := 100.0, fg(th.Good)
	if cons > prod {
		eff, red = prod/cons*100, fg(th.Bad)
	}
	b = append(b, "", fg(th.Accent2).Bold(true).Render("RED"),
		red.Render(fmt.Sprintf("generada %s · consumida %s · eficiencia %d %%", num(prod), num(cons), int(eff))))
	if cons > prod {
		b = append(b, fg(th.Dim).Render("Sin Red suficiente, todas las minas trabajan a media jornada."))
	}
	var out []string
	for _, l := range b {
		out = append(out, wrapText(l, w)...)
	}
	return out
}

// queueLines dibuja una cola: su nombre y, debajo, la barra y el tiempo restante.
// Sin trabajo, una sola línea en Dim.
func queueLines(m *Model, label string, j *engine.Job) []string {
	th := m.th()
	if j == nil {
		msg := "Sin investigaciones en curso"
		if label == "Obra" {
			msg = "Sin obras en curso: capacidad ociosa"
		}
		return []string{fg(th.Dim).Render(fmt.Sprintf("%-4s %s", label, msg))}
	}
	name := j.Item
	if d, ok := engine.Def(j.Item); ok {
		name = d.Name
	}
	total := m.U.Duration(m.Planet(), j.Item, j.Level)
	left := max(j.End.Sub(m.U.Now), 0)
	prog := min(max(1-float64(left)/float64(total), 0), 1)
	return []string{
		fmt.Sprintf("%-4s %s %s", label, name, fg(th.Dim).Render("nv."+strconv.Itoa(j.Level))),
		fmt.Sprintf("     %s %s %s", fg(th.Accent2).Render(fx.Bar(prog, 16)),
			fmt.Sprintf("%3d %%", int(prog*100)),
			fg(th.Dim).Render("restante "+dur(left))),
	}
}

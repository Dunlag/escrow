package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// overviewScreen es el RESUMEN: recursos, Red y colas de la filial.
type overviewScreen struct {
	rollers [3]fx.Roller // contadores que "ruedan" hacia el valor real
	art     viewer       // la filial en 3D
}

func (*overviewScreen) title() string                        { return "RESUMEN" }
func (*overviewScreen) update(m *Model, msg tea.Msg) tea.Cmd { return nil }

func (s *overviewScreen) view(m *Model, w, h int) string {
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
		amount := p.Res[i]
		if !m.Cfg.Calm {
			amount = s.rollers[i].Step(amount)
		}
		st := fg(th.Fg)
		if p.Res[i] > capa[i]*0.9 {
			st = fg(th.Warn)
		}
		b = append(b, fmt.Sprintf("%-16s %s %s %s",
			name,
			st.Render(fmt.Sprintf("%11s", num(amount))), // se rellena antes de dar color
			fg(th.Accent2).Render(fx.Bar(p.Res[i]/capa[i], 16)),
			fg(th.Dim).Render(fmt.Sprintf("%12s", "+"+num(rate[i])+"/h")),
		))
	}

	prod, cons := engine.Energy(p)
	eff := 1.0
	red := fg(th.Good)
	if cons > prod {
		eff = prod / cons
		red = fg(th.Bad)
	}
	b = append(b, "", fg(th.Accent2).Bold(true).Render("RED"),
		red.Render(fmt.Sprintf("generada %s · consumida %s · eficiencia %d %%", num(prod), num(cons), int(eff*100))))

	b = append(b, "", fg(th.Accent2).Bold(true).Render("COLAS"))
	b = append(b, queueLines(m, "Obra", p.Build)...)
	b = append(b, queueLines(m, "I+D", m.U.Player(PlayerID).Lab)...)

	body := lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(strings.Join(b, "\n"))
	bl := p.Buildings
	st := art.PlanetState{
		Mines:   bl["ferrite_mine"] + bl["silicon_mine"] + bl["plasma_extractor"],
		Factory: bl["factory"],
		Grid:    bl["grid_plant"],
	}
	return withViewer(m, &s.art, body, art.Planet(st), "run.filial("+p.ID+")", w, h)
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

package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dunlag/escrow/engine"
)

// acuName es la franquicia de la ACU: sus colonias son el objetivo del último paso.
const acuName = "Autoridad Colonial Unificada"

// guideStep es un paso de OBJETIVOS DE LEDGER-7. Se deriva del estado de la
// filial y del jugador: no se guarda.
type guideStep struct {
	id    string
	title string
	why   string // para qué sirve, en una línea
	hint  string // qué pulsar; ↵ lleva a la pantalla de scr
	scr   int    // índice de la pantalla donde se hace (scr*)
	done  func(m *Model) bool
	said  string // lo que LEDGER-7 dice al cumplirlo
}

// guideSteps son los primeros pasos, en el orden en que la partida los necesita.
var guideSteps = []guideStep{
	{
		id: "grid", title: "Nodo de la Red nv 1",
		why:  "Sin Red las minas no producen nada. Ni una tuerca.",
		hint: "2 ACTIVOS → Nodo de la Red → ↵", scr: scrAssets,
		done: func(m *Model) bool { return m.Planet().Buildings["grid_plant"] >= 1 },
		said: "Nodo de la Red en línea. La energía existe ya; lo que falta es que alcance.",
	},
	{
		id: "mines", title: "Mina de Ferrita nv 3 y de Silicio nv 2",
		why:  "Son la producción base. Sin ellas no hay balance que enseñar.",
		hint: "2 ACTIVOS → Mina de Ferrita, Mina de Silicio → ↵", scr: scrAssets,
		done: func(m *Model) bool {
			b := m.Planet().Buildings
			return b["ferrite_mine"] >= 3 && b["silicon_mine"] >= 2
		},
		said: "Minas de Ferrita y Silicio en marcha. Producción real, no prometida. Es casi un hito.",
	},
	{
		id: "balance", title: "Red sin déficit",
		why:  "Cada mina consume Red. Si la Red no da abasto, todo trabaja a media jornada.",
		hint: "2 ACTIVOS → Nodo de la Red (suba su nivel) → ↵", scr: scrAssets,
		done: func(m *Model) bool {
			p := m.Planet()
			prod, cons := m.U.Energy(p)
			mines := p.Buildings["ferrite_mine"] + p.Buildings["silicon_mine"] + p.Buildings["plasma_extractor"]
			return mines >= 1 && prod >= cons
		},
		said: "Red equilibrada: la producción vuelve al 100 %. Que dure.",
	},
	{
		id: "plasma", title: "Extractor de Plasma nv 1",
		why:  "El Plasma no tiene ingreso base: solo sale del extractor, y con Red.",
		hint: "2 ACTIVOS → Extractor de Plasma → ↵", scr: scrAssets,
		done: func(m *Model) bool { return m.Planet().Buildings["plasma_extractor"] >= 1 },
		said: "Extractor de Plasma operativo. El combustible llega, si la Red le deja respirar.",
	},
	{
		id: "research", title: "Laboratorio nv 1 e investigación",
		why:  "Sin laboratorio no hay investigación, y sin investigación no hay casi nada rentable.",
		hint: "2 ACTIVOS → Laboratorio de I+D → ↵; luego 3 I+D", scr: scrAssets,
		done: func(m *Model) bool {
			if m.Planet().Buildings["lab"] < 1 {
				return false
			}
			for _, lv := range m.U.Player(PlayerID).Research {
				if lv >= 1 {
					return true
				}
			}
			return false
		},
		said: "Laboratorio abierto y primera investigación en curso. El conocimiento también se factura.",
	},
	{
		id: "factory", title: "Fábrica nv 2 y Astillero orbital nv 1",
		why:  "La Fábrica acelera toda obra; el Astillero, las naves. Sin ellas, todo tarda.",
		hint: "2 ACTIVOS → Fábrica automatizada, Astillero orbital → ↵", scr: scrAssets,
		done: func(m *Model) bool {
			b := m.Planet().Buildings
			return b["factory"] >= 2 && b["shipyard"] >= 1
		},
		said: "Fábrica y astillero operativos. La obra se acelera; el gasto, también.",
	},
	{
		id: "turrets", title: "5 Torretas láser",
		why:  "Los drones de la ACU atacan a las filiales que crecen. Es protección, no orgullo.",
		hint: "5 FLOTA → d DEFENSA → Torreta láser → ↵", scr: scrFleet,
		done: func(m *Model) bool { return m.Planet().Defense["laser_turret"] >= 5 },
		said: "Cinco torretas láser instaladas. Los drones de la ACU ya no son un problema. Son un coste fijo.",
	},
	{
		id: "spy", title: "Espiar una colonia de la ACU",
		why:  "Las colonias congeladas guardan botines. Un informe de espionaje dice cuáles.",
		hint: "4 GALAXIA → colonia de la ACU → Due diligence → ↵", scr: scrGalaxy,
		done: func(m *Model) bool {
			for _, r := range m.U.Player(PlayerID).Reports {
				if r.Kind == engine.ReportSpy && r.Owner == acuName {
					return true
				}
			}
			return false
		},
		said: "Informe de due diligence sobre una colonia de la ACU. Nadie preguntó si podíamos. Ahora sabemos cuánto hay.",
	},
}

// currentStep devuelve el índice del primer paso sin cumplir, o len(guideSteps)
// si están todos.
func currentStep(m *Model) int {
	for i, s := range guideSteps {
		if !s.done(m) {
			return i
		}
	}
	return len(guideSteps)
}

// announceSteps comenta, uno a uno y una sola vez, los pasos que se acaban de
// cumplir. m.led.guide es el primer paso que LEDGER-7 aún no ha comentado.
func (m *Model) announceSteps() {
	for m.led.guide < len(guideSteps) && guideSteps[m.led.guide].done(m) {
		m.say(guideSteps[m.led.guide].said)
		m.led.guide++
	}
}

// guideLines dibuja OBJETIVOS en w celdas y como mucho h filas. Devuelve también la
// fila del paso actual (-1 si no hay). Con todo cumplido, dibuja el HISTORIAL.
func guideLines(m *Model, w, h int) ([]string, int) {
	if h <= 0 {
		return nil, -1
	}
	th := m.th()
	n := currentStep(m)
	if n == len(guideSteps) {
		return ledgerHistory(m, w, h), -1
	}
	lines := []string{fg(th.Accent2).Bold(true).Render("OBJETIVOS DE LEDGER-7"), ""}
	cur := -1
	for i, st := range guideSteps {
		mark, title, why := "✓", fg(th.Good), fg(th.Dim)
		switch {
		case i == n:
			mark, title, why = "▸", fg(th.Accent).Bold(true), fg(th.Fg)
			cur = len(lines)
		case i > n:
			mark, title = "·", fg(th.Dim)
		}
		lines = append(lines, mark+" "+title.Render(st.title))
		for _, l := range wrapText(st.why, w-2) {
			lines = append(lines, "  "+why.Render(l))
		}
		if i == n {
			for _, l := range wrapText(st.hint, w-2) {
				lines = append(lines, "  "+fg(th.Accent2).Render(l))
			}
		}
	}
	return fit(lines, w, h), cur
}

// ledgerHistory dibuja las últimas líneas de LEDGER-7 que quepan, la más reciente abajo.
func ledgerHistory(m *Model, w, h int) []string {
	th := m.th()
	head := []string{fg(th.Accent2).Bold(true).Render("HISTORIAL DE LEDGER-7"), ""}
	room := h - len(head)
	var rows []string
	for i := len(m.led.lines) - 1; i >= 0 && len(rows) < room; i-- {
		rows = append(historyLine(th, m.led.lines[i], w), rows...)
	}
	return fit(append(head, rows...), w, h)
}

// historyLine pinta una línea del ticker con su prefijo y estilo, partida a w celdas.
func historyLine(th Theme, l tickerLine, w int) []string {
	prefix, pre, txt := "LEDGER-7 › ", fg(th.Accent).Bold(true), fg(th.Fg)
	switch l.style {
	case styleNews:
		prefix, pre, txt = "▪ NOTICIAS › ", fg(th.Dim), fg(th.Dim)
	case styleDanger:
		txt = fg(th.Bad)
	}
	pw := lipgloss.Width(prefix)
	var out []string
	for i, part := range wrapText(l.text, w-pw) {
		head := strings.Repeat(" ", pw)
		if i == 0 {
			head = pre.Render(prefix)
		}
		out = append(out, head+txt.Render(part))
	}
	return out
}

// wrapText parte s en líneas de como mucho w celdas, sin cortar palabras salvo que
// una sola no quepa.
func wrapText(s string, w int) []string {
	return strings.Split(ansi.Wrap(s, max(w, 1), ""), "\n")
}

// deficitLine es el aviso de Red de RESUMEN: cuánta producción se pierde por el déficit.
func deficitLine(m *Model, prod, cons float64) string {
	return fmt.Sprintf("⚠ Déficit de Red: producción al %d %%. Construya Nodo de la Red (2 ACTIVOS).",
		int(prod/cons*100))
}

// overviewKey pasa ↵ a la pantalla del paso actual: es el "→ ↵" de la pista.
func overviewKey(m *Model) {
	if n := currentStep(m); n < len(guideSteps) {
		m.cur = guideSteps[n].scr
	}
}

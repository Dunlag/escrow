package tui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// reportRoundFrames es lo que dura una ronda en la reproducción: 0,8 s a 30 fotogramas
// por segundo (m.frame cuenta en 1/30 s).
const reportRoundFrames = 24

// replay es la reproducción de un combate. Se reinicia al cambiar de informe. La ronda
// que se ve sale de la anclada (round, desde from) y de m.frame, así que update y view
// calculan lo mismo aunque View vaya por detrás.
type replay struct {
	id     string // informe que se reproduce
	round  int    // ronda anclada: la que se ve si está en pausa
	from   int    // fotograma en que se ancló
	paused bool
}

// sync reinicia la reproducción si el informe no es el que se reproducía.
func (p *replay) sync(m *Model, id string) {
	if p.id != id {
		*p = replay{id: id, from: m.frame}
	}
}

// at devuelve la ronda que se ve, de 0 (despliegue) a n.
func (p *replay) at(m *Model, n int) int {
	if p.paused {
		return min(p.round, n)
	}
	return min(p.round+(m.frame-p.from)/reportRoundFrames, n)
}

// step va a la ronda que está más d (← o →) y detiene la reproducción.
func (p *replay) step(m *Model, n, d int) {
	p.round = min(max(p.at(m, n)+d, 0), n)
	p.paused = true
}

// toggle pausa o reanuda. Reanudar al final de la batalla vuelve al despliegue.
func (p *replay) toggle(m *Model, n int) {
	if !p.paused {
		p.round, p.paused = p.at(m, n), true
		return
	}
	if p.round >= n {
		p.round = 0
	}
	p.from, p.paused = m.frame, false
}

// isBattle dice si el informe r es de combate (los antiguos son de espionaje).
func isBattle(r engine.Report) bool { return r.Kind == engine.ReportCombat && r.Battle != nil }

// replayKey aplica ←, →, espacio o r al combate elegido.
func (s *reportsScreen) replayKey(m *Model, rs []engine.Report, k string) {
	if len(rs) == 0 || !isBattle(s.selected(rs)) {
		return
	}
	n := len(s.selected(rs).Battle.Rounds) - 1
	switch k {
	case "left":
		s.rep.step(m, n, -1)
	case "right":
		s.rep.step(m, n, 1)
	case "space":
		s.rep.toggle(m, n)
	case "r":
		s.rep = replay{id: s.rep.id, from: m.frame}
	}
}

// battleMine dice si el jugador atacó en el combate r.
func battleMine(m *Model, r engine.Report) bool {
	return r.Battle.Attacker == m.U.Player(PlayerID).Name
}

// battleRival es el nombre del otro bando, desde el lado del jugador.
func battleRival(m *Model, r engine.Report) string {
	if battleMine(m, r) {
		return r.Battle.Defender
	}
	return r.Battle.Attacker
}

// battleOutcome es VICTORIA, DERROTA o EMPATE desde el lado del jugador, y su color.
func battleOutcome(m *Model, r engine.Report) (string, color.Color) {
	th := m.th()
	won := battleMine(m, r) == (r.Battle.Winner == engine.WinAttacker)
	switch {
	case r.Battle.Winner == engine.WinDraw:
		return "EMPATE", th.Warn
	case won:
		return "VICTORIA", th.Accent
	}
	return "DERROTA", th.Bad
}

// battleValuation es la frase de LEDGER-7 para el combate r desde el lado del jugador.
func battleValuation(m *Model, r engine.Report) string {
	b := r.Battle
	mine := battleMine(m, r)
	won := battleMine(m, r) == (b.Winner == engine.WinAttacker)
	switch {
	case mine && won && sumRes(b.Loot) >= sumRes(b.AttLost):
		return "Victoria rentable. El botín cubre con holgura lo que costó la flota. Recomiendo repetir antes de que el objetivo reponga defensas."
	case mine && won:
		return "Victoria pírrica. Ganamos, pero la flota destruida vale más de lo que nos llevamos. Recomiendo no mencionarlo en la junta."
	case won:
		return "Incursión repelida. Las defensas aguantaron. Reconstruyan lo perdido antes de que vuelvan a intentarlo."
	case !mine && b.Winner == engine.WinAttacker:
		return "Saqueo sufrido. Se han llevado parte de lo que había en la posición. Recomiendo más defensas y flota en casa."
	}
	return "Sin victoria. Ninguno se retira con ventaja: la flota vuelve maltrecha y el Plasma gastado. Recomiendo espiar antes de volver a atacar."
}

// battleScene es el visor del combate: las unidades vivas de cada bando en la ronda cur.
func battleScene(r engine.Report, cur int) (art.Scene, string) {
	rd := r.Battle.Rounds[cur]
	label := fmt.Sprintf("run.battle(%s r%d/%d)", r.Coords.String(), cur, len(r.Battle.Rounds)-1)
	return art.Battle(sumUnits(rd.Att), sumUnits(rd.Def)), label
}

// battle arma el detalle de un combate en w columnas y, como mucho, budget líneas. Lo
// primero es la reproducción, así que si no cabe todo, se recorta la valoración.
func (s *reportsScreen) battle(m *Model, r engine.Report, w, budget int) []string {
	th := m.th()
	b := r.Battle
	n := len(b.Rounds) - 1
	cur := s.rep.at(m, n)
	rd := b.Rounds[cur]
	text, c := battleOutcome(m, r)

	title := fmt.Sprintf("RONDA %d/%d", cur, n)
	if cur == 0 {
		title += " · despliegue"
	}
	lines := []string{
		fg(th.Accent).Bold(true).Render(b.Attacker) + fg(th.Dim).Render(" vs. ") + fg(th.Accent2).Bold(true).Render(b.Defender),
		fg(th.Dim).Render(fmt.Sprintf("Coordenadas %s · %s · ", r.Coords.String(), loreDate(r.At))) + fg(c).Bold(true).Render(text),
		"",
		fg(th.Accent2).Bold(true).Render(title),
	}
	lines = append(lines, battleSide(m, "ATACANTE", b.Rounds[0].Att, rd.Att, w, th.Accent)...)
	lines = append(lines, "")
	lines = append(lines, battleSide(m, "DEFENSOR", b.Rounds[0].Def, rd.Def, w, th.Accent2)...)
	if cur == 0 {
		lines = append(lines, "", fg(th.Dim).Italic(true).Render("Despliegue: aún no hay disparos."))
	} else {
		shots := fmt.Sprintf("En esta ronda, el atacante disparó %d veces (%s de daño) y el defensor %d (%s).",
			rd.AttShots, num(rd.AttDmg), rd.DefShots, num(rd.DefDmg))
		lines = append(lines, "")
		lines = append(lines, strings.Split(fg(th.Fg).Width(w).Render(shots), "\n")...)
	}

	lines = append(lines, "", fg(th.Accent2).Bold(true).Render("PÉRDIDAS"),
		cell(fg(th.Dim).Render("Atacante"), 10)+resLine(m, b.AttLost),
		cell(fg(th.Dim).Render("Defensor"), 10)+resLine(m, b.DefLost))
	if r.Debris != (engine.Resources{}) {
		lines = append(lines, "", fg(th.Accent2).Bold(true).Render("ESCOMBROS"), resLine(m, r.Debris))
	}
	if sumRes(b.Loot) > 0 {
		lines = append(lines, "", fg(th.Accent2).Bold(true).Render("BOTÍN"), resLine(m, b.Loot))
	}
	if len(b.Repaired) > 0 {
		lines = append(lines, "")
		lines = append(lines, section(m, "DEFENSAS RECONSTRUIDAS", b.Repaired, "", w,
			func(n int) string { return "× " + strconv.Itoa(n) })...)
	}
	lines = append(lines, "")
	lines = append(lines, ledgerBlock(m, battleValuation(m, r), w)...)
	return lines[:min(len(lines), budget)]
}

// battleSide dibuja un bando: una fila por tipo de unidad que tuvo, con lo que queda
// de la ronda actual sobre lo inicial y una barra que se encoge.
func battleSide(m *Model, title string, init, now map[string]int, w int, c color.Color) []string {
	th := m.th()
	out := []string{fg(th.Accent2).Bold(true).Render(title)}
	const name, count = 18, 9
	bw := max(w-name-count-2, 4)
	for _, id := range byName(init) {
		n0 := init[id]
		if n0 <= 0 {
			continue
		}
		n := now[id]
		out = append(out, cell(fg(th.Fg).Render(defName(id)), name)+" "+
			cell(fg(th.Dim).Render(fmt.Sprintf("%d/%d", n, n0)), count)+" "+
			fg(c).Render(fx.Bar(float64(n)/float64(n0), bw)))
	}
	return out
}

// sumUnits cuenta las unidades de un bando.
func sumUnits(counts map[string]int) int {
	n := 0
	for _, x := range counts {
		n += x
	}
	return n
}

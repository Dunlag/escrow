package tui

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/fx"
)

//go:embed data/ledger.json
var ledgerJSON []byte

// phrases: clase de evento → variantes. Marcadores: {item}, {coords}, {hours},
// y {att}/{def} en las noticias de batalla.
var phrases map[string][]string

func init() {
	if err := json.Unmarshal(ledgerJSON, &phrases); err != nil {
		panic(fmt.Sprintf("ledger.json: %v", err))
	}
}

// lineStyle decide cómo se pinta una línea del ticker.
type lineStyle uint8

const (
	styleOwn    lineStyle = iota // avisos de sus propias operaciones
	styleNews                    // noticias de las corporaciones
	styleDanger                  // ataques y espionaje contra su filial
)

// tickerLine es una frase del ticker con su estilo.
type tickerLine struct {
	text  string
	style lineStyle
}

// ledger es el ticker de LEDGER-7: historial de mensajes y la foto del estado
// anterior para detectar qué ha cambiado (el motor no emite eventos).
type ledger struct {
	lines []tickerLine
	since int // fotograma en que empezó a escribirse la última línea
	prev  snapshot
	idle  int // segundos seguidos sin construir
	seq   int // último evento del motor ya comentado

	guide  int       // primer paso de OBJETIVOS que LEDGER-7 aún no ha comentado (guide.go)
	warned time.Time // último aviso de déficit de Red
}

// deficitEvery es cada cuánto repite LEDGER-7 el aviso mientras dure el déficit.
const deficitEvery = 5 * time.Minute

type snapshot struct {
	build, lab string // nombre de lo que está en cola ("" = nada)
	deficit    bool
	full       [3]bool
}

var resNames = [3]string{"Ferrita", "Silicio cuántico", "Plasma"}

func (m *Model) snap() snapshot {
	var s snapshot
	p := m.Planet()
	if p.Build != nil {
		d, _ := engine.Def(p.Build.Item)
		s.build = d.Name
	}
	if j := m.U.Player(PlayerID).Lab; j != nil {
		d, _ := engine.Def(j.Item)
		s.lab = d.Name
	}
	prod, cons := m.U.Energy(p)
	s.deficit = cons > prod
	capa := engine.Capacity(p)
	for i := range s.full {
		s.full[i] = p.Res[i] >= capa[i]
	}
	return s
}

// observe compara con la foto anterior y comenta los cambios. Se llama cada segundo.
func (m *Model) observe() {
	m.readEvents()
	cur, prev := m.snap(), m.led.prev
	m.led.prev = cur
	if prev.build != "" && cur.build == "" {
		m.sayKind("build_done", prev.build)
	}
	if prev.lab != "" && cur.lab == "" {
		m.sayKind("research_done", prev.lab)
	}
	if cur.deficit && (!prev.deficit || m.now().Sub(m.led.warned) >= deficitEvery) {
		m.led.warned = m.now()
		m.sayKind("grid_negative", "")
	}
	for i := range cur.full {
		if cur.full[i] && !prev.full[i] {
			m.sayKind("storage_full", resNames[i])
		}
	}
	if cur.build == "" {
		m.led.idle++
		if m.led.idle == 120 {
			m.sayKind("idle", "")
		}
	} else {
		m.led.idle = 0
	}
	m.announceSteps()
}

// welcomeBack resume el progreso offline al continuar una partida.
func (m *Model) welcomeBack(away time.Duration) {
	if away < time.Minute {
		return
	}
	line := m.pick("welcome_back", "")
	m.say(strings.ReplaceAll(line, "{hours}", fmt.Sprintf("%.1f", away.Hours())))
}

// phrase elige la variante de la clase kind según el fotograma, sin sustituir marcadores.
func (m *Model) phrase(kind string) string {
	v := phrases[kind]
	if len(v) == 0 {
		return kind
	}
	return v[m.frame%len(v)]
}

func (m *Model) pick(kind, item string) string {
	return strings.ReplaceAll(m.phrase(kind), "{item}", item)
}

func (m *Model) sayKind(kind, item string) { m.say(m.pick(kind, item)) }

func (m *Model) sayErr(err error) {
	switch {
	case errors.Is(err, engine.ErrFunds):
		m.sayKind("funds", "")
	case errors.Is(err, engine.ErrBusy):
		m.sayKind("busy", "")
	default:
		m.say(err.Error())
	}
}

// say añade una línea propia al ticker (se guardan las 50 últimas).
func (m *Model) say(s string) { m.add(tickerLine{text: s}) }

func (m *Model) add(l tickerLine) {
	m.led.lines = append(m.led.lines, l)
	if n := len(m.led.lines); n > 50 {
		m.led.lines = m.led.lines[n-50:]
	}
	m.led.since = m.frame
}

func (m *Model) viewLedger(w int) string {
	th := m.th()
	var l tickerLine
	if n := len(m.led.lines); n > 0 {
		l = m.led.lines[n-1]
		if !m.Cfg.Calm {
			l.text = fx.Typewriter(l.text, m.frame-m.led.since, 40)
		}
	}
	switch l.style {
	case styleNews:
		return fg(th.Dim).Render("▪ NOTICIAS › ") + fg(th.Dim).Render(l.text)
	case styleDanger:
		return fg(th.Accent).Bold(true).Render("LEDGER-7 › ") + fg(th.Bad).Render(l.text)
	}
	return fg(th.Accent).Bold(true).Render("LEDGER-7 › ") + fg(th.Fg).Render(l.text)
}

// readEvents comenta los eventos nuevos del motor (flotas, astillero, colonias,
// informes, corporaciones). Los marcadores son {item} (el detalle del evento),
// {coords}, y {att}/{def} en las batallas entre corporaciones.
func (m *Model) readEvents() {
	me := m.U.Player(PlayerID)
	for _, ev := range me.Events {
		if ev.Seq <= m.led.seq {
			continue
		}
		m.led.seq = ev.Seq
		kind, detail := ev.Kind, ev.Detail
		if name, ok := missionNames[detail]; ok && kind == engine.EvReturned {
			detail = name // "spy" → "Due diligence"
		}
		style := styleOwn
		switch kind {
		case engine.EvAttackIncoming, engine.EvSpied:
			style = styleDanger
		case engine.EvNewsColony, engine.EvNewsBattle, engine.EvNewsLeader:
			style = styleNews
		}
		subs := []string{"{item}", detail, "{coords}", ev.Coords.String()}
		switch kind {
		case engine.EvNewsBattle:
			f := append(strings.Split(ev.Detail, "|"), "", "", "") // att|def|ganador
			subs = append(subs, "{att}", f[0], "{def}", f[1])
			switch f[2] {
			case "attacker":
				kind = "news_battle_won"
			case "defender":
				kind = "news_battle_lost"
			default:
				kind = "news_battle_draw"
			}
		case engine.EvNewsLeader:
			if detail == me.Name {
				kind = "news_leader_you"
			}
		}
		m.add(tickerLine{text: strings.NewReplacer(subs...).Replace(m.phrase(kind)), style: style})
	}
}

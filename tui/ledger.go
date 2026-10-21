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

// phrases: clase de evento → variantes. Marcadores: {item}, {hours}.
var phrases map[string][]string

func init() {
	if err := json.Unmarshal(ledgerJSON, &phrases); err != nil {
		panic(fmt.Sprintf("ledger.json: %v", err))
	}
}

// ledger es el ticker de LEDGER-7: historial de mensajes y la foto del estado
// anterior para detectar qué ha cambiado (el motor no emite eventos).
type ledger struct {
	lines []string
	since int // fotograma en que empezó a escribirse la última línea
	prev  snapshot
	idle  int // segundos seguidos sin construir
	seq   int // último evento del motor ya comentado
}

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
	prod, cons := engine.Energy(p)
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
	if cur.deficit && !prev.deficit {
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
}

// welcomeBack resume el progreso offline al continuar una partida.
func (m *Model) welcomeBack(away time.Duration) {
	if away < time.Minute {
		return
	}
	line := m.pick("welcome_back", "")
	m.say(strings.ReplaceAll(line, "{hours}", fmt.Sprintf("%.1f", away.Hours())))
}

func (m *Model) pick(kind, item string) string {
	v := phrases[kind]
	if len(v) == 0 {
		return kind
	}
	return strings.ReplaceAll(v[m.frame%len(v)], "{item}", item)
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

// say añade una línea al ticker (se guardan las 50 últimas).
func (m *Model) say(s string) {
	m.led.lines = append(m.led.lines, s)
	if n := len(m.led.lines); n > 50 {
		m.led.lines = m.led.lines[n-50:]
	}
	m.led.since = m.frame
}

func (m *Model) viewLedger(w int) string {
	th := m.th()
	line := ""
	if n := len(m.led.lines); n > 0 {
		line = m.led.lines[n-1]
		if !m.Cfg.Calm {
			line = fx.Typewriter(line, m.frame-m.led.since, 40)
		}
	}
	return fg(th.Accent).Bold(true).Render("LEDGER-7 › ") + fg(th.Fg).Render(line)
}

// readEvents comenta los eventos nuevos del motor (flotas, astillero, colonias,
// informes). Los marcadores son {item} (el detalle del evento) y {coords}.
func (m *Model) readEvents() {
	for _, ev := range m.U.Player(PlayerID).Events {
		if ev.Seq <= m.led.seq {
			continue
		}
		m.led.seq = ev.Seq
		detail := ev.Detail
		if name, ok := missionNames[detail]; ok && ev.Kind == engine.EvReturned {
			detail = name // "spy" → "Due diligence"
		}
		m.say(strings.ReplaceAll(m.pick(ev.Kind, detail), "{coords}", ev.Coords.String()))
	}
}

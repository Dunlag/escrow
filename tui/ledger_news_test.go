package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Dunlag/escrow/engine"
)

// emitTo añade un evento nuevo a la franquicia del jugador y lo comenta, como
// haría observe en cada segundo.
func emitTo(m *Model, kind string, c engine.Coords, detail string) {
	pl := m.U.Player(PlayerID)
	pl.Events = append(pl.Events, engine.Event{Seq: m.led.seq + 1, Kind: kind, Coords: c, Detail: detail})
	m.readEvents()
}

var testCoords = engine.Coords{G: 2, S: 118, P: 7}

// Las frases nuevas no dejan marcadores sin sustituir, en todas sus variantes.
func TestNewEventsLeaveNoMarkers(t *testing.T) {
	// key es la clase de frase en la que cae el evento (news_battle y news_leader se resuelven aparte).
	cases := []struct {
		kind, detail, key string
	}{
		{engine.EvAttackIncoming, "Obsidian Mutual", "attack_incoming"},
		{engine.EvSpied, "Halvorsen-Tessaly Mining", "spied"},
		{engine.EvNewsColony, "Kiru Logistics", "news_colony"},
		{engine.EvNewsBattle, "Obsidian Mutual|Halvorsen-Tessaly Mining|attacker", "news_battle_won"},
		{engine.EvNewsBattle, "Obsidian Mutual|Halvorsen-Tessaly Mining|defender", "news_battle_lost"},
		{engine.EvNewsBattle, "Obsidian Mutual|Halvorsen-Tessaly Mining|draw", "news_battle_draw"},
		{engine.EvNewsLeader, "Kiru Logistics", "news_leader"},
		{engine.EvNewsLeader, "Test Player", "news_leader_you"},
	}
	marker := regexp.MustCompile(`\{\w+\}`)
	for _, tc := range cases {
		m := wide(t)
		m.U.Player(PlayerID).Name = "Test Player"
		for i := range phrases[tc.key] {
			m.frame = i
			emitTo(m, tc.kind, testCoords, tc.detail)
			line := m.led.lines[len(m.led.lines)-1].text
			if marker.MatchString(line) {
				t.Errorf("%s(%q) variante %d sin sustituir: %q", tc.kind, tc.detail, i, line)
			}
			if line == "" {
				t.Errorf("%s(%q) variante %d vacía", tc.kind, tc.detail, i)
			}
		}
	}
}

// Cada resultado de news_battle elige su clave y sustituye {att} y {def}.
func TestNewsBattleWinners(t *testing.T) {
	tests := []struct {
		winner, key string
	}{
		{"attacker", "news_battle_won"},
		{"defender", "news_battle_lost"},
		{"draw", "news_battle_draw"},
	}
	const att, def = "Obsidian Mutual", "Halvorsen-Tessaly Mining"
	for _, tc := range tests {
		t.Run(tc.winner, func(t *testing.T) {
			m := wide(t)
			m.frame = 0
			emitTo(m, engine.EvNewsBattle, testCoords, att+"|"+def+"|"+tc.winner)
			want := strings.NewReplacer("{att}", att, "{def}", def).Replace(phrases[tc.key][0])
			got := m.led.lines[len(m.led.lines)-1]
			if got.text != want {
				t.Errorf("ganador %s: %q, quiero %q", tc.winner, got.text, want)
			}
			if got.style != styleNews {
				t.Errorf("la batalla no es una noticia: estilo %d", got.style)
			}
		})
	}
}

// Un ganador desconocido o una Detail incompleta no rompen el ticker.
func TestNewsBattleMalformedDetail(t *testing.T) {
	m := wide(t)
	emitTo(m, engine.EvNewsBattle, testCoords, "solo-un-nombre")
	if got := m.led.lines[len(m.led.lines)-1].text; strings.Contains(got, "{") || got == "" {
		t.Errorf("detalle incompleto: %q", got)
	}
}

// LEDGER-7 celebra el liderato propio y comenta el de las demás con tono neutro.
func TestNewsLeader(t *testing.T) {
	m := wide(t)
	me := m.U.Player(PlayerID).Name
	m.frame = 0
	emitTo(m, engine.EvNewsLeader, engine.Coords{}, me)
	if got, want := m.led.lines[len(m.led.lines)-1].text, phrases["news_leader_you"][0]; got != want {
		t.Errorf("liderato propio: %q, quiero %q", got, want)
	}
	emitTo(m, engine.EvNewsLeader, engine.Coords{}, "Kiru Logistics")
	want := strings.ReplaceAll(phrases["news_leader"][0], "{item}", "Kiru Logistics")
	if got := m.led.lines[len(m.led.lines)-1].text; got != want {
		t.Errorf("liderato ajeno: %q, quiero %q", got, want)
	}
}

// Las noticias llevan su prefijo; los avisos de peligro se pintan en Bad.
func TestNewsStyleAndDangerColor(t *testing.T) {
	m := wide(t)
	m.Cfg.Calm = true // sin máquina de escribir: la línea entera
	th := m.th()

	emitTo(m, engine.EvNewsColony, testCoords, "Kiru Logistics")
	news := m.led.lines[len(m.led.lines)-1]
	out := m.viewLedger(120)
	if !strings.Contains(out, "▪ NOTICIAS ›") || !strings.Contains(out, news.text) {
		t.Errorf("la noticia no lleva su prefijo: %q", out)
	}

	emitTo(m, engine.EvAttackIncoming, testCoords, "Obsidian Mutual")
	danger := m.led.lines[len(m.led.lines)-1]
	out = m.viewLedger(120)
	if strings.Contains(out, "NOTICIAS") {
		t.Errorf("un aviso propio sale como noticia: %q", out)
	}
	if !strings.Contains(out, fg(th.Bad).Render(danger.text)) {
		t.Errorf("el aviso de ataque no va en Bad: %q", out)
	}

	emitTo(m, engine.EvSpied, testCoords, "Kiru Logistics")
	if out = m.viewLedger(120); !strings.Contains(out, fg(th.Bad).Render(m.led.lines[len(m.led.lines)-1].text)) {
		t.Errorf("el aviso de espionaje no va en Bad: %q", out)
	}
}

// Todas las frases de ledger.json solo usan marcadores conocidos.
func TestLedgerJSONKnownMarkers(t *testing.T) {
	known := map[string]bool{"{item}": true, "{coords}": true, "{hours}": true, "{att}": true, "{def}": true}
	marker := regexp.MustCompile(`\{\w+\}`)
	if len(phrases) == 0 {
		t.Fatal("ledger.json vacío")
	}
	for kind, variants := range phrases {
		for _, v := range variants {
			for _, mk := range marker.FindAllString(v, -1) {
				if !known[mk] {
					t.Errorf("%s: marcador desconocido %s en %q", kind, mk, v)
				}
			}
		}
	}
}

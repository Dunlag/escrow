package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// Arranque y menú de partida: campo de estrellas, logo 3D (o de texto en terminales
// pequeñas), login corporativo que se escribe y el menú. Al final el logo se colapsa
// en la línea del prompt. Cualquier tecla o clic lo salta.

const (
	bootFPS        = 30  // cadencia de m.frame
	bootCPS        = 40  // caracteres por segundo del login
	bootLogoFr     = 30  // el glitch del logo de texto baja de 1 a 0 en el primer segundo
	bootHold       = 15  // medio segundo con el login completo antes del colapso
	bootCollapseFr = 15  // medio segundo de colapso del logo en el prompt
	bootMenuW      = 32  // ancho de cada opción (también su zona clicable)
	bootSeed       = 465 // semilla del campo de estrellas
	bootViewW      = 64  // visor 3D del logo, en celdas
	bootViewH      = 14
	bootPrompt     = "run.escrow(franquicia)"
)

// bootState es el arranque: si el jugador lo ha saltado, la opción marcada del
// menú y si está abierta la pregunta de "Nueva partida".
type bootState struct {
	skipped bool
	sel     int
	confirm bool
}

// bootAction son las opciones del menú.
type bootAction int

const (
	bootContinue bootAction = iota
	bootNew
	bootQuit
)

var bootLines = []string{
	"TRIBUNAL DE LIQUIDACIÓN // NODO 7",
	"Licencia de franquicia… OK",
	"Activos en depósito: 14.882 sistemas",
	"Conectando con LEDGER-7…",
}

// bootStarts: fotograma en que empieza cada línea del login (una detrás de otra),
// y el fotograma en que termina la animación (tras el colapso del logo).
var bootStarts, bootEnd = bootTimeline()

func bootTimeline() (starts []int, end int) {
	f := 0
	for _, s := range bootLines {
		starts = append(starts, f)
		f += (utf8.RuneCountInString(s)*bootFPS + bootCPS - 1) / bootCPS
	}
	return starts, f + bootHold + bootCollapseFr
}

// bootLogo es el logo de texto, para terminales pequeñas.
var bootLogo = bootLogoLines("ESCROW")

func bootLogoLines(word string) []string {
	lines := make([]string, 5)
	for row := range lines {
		var parts []string
		for _, r := range word {
			parts = append(parts, art.LogoGlyphs[r][row])
		}
		lines[row] = strings.Join(parts, " ")
	}
	return lines
}

// bootItems son las opciones del menú: "Continuar" solo si hay partida.
func bootItems(hasSave bool) []bootAction {
	if hasSave {
		return []bootAction{bootContinue, bootNew, bootQuit}
	}
	return []bootAction{bootNew, bootQuit}
}

// bootBig dice si cabe el visor 3D; si no, el logo es el de texto de siempre.
func bootBig(w, h int) bool { return w >= 70 && h >= 30 }

// bootLogoH es la altura del logo: el visor 3D o las 5 filas de texto.
func bootLogoH(w, h int) int {
	if bootBig(w, h) {
		return bootViewH
	}
	return len(bootLogo)
}

// bootLayout reparte verticalmente logo, login y menú. Es una función pura: la usan
// viewBoot y los clics (bootMenuRows), así que ambos coinciden siempre.
func bootLayout(w, h int, hasSave bool) (logoY, linesY, menuY int) {
	n := len(bootItems(hasSave))
	logoH := bootLogoH(w, h)
	total := logoH + 1 + len(bootLines) + 2 + n + 2
	logoY = max((h-total)/2, 0)
	linesY = logoY + logoH + 1
	menuY = linesY + len(bootLines) + 2
	return
}

// bootMenuRows devuelve la zona de cada opción del menú, en coordenadas absolutas.
func bootMenuRows(w, h int, hasSave bool) []rect {
	_, _, menuY := bootLayout(w, h, hasSave)
	items := bootItems(hasSave)
	rows := make([]rect, len(items))
	for i := range rows {
		rows[i] = rect{(w - bootMenuW) / 2, menuY + i, bootMenuW, 1}
	}
	return rows
}

// bootDone indica si la animación ha terminado (o no debe haber).
func (m *Model) bootDone() bool {
	return m.Cfg.Calm || m.boot.skipped || m.frame >= bootEnd
}

func (m *Model) updateBoot(msg tea.Msg) tea.Cmd {
	if !m.bootDone() {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg:
			m.boot.skipped = true
		}
		return nil
	}
	hasSave := m.U != nil
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.bootKey(msg.String(), bootItems(hasSave))
	case tea.MouseClickMsg:
		if m.boot.confirm {
			return nil
		}
		ms := msg.Mouse()
		for i, r := range bootMenuRows(m.w, m.h, hasSave) {
			if r.has(ms.X, ms.Y) {
				m.boot.sel = i
				return m.bootRun(bootItems(hasSave)[i])
			}
		}
	}
	return nil
}

func (m *Model) bootKey(k string, items []bootAction) tea.Cmd {
	if m.boot.confirm {
		switch k {
		case "s":
			m.boot.confirm = false
			m.startGame(m.newUniverse())
		case "n", "esc":
			m.boot.confirm = false
		}
		return nil
	}
	n := len(items)
	switch k {
	case "up", "k":
		m.boot.sel = (m.boot.sel + n - 1) % n
	case "down", "j":
		m.boot.sel = (m.boot.sel + 1) % n
	case "enter":
		return m.bootRun(items[m.boot.sel])
	}
	return nil
}

// bootRun ejecuta una opción. "Nueva partida" con partida guardada pide confirmación.
func (m *Model) bootRun(a bootAction) tea.Cmd {
	switch a {
	case bootContinue:
		m.startGame(m.U)
	case bootNew:
		if m.U != nil {
			m.boot.confirm = true
			return nil
		}
		m.startGame(m.newUniverse())
	case bootQuit:
		return tea.Quit
	}
	return nil
}

func (m *Model) bootLabel(a bootAction) string {
	switch a {
	case bootContinue:
		return fmt.Sprintf("Continuar  (%s)", loreDate(m.U.Now))
	case bootNew:
		return "Nueva partida"
	}
	return "Salir"
}

// bootCollapse es cuánto se ha colapsado el logo en el prompt (0 a 1). Con Calm no
// colapsa: se queda el logo quieto.
func (m *Model) bootCollapse() float64 {
	switch {
	case m.Cfg.Calm:
		return 0
	case m.bootDone():
		return 1
	}
	return min(max(float64(m.frame-(bootEnd-bootCollapseFr))/bootCollapseFr, 0), 1)
}

// bootViewer dibuja el visor 3D del logo: gira mientras se teclea el login y, al
// final, se colapsa en la línea del prompt. Con Calm, queda quieto (t = 0).
func (m *Model) bootViewer() string {
	iw, ih := bootViewW-2, bootViewH-2
	p := m.bootCollapse()
	cells := make([]art.Cell, iw*ih)
	if p < 1 {
		t := m.animT
		if m.Cfg.Calm {
			t = 0
		}
		cells = art.Render(art.Logo(), t, iw, ih)
	}
	if p > 0 {
		cells = art.Collapse(cells, iw, ih, p, bootPrompt)
	}
	pal := m.palette()
	return art.Viewer(art.Paint(cells, iw, ih, pal, m.Cfg.Calm), bootViewW, bootViewH, "", pal)
}

func (m *Model) viewBoot() string {
	th := m.th()
	logoY, linesY, menuY := bootLayout(m.w, m.h, m.U != nil)
	// X del bloque del logo (visor o texto); el login se alinea con él.
	blockX := (m.w - lipgloss.Width(bootLogo[0])) / 2
	if bootBig(m.w, m.h) {
		blockX = (m.w - bootViewW) / 2
	}

	stars := m.frame
	if m.Cfg.Calm {
		stars = 0
	}
	// Capas en orden de dibujo: el fondo primero, lo demás encima.
	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(fg(th.Dim).Render(fx.Starfield(m.w, m.h, stars, bootSeed))),
	}
	switch {
	case bootBig(m.w, m.h):
		layers = append(layers, lipgloss.NewLayer(m.bootViewer()).X(blockX).Y(logoY))
	case m.bootDone() && !m.Cfg.Calm:
		// Terminal pequeña: el logo de texto colapsado en el prompt.
		layers = append(layers, lipgloss.NewLayer(fg(th.Accent2).Render(bootPrompt)).
			X((m.w-len(bootPrompt))/2).Y(logoY+len(bootLogo)/2))
	default:
		// Con glitch solo durante el primer segundo; en Calm, nunca.
		intensity := max(0, 1-float64(m.frame)/bootLogoFr)
		if m.Cfg.Calm {
			intensity = 0
		}
		logo := fx.Glitch(strings.Join(bootLogo, "\n"), intensity, int64(m.frame))
		layers = append(layers, lipgloss.NewLayer(fg(th.Accent).Bold(true).Render(logo)).X(blockX).Y(logoY))
	}
	layers = append(layers, lipgloss.NewLayer(m.bootLogin()).X(blockX).Y(linesY))
	if m.bootDone() {
		hasSave := m.U != nil
		items := bootItems(hasSave)
		for i, r := range bootMenuRows(m.w, m.h, hasSave) {
			label, st := "  "+m.bootLabel(items[i]), fg(th.Fg)
			if i == m.boot.sel && !m.boot.confirm {
				label, st = "▸ "+m.bootLabel(items[i]), fg(th.Accent).Bold(true)
			}
			layers = append(layers, lipgloss.NewLayer(st.Width(bootMenuW).Render(label)).X(r.x).Y(r.y))
		}
		if m.boot.confirm {
			q := "Esto liquidará la franquicia actual. ¿Confirmar? (s/n)"
			layers = append(layers, lipgloss.NewLayer(fg(th.Warn).Render(q)).
				X((m.w-lipgloss.Width(q))/2).Y(menuY+len(items)+1))
		}
	}
	c := lipgloss.NewCanvas(m.w, m.h)
	c.Compose(lipgloss.NewCompositor(layers...))
	return c.Render()
}

// bootLogin escribe las líneas del login en su orden. Las que aún no toca salen vacías.
func (m *Model) bootLogin() string {
	th := m.th()
	out := make([]string, len(bootLines))
	for i, s := range bootLines {
		switch {
		case m.bootDone():
			out[i] = s
		case m.frame < bootStarts[i]:
			continue
		default:
			s = fx.Typewriter(s, m.frame-bootStarts[i], bootCPS)
			out[i] = s
		}
		out[i] = fg(th.Dim).Render("› ") + fg(th.Fg).Render(out[i])
	}
	return strings.Join(out, "\n")
}

// newUniverse crea una partida nueva con la velocidad de las opciones.
func (m *Model) newUniverse() *engine.Universe {
	speed := m.opts.Speed
	if speed <= 0 {
		speed = 1
	}
	now := m.now()
	u := engine.NewUniverse(now.UnixNano(), speed, now)
	u.AddPlayer(PlayerID, "Franquicia")
	return u
}

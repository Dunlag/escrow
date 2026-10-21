// Package tui es la interfaz de terminal de ESCROW (Bubble Tea v2).
// Regla de oro: la TUI solo cambia el universo con engine.Command (m.apply).
package tui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
	"github.com/Dunlag/escrow/save"
)

// PlayerID es la franquicia del jugador en partidas offline.
const PlayerID = "p1"

// Fases de la aplicación.
const (
	phaseBoot = iota // arranque y menú de partida (boot.go)
	phaseGame        // HUD
)

// Config son las preferencias del cliente (no del universo). settings.go las persiste.
type Config struct {
	Calm    bool `json:"calm"`    // animaciones reducidas
	Palette int  `json:"palette"` // índice en Themes
}

// Options configura New.
type Options struct {
	Universe *engine.Universe // nil = no hay partida guardada
	SavePath string
	Speed    float64 // velocidad para partidas nuevas
	Config   Config
}

// screen es una pantalla del panel central. Cada una vive en su archivo.
type screen interface {
	title() string
	// update recibe teclas (tea.KeyPressMsg) y clics (clickMsg, relativos al panel).
	update(m *Model, msg tea.Msg) tea.Cmd
	// view dibuja el panel en w×h celdas.
	view(m *Model, w, h int) string
}

// clickMsg es un clic dentro del panel, en coordenadas relativas a su zona útil.
type clickMsg struct{ X, Y int }

type tickMsg time.Time

// Model es el estado de la interfaz.
type Model struct {
	U     *engine.Universe
	opts  Options
	Cfg   Config
	now   func() time.Time // inyectable en tests
	w, h  int
	frame int
	animT float64 // segundos de animación del arte 3D (ver tick)
	phase int

	screens []screen
	cur     int

	led         ledger
	boot        bootState
	lastAdvance time.Time
	lastSave    time.Time
	quitAnyway  bool // el guardado al salir falló y ya se avisó
}

// New crea la interfaz. Si hay universo arranca igualmente por la secuencia de
// boot, que ofrecerá "Continuar".
func New(o Options) *Model {
	m := &Model{U: o.Universe, opts: o, Cfg: o.Config, now: time.Now}
	m.screens = []screen{&overviewScreen{}, &assetsScreen{}, &researchScreen{}, &settingsScreen{}}
	return m
}

// Init arranca el reloj de animación.
func (m *Model) Init() tea.Cmd { return m.nextTick() }

func (m *Model) nextTick() tea.Cmd {
	fps := 30
	if m.Cfg.Calm {
		fps = 10
	}
	return tea.Tick(time.Second/time.Duration(fps), func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update es el bucle de mensajes.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		m.tick(time.Time(msg))
		return m, m.nextTick()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.save()
			return m, tea.Quit
		}
	}
	if m.phase == phaseBoot {
		return m, m.updateBoot(msg)
	}
	return m, m.updateGame(msg)
}

func (m *Model) updateGame(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch k := msg.String(); k {
		case "q":
			// Si el guardado falla no salimos: el aviso se perdería con la ventana.
			// Una segunda q sale igualmente (y ctrl+c siempre sale).
			if err := m.save(); err != nil && !m.quitAnyway {
				m.quitAnyway = true
				m.say("No he podido archivar la partida. Pulse q otra vez para salir sin guardar.")
				return nil
			}
			return tea.Quit
		case "1", "2", "3", "4":
			m.cur = int(k[0] - '1')
			return nil
		case "tab":
			m.cur = (m.cur + 1) % len(m.screens)
			return nil
		}
		return m.screens[m.cur].update(m, msg)
	case tea.MouseClickMsg:
		ms := msg.Mouse()
		_, menu, panel, _ := layout(m.w, m.h)
		if in := menu.inner(); in.has(ms.X, ms.Y) {
			if i := ms.Y - in.y; i < len(m.screens) {
				m.cur = i
			}
			return nil
		}
		if in := panel.inner(); in.has(ms.X, ms.Y) {
			return m.screens[m.cur].update(m, clickMsg{ms.X - in.x, ms.Y - in.y})
		}
	}
	return nil
}

// tick avanza animaciones (cada fotograma), el universo (cada segundo) y el autoguardado.
func (m *Model) tick(t time.Time) {
	m.frame++
	// Reloj del arte 3D: segundos de animación. En modo calma gira a un tercio.
	if m.Cfg.Calm {
		m.animT += 1.0 / 10 / 3
	} else {
		m.animT += 1.0 / 30
	}
	if m.U == nil || m.phase != phaseGame { // en el arranque no avanza ni se guarda
		return
	}
	if t.Sub(m.lastAdvance) >= time.Second {
		m.U.Advance(t)
		m.lastAdvance = t
		m.observe()
	}
	if t.Sub(m.lastSave) >= 30*time.Second {
		m.save()
	}
}

// startGame pasa al HUD con el universo dado. Lo llama boot.go.
func (m *Model) startGame(u *engine.Universe) {
	m.U, m.phase = u, phaseGame
	away := m.now().Sub(u.Now) // tiempo con el juego cerrado
	m.U.Advance(m.now())
	m.lastAdvance, m.lastSave = m.now(), m.now()
	m.led.prev = m.snap()
	m.welcomeBack(away)
}

// Planet es la filial seleccionada (por ahora, la primera del jugador).
func (m *Model) Planet() *engine.Planet {
	for _, p := range m.U.Planets {
		if p.Owner == PlayerID {
			return p
		}
	}
	return nil
}

// apply envía un comando al motor. Si falla, LEDGER-7 lo comunica.
func (m *Model) apply(kind, item string) error {
	err := m.U.Apply(engine.Command{Kind: kind, Player: PlayerID, Planet: m.Planet().ID, Item: item}, m.now())
	if err != nil {
		m.sayErr(err)
		return err
	}
	m.led.prev = m.snap() // un cambio hecho por el jugador no es un evento que comentar
	return nil
}

// save guarda la partida. El error ya se comunica en el ticker; se devuelve para
// que quien llama no confirme un guardado que no ha ocurrido.
func (m *Model) save() error {
	if m.U == nil || m.opts.SavePath == "" {
		return nil
	}
	m.lastSave = m.now()
	if err := save.Save(m.opts.SavePath, m.U); err != nil {
		m.say("ERROR al guardar la partida: " + err.Error())
		return err
	}
	return nil
}

// th es la paleta activa.
func (m *Model) th() Theme { return Themes[m.Cfg.Palette%len(Themes)] }

// View dibuja la pantalla completa.
func (m *Model) View() tea.View {
	var s string
	switch {
	case m.w == 0:
	case m.w < MinW || m.h < MinH:
		s = lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center,
			fg(m.th().Warn).Render(fmt.Sprintf("LEDGER-7: terminal insuficiente (%d×%d).\nAmplíela a %d×%d. El tribunal no paga ventanas pequeñas.", m.w, m.h, MinW, MinH)))
	case m.phase == phaseBoot:
		s = m.viewBoot()
	default:
		s = m.viewHUD()
	}
	v := tea.NewView(s)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.BackgroundColor = m.th().Bg
	v.WindowTitle = "ESCROW"
	return v
}

func (m *Model) viewHUD() string {
	th := m.th()
	top, menu, panel, tick := layout(m.w, m.h)
	var items []string
	for i, sc := range m.screens {
		label := fmt.Sprintf("  %d %s", i+1, sc.title())
		st := fg(th.Dim)
		if i == m.cur {
			label = fmt.Sprintf("▸ %d %s", i+1, sc.title())
			st = fg(th.Accent).Bold(true)
		}
		items = append(items, st.Render(label))
	}
	pin := panel.inner()
	return lipgloss.JoinVertical(lipgloss.Left,
		m.box(top, th.Accent2, m.viewTopBar()),
		lipgloss.JoinHorizontal(lipgloss.Top,
			m.box(menu, th.Dim, strings.Join(items, "\n")),
			m.box(panel, th.Accent, m.screens[m.cur].view(m, pin.w, pin.h)),
		),
		m.box(tick, th.Dim, m.viewLedger(tick.inner().w)),
	)
}

// box dibuja content dentro de un borde que ocupa exactamente r. El contenido se
// recorta (nunca se reparte en más líneas) para no descuadrar el ratón.
func (m *Model) box(r rect, border color.Color, content string) string {
	in := r.inner()
	content = lipgloss.NewStyle().MaxWidth(in.w).MaxHeight(in.h).Render(content)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Foreground(m.th().Fg).
		Width(r.w).Height(r.h).
		Render(content)
}

// viewTopBar: recursos, Red, velocidad y fecha.
func (m *Model) viewTopBar() string {
	th := m.th()
	p := m.Planet()
	rate, capa := m.U.Rates(p), engine.Capacity(p)
	names := [3]string{"FE", "SQ", "PL"}
	var parts []string
	for i := range p.Res {
		st := fg(th.Fg)
		if p.Res[i] >= capa[i]*0.9 {
			st = fg(th.Warn)
		}
		parts = append(parts, fg(th.Accent2).Render(names[i])+" "+st.Render(num(p.Res[i]))+fg(th.Dim).Render(" +"+num(rate[i])+"/h"))
	}
	prod, cons := engine.Energy(p)
	red := fg(th.Good).Render("RED +" + num(prod-cons))
	if cons > prod {
		red = fg(th.Bad).Render("RED " + num(prod-cons))
	}
	sep := fg(th.Dim).Render(" │ ")
	return strings.Join(parts, "  ") + sep + red + sep +
		fg(th.Dim).Render(fmt.Sprintf("x%g", m.U.Speed)) + sep + fg(th.Dim).Render(loreDate(m.U.Now))
}

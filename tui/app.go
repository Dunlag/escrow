// Package tui es la interfaz de terminal de ESCROW (Bubble Tea v2).
// Regla de oro: la TUI solo cambia el universo con engine.Command (m.apply).
package tui

import (
	"encoding/json"
	"fmt"
	"github.com/Dunlag/escrow/ai"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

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
	Calm    bool `json:"calm"`          // animaciones reducidas
	Palette int  `json:"palette"`       // índice en Themes
	FPS     int  `json:"fps,omitempty"` // cadencia (FPSOptions); 0 = defaultFPS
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
	U         *engine.Universe
	opts      Options
	Cfg       Config
	now       func() time.Time // inyectable en tests
	w, h      int
	frame     int
	animT     float64 // segundos de animación del arte 3D (ver tick)
	frameFrac float64 // fracción de fotograma (1/30 s) pendiente de sumar a frame
	ticks     int     // ticks de reloj: el visor 3D redibuja una vez por tick
	phase     int

	screens []screen
	cur     int
	draft   *fleetDraft // envío de flota preparado desde GALAXIA (nil = ninguno)
	planet  string      // id de la filial seleccionada ("" = la primera)

	led         ledger
	boot        bootState
	lastAdvance time.Time
	lastSave    time.Time
	lastTick    time.Time  // tick anterior: el tiempo de animación es el real transcurrido
	quitAnyway  bool       // el guardado al salir falló y ya se avisó
	perf        perfMeter  // ESCROW_DEBUG=fps
	saving      chan error // escritura del guardado en curso (nil = ninguna)
}

// New crea la interfaz. Si hay universo arranca igualmente por la secuencia de
// boot, que ofrecerá "Continuar".
func New(o Options) *Model {
	m := &Model{U: o.Universe, opts: o, Cfg: o.Config, now: time.Now, perf: newPerfMeter()}
	m.screens = []screen{&overviewScreen{}, &assetsScreen{}, &researchScreen{},
		&galaxyScreen{}, &fleetScreen{}, &reportsScreen{}, &settingsScreen{}, &corpsScreen{}}
	return m
}

// Índices de las pantallas (orden del menú; tecla = índice + 1).
const (
	scrOverview = iota
	scrAssets
	scrResearch
	scrGalaxy
	scrFleet
	scrReports
	scrSettings
)

// fleetDraft es un envío de flota a medio preparar: GALAXIA lo rellena con una
// acción rápida (espiar, colonizar…) y FLOTA lo usa como punto de partida.
type fleetDraft struct {
	To      engine.Coords
	Mission string
}

// openFleet abre FLOTA con el destino y la misión ya puestos.
func (m *Model) openFleet(to engine.Coords, mission string) {
	m.draft = &fleetDraft{To: to, Mission: mission}
	m.cur = scrFleet
}

// Init arranca el reloj de animación.
func (m *Model) Init() tea.Cmd { return m.nextTick() }

// artSpeed multiplica la velocidad de todas las animaciones 3D (giros, pulsos).
const artSpeed = 2.0

// FPSOptions son las cadencias que se pueden elegir en AJUSTES (Config.FPS).
var FPSOptions = []int{30, 60, 120}

// defaultFPS es la cadencia de la partida si la configuración no dice otra.
const defaultFPS = 60

// fps es la cadencia de redibujo: la elegida en AJUSTES (60 por defecto) en la
// partida y el arranque, y 10 en modo calma.
func (m *Model) fps() int {
	switch {
	case m.Cfg.Calm:
		return 10
	case m.Cfg.FPS > 0:
		return m.Cfg.FPS
	}
	return defaultFPS
}

func (m *Model) nextTick() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(m.fps()), func(t time.Time) tea.Msg { return tickMsg(t) })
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

// keyCapturer es una pantalla que, mientras escribe en un campo (cantidades,
// coordenadas…), quiere todas las teclas, también los atajos globales (1-8, [ ],
// tab, q). Debe soltar el foco con Esc o Enter. ctrl+c siempre sale.
//
// Se pregunta en cada tecla y la pantalla debe responder con su estado actual, no
// con algo calculado en view: Bubble Tea v2 no llama a View tras cada Update (dibuja
// a su ritmo), así que lo calculado en view puede ir un paso por detrás.
type keyCapturer interface{ capturing(m *Model) bool }

func (m *Model) updateGame(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if kc, ok := m.screens[m.cur].(keyCapturer); ok && kc.capturing(m) {
			return m.screens[m.cur].update(m, msg)
		}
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
		case "1", "2", "3", "4", "5", "6", "7", "8":
			m.cur = int(k[0] - '1')
			return nil
		case "[", "]":
			m.cyclePlanet(map[string]int{"[": -1, "]": 1}[k])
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
	m.ticks++
	// El tiempo de animación es el real transcurrido desde el tick anterior: si un
	// fotograma llega tarde, la animación no se frena (eso se veía como tirones).
	// Tope de 100 ms para no saltar tras una pausa; sin tick anterior (o con el
	// mismo instante, como en los tests), lo nominal.
	dt := 1 / float64(m.fps())
	if d := t.Sub(m.lastTick).Seconds(); !m.lastTick.IsZero() && d > 0 {
		dt = min(d, 0.1)
	}
	m.lastTick = t
	m.perf.frame(t)
	// m.frame cuenta en unidades de 1/30 s sea cual sea la cadencia, y la fracción
	// se acumula para no perderla. Así todo lo que se mide en fotogramas (máquina
	// de escribir, transiciones, arranque) va a la misma velocidad real.
	m.frameFrac += dt * 30
	n := int(m.frameFrac + 1e-9) // 1,2+1,2+… en coma flotante da 0,9999…: que no se pierda el fotograma
	m.frameFrac -= float64(n)
	m.frame += n
	// Reloj del arte 3D: corre artSpeed veces más rápido que el real (los modelos
	// están ajustados para un giro tranquilo; el usuario los quiere más vivos).
	// En modo calma, a un tercio.
	art := dt * artSpeed
	if m.Cfg.Calm {
		art /= 3
	}
	m.animT += art
	if m.U == nil || m.phase != phaseGame { // en el arranque no avanza ni se guarda
		return
	}
	if t.Sub(m.lastAdvance) >= time.Second {
		m.U.Advance(t)
		m.lastAdvance = t
		m.observe()
	}
	m.checkSave(false)
	if t.Sub(m.lastSave) >= 30*time.Second {
		m.autosave()
	}
}

// autosave guarda sin bloquear la interfaz: serializa aquí (la foto del universo
// debe ser consistente) y comprime y escribe en segundo plano (el fsync de
// save.Save puede tardar decenas de ms: era un tirón cada 30 s).
func (m *Model) autosave() {
	if m.U == nil || m.opts.SavePath == "" || m.saving != nil {
		return
	}
	m.lastSave = m.now()
	data, err := json.Marshal(m.U)
	if err != nil {
		m.say("ERROR al guardar la partida: " + err.Error())
		return
	}
	ch, path := make(chan error, 1), m.opts.SavePath
	m.saving = ch
	go func() { ch <- save.Save(path, json.RawMessage(data)) }()
}

// checkSave recoge el resultado del autoguardado en curso; con wait, lo espera.
func (m *Model) checkSave(wait bool) {
	if m.saving == nil {
		return
	}
	var err error
	if wait {
		err = <-m.saving
	} else {
		select {
		case err = <-m.saving:
		default:
			return
		}
	}
	m.saving = nil
	if err != nil {
		m.say("ERROR al guardar la partida: " + err.Error())
	}
}

// startGame pasa al HUD con el universo dado. Lo llama boot.go.
func (m *Model) startGame(u *engine.Universe) {
	m.U, m.phase = u, phaseGame
	u.Brain = ai.Decide          // las corporaciones juegan (también lo que pasó con el juego cerrado)
	away := m.now().Sub(u.Now)   // tiempo con el juego cerrado
	m.led.seq = u.NextEvent      // lo anterior ya se comentó en su sesión
	m.led.guide = currentStep(m) // los pasos ya cumplidos no se anuncian
	m.U.Advance(m.now())
	m.lastAdvance, m.lastSave = m.now(), m.now()
	m.led.prev = m.snap()
	m.readEvents() // lo que pasó con el juego cerrado (flotas que llegaron…)
	m.welcomeBack(away)
}

// Planet es la filial seleccionada (o la primera, si no hay o ya no es nuestra).
func (m *Model) Planet() *engine.Planet {
	if p := m.U.Planet(m.planet); p != nil && p.Owner == PlayerID {
		return p
	}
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
	m.checkSave(true) // que un autoguardado a medias no pise a este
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
		start := time.Now()
		s = m.viewHUD()
		m.perf.view(time.Since(start))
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
//
// Se dibuja a mano y no con lipgloss.Border: aquí pasa todo el panel (con el arte
// 3D, miles de secuencias de color) en cada fotograma, y lipgloss lo medía varias
// veces con segmentación Unicode completa (un tercio del tiempo del fotograma).
// Aquí cada línea se mide una vez y con wcwidth, que basta para nuestros glifos
// (todos de 1 celda; ver art.TestGlyphsAreOneCellWide).
func (m *Model) box(r rect, border color.Color, content string) string {
	in := r.inner()
	bs := lipgloss.NewStyle().Foreground(border)
	pre, post := sgr(lipgloss.NewStyle().Foreground(m.th().Fg)) // texto sin estilo → Fg
	side := bs.Render("│")
	lines := strings.SplitN(content, "\n", in.h+1)
	var b strings.Builder
	b.WriteString(bs.Render("╭" + strings.Repeat("─", in.w) + "╮"))
	for y := range in.h {
		l := ""
		if y < len(lines) {
			l = lines[y]
		}
		wd := ansi.StringWidthWc(l)
		if wd > in.w {
			l, wd = ansi.TruncateWc(l, in.w, ""), in.w
		}
		b.WriteString("\n" + side + pre + l + post + strings.Repeat(" ", in.w-wd) + side)
	}
	b.WriteString("\n" + bs.Render("╰"+strings.Repeat("─", in.w)+"╯"))
	return b.String()
}

// sgr devuelve las secuencias que abren y cierran el estilo st, para envolver
// texto sin volver a medirlo.
func sgr(st lipgloss.Style) (pre, post string) {
	s := st.Render("x")
	i := strings.Index(s, "x")
	return s[:i], s[i+1:]
}

// viewTopBar: filial seleccionada, recursos, Red, velocidad y fecha. Si no cabe en
// el ancho, se recorta primero la fecha y después el nombre de la filial.
func (m *Model) viewTopBar() string {
	th := m.th()
	p := m.Planet()
	rate, capa := m.U.Rates(p), engine.Capacity(p)
	names := [3]string{"FE", "SQ", "PL"}
	var parts, lean []string // lean: sin las tasas por hora
	for i := range p.Res {
		st := fg(th.Fg)
		if p.Res[i] >= capa[i]*0.9 {
			st = fg(th.Warn)
		}
		parts = append(parts, fg(th.Accent2).Render(names[i])+" "+st.Render(num(p.Res[i]))+fg(th.Dim).Render(" +"+num(rate[i])+"/h"))
		lean = append(lean, fg(th.Accent2).Render(names[i])+" "+st.Render(num(p.Res[i])))
	}
	prod, cons := m.U.Energy(p)
	red := fg(th.Good).Render("RED +" + num(prod-cons))
	if cons > prod {
		red = fg(th.Bad).Render("RED " + num(prod-cons))
	}
	sep := fg(th.Dim).Render(" │ ")

	ident := fg(th.Accent2).Bold(true).Render("◎ " + p.Name + " " + p.Coords.String())
	short := fg(th.Accent2).Bold(true).Render("◎ " + p.Coords.String())
	if ps := m.U.PlanetsOf(PlayerID); len(ps) > 1 {
		hint := " " + fg(th.Fg).Render(fmt.Sprintf("[%d/%d]", slices.Index(ps, p)+1, len(ps))) + " " + fg(th.Dim).Render("[ ]")
		ident, short = ident+hint, short+hint
	}
	speed := fg(th.Dim).Render(fmt.Sprintf("x%g", m.U.Speed))
	stats := strings.Join(parts, "  ") + sep + red + sep + speed
	leanStats := strings.Join(lean, "  ") + sep + red + sep + speed
	date := fg(th.Dim).Render(loreDate(m.U.Now))
	if p := m.perf.label(m.fps()); p != "" {
		date = fg(th.Warn).Render(p) // modo diagnóstico: la fecha cede su sitio
	}
	cands := []string{ident + sep + stats + sep + date, ident + sep + stats, short + sep + stats, stats}
	if alert := raidAlert(m); alert != "" {
		// Con una incursión, la alerta pesa más que las tasas: si no cabe, se quitan antes.
		cands = []string{ident + sep + stats + sep + date + alert, ident + sep + stats + alert,
			short + sep + stats + alert, stats + alert, leanStats + alert}
	}
	for _, bar := range cands {
		if lipgloss.Width(bar) <= m.w-2 {
			return bar
		}
	}
	return cands[len(cands)-1]
}

// cyclePlanet cambia a la filial anterior (-1) o siguiente (+1), con vuelta.
func (m *Model) cyclePlanet(dir int) {
	ps := m.U.PlanetsOf(PlayerID)
	cur := m.Planet()
	for i, p := range ps {
		if p == cur {
			m.planet = ps[(i+dir+len(ps))%len(ps)].ID
			return
		}
	}
}

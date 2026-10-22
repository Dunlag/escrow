package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/Dunlag/escrow/save"
	"github.com/Dunlag/escrow/tui/art"
	"github.com/Dunlag/escrow/tui/fx"
)

// Opciones navegables de AJUSTES. optRow es la fila del panel de la primera.
const (
	optCalm = iota
	optPalette
	optFPS
	optSave
	nOpts
	optRow = 2
)

// fpsChoice son las cadencias elegidas (Config.FPS, o la de por defecto si no hay).
func fpsChoice(m *Model) int {
	if m.Cfg.FPS > 0 {
		return m.Cfg.FPS
	}
	return defaultFPS
}

// settingsScreen es AJUSTES: preferencias del cliente (Config), datos de solo
// lectura y LEDGER-7 en su visor 3D.
type settingsScreen struct {
	sel int
	art viewer
}

func (*settingsScreen) title() string { return "AJUSTES" }

func (s *settingsScreen) update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			s.sel = max(s.sel-1, 0)
		case "down", "j":
			s.sel = min(s.sel+1, nOpts-1)
		case "enter", "space", " ", "right":
			s.change(m, 1)
		case "left":
			s.change(m, -1)
		}
	case clickMsg:
		// Los clics sobre el visor (a la derecha) no son opciones.
		_, _, panel, _ := layout(m.w, m.h)
		if lw, _ := splitViewer(panel.inner().w); msg.X >= lw {
			return nil
		}
		if i := msg.Y - optRow; i >= 0 && i < nOpts {
			s.sel = i
			s.change(m, 1)
		}
	}
	return nil
}

// change aplica la opción seleccionada. dir (+1/-1) decide hacia dónde recorre la paleta.
func (s *settingsScreen) change(m *Model, dir int) {
	switch s.sel {
	case optCalm:
		m.Cfg.Calm = !m.Cfg.Calm
	case optPalette:
		n := len(Themes)
		m.Cfg.Palette = ((m.Cfg.Palette+dir)%n + n) % n
	case optFPS:
		i := slices.Index(FPSOptions, fpsChoice(m))
		if i < 0 {
			i = slices.Index(FPSOptions, defaultFPS)
		}
		n := len(FPSOptions)
		m.Cfg.FPS = FPSOptions[((i+dir)%n+n)%n]
	case optSave:
		if m.save() == nil { // si falla, save() ya lo ha dicho
			m.say("Partida archivada. Las copias de seguridad son cosa suya, no nuestra.")
		}
		return
	}
	m.saveConfig()
}

func (s *settingsScreen) view(m *Model, w, h int) string {
	th := m.th()
	lw, _ := splitViewer(w)
	anim := "Completas"
	if m.Cfg.Calm {
		anim = "Reducidas"
	}
	labels := [nOpts]string{
		"Animaciones: " + anim,
		"Paleta: " + m.th().Name,
		fmt.Sprintf("Fluidez: %d fps", fpsChoice(m)),
		"Guardar partida ahora",
	}
	lines := wrapStyled(fg(th.Dim), "Preferencias del cliente: no tocan el universo.", lw)
	lines = append(lines, "")
	for i, l := range labels {
		mark, st := "  ", fg(th.Fg)
		if i == s.sel {
			mark, st = "▸ ", fg(th.Accent).Bold(true)
		}
		line := st.Render(mark + l)
		if i == optFPS {
			hint := "más fps = más CPU; pruebe 60"
			if m.Cfg.Calm {
				hint = "en calma: 10 fps"
			}
			line += fg(th.Dim).Render("  " + hint)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", fg(th.Accent2).Bold(true).Render("SOLO LECTURA"))
	lines = append(lines, wrapStyled(fg(th.Fg), fmt.Sprintf("Velocidad del universo: x%g", m.U.Speed)+
		" · fijada por el tribunal al crear la partida", lw)...)
	lines = append(lines, wrapStyled(fg(th.Dim), "Ruta de la partida: "+m.opts.SavePath, lw)...)
	// Lo que sobra, para el historial de LEDGER-7 (la más reciente, arriba).
	if room := h - len(lines) - 2; room > 0 {
		hist := ledgerLines(m, lw)
		lines = append(lines, "", fg(th.Accent2).Bold(true).Render("HISTORIAL DE LEDGER-7"))
		lines = append(lines, hist[:min(len(hist), room)]...)
	}
	body := strings.Join(fit(lines, lw, h), "\n")
	return withViewer(m, &s.art, body, art.Ledger(ledgerTalk(m)), "run.ledger7(online)", w, h)
}

// ledgerLines es el historial de LEDGER-7 en w columnas, la línea más reciente primero:
// las noticias en Dim con ▪, los peligros en Bad y lo demás en Fg.
func ledgerLines(m *Model, w int) []string {
	th := m.th()
	var out []string
	for i := len(m.led.lines) - 1; i >= 0; i-- {
		l := m.led.lines[i]
		st := fg(th.Fg)
		switch l.style {
		case styleNews:
			st = fg(th.Dim)
			out = append(out, wrapStyled(st, "▪ "+l.text, w)...)
			continue
		case styleDanger:
			st = fg(th.Bad)
		}
		out = append(out, wrapStyled(st, l.text, w)...)
	}
	return out
}

// ledgerTalk dice cuánto habla LEDGER-7 (0..1): 1 mientras el ticker escribe la
// última línea (a 40 caracteres por segundo) y luego cae a 0 en un segundo. Con
// animaciones reducidas no habla.
func ledgerTalk(m *Model) float64 {
	if m.Cfg.Calm || len(m.led.lines) == 0 {
		return 0
	}
	n := utf8.RuneCountInString(m.led.lines[len(m.led.lines)-1].text)
	typed := n * fx.FPS / 40 // fotogramas que tarda en escribirse
	k := m.frame - m.led.since
	if k < typed {
		return 1
	}
	return max(0, 1-float64(k-typed)/fx.FPS)
}

// configFile es config.json.gz, en el mismo directorio que la partida.
func configFile(savePath string) string {
	return filepath.Join(filepath.Dir(savePath), "config.json.gz")
}

// LoadConfig lee las preferencias junto a la partida. Si no existen o fallan, devuelve Config{}.
func LoadConfig(savePath string) Config {
	var c Config
	if err := save.Load(configFile(savePath), &c); err != nil {
		return Config{}
	}
	if c.Palette < 0 || c.Palette >= len(Themes) {
		c.Palette = 0 // un archivo editado a mano no puede tirar la paleta
	}
	if c.FPS != 0 && !slices.Contains(FPSOptions, c.FPS) {
		c.FPS = 0 // ni la cadencia
	}
	return c
}

// saveConfig guarda las preferencias. Se llama cada vez que cambia un ajuste.
func (m *Model) saveConfig() {
	if m.opts.SavePath == "" {
		return
	}
	if err := save.Save(configFile(m.opts.SavePath), m.Cfg); err != nil {
		m.say("ERROR al guardar los ajustes: " + err.Error())
	}
}

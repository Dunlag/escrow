package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/save"
)

// Opciones navegables de AJUSTES. optRow es la fila del panel de la primera.
const (
	optCalm = iota
	optPalette
	optSave
	nOpts
	optRow = 2
)

// settingsScreen es AJUSTES: preferencias del cliente (Config) y datos de solo lectura.
type settingsScreen struct{ sel int }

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
	anim := "Completas"
	if m.Cfg.Calm {
		anim = "Reducidas"
	}
	labels := [nOpts]string{
		"Animaciones: " + anim,
		"Paleta: " + m.th().Name,
		"Guardar partida ahora",
	}
	lines := []string{fg(th.Dim).Render("Preferencias del cliente: no tocan el universo."), ""}
	for i, l := range labels {
		mark, st := "  ", fg(th.Fg)
		if i == s.sel {
			mark, st = "▸ ", fg(th.Accent).Bold(true)
		}
		lines = append(lines, st.Render(mark+l))
	}
	lines = append(lines, "",
		fg(th.Accent2).Bold(true).Render("SOLO LECTURA"),
		fg(th.Fg).Render(fmt.Sprintf("Velocidad del universo: x%g", m.U.Speed))+
			fg(th.Dim).Render(" · fijada por el tribunal al crear la partida"),
		fg(th.Dim).Render("Ruta de la partida: "+m.opts.SavePath),
	)
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(strings.Join(lines, "\n"))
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

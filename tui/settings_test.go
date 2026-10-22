package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// settings abre AJUSTES en una partida de prueba.
func settings(t *testing.T) *Model {
	t.Helper()
	m, _ := game(t)
	m.Update(key("7"))
	if m.cur != scrSettings {
		t.Fatalf("no está en AJUSTES: %d", m.cur)
	}
	return m
}

func TestSettingsPaletteChangesTheme(t *testing.T) {
	m := settings(t)
	before := m.th().Name
	m.Update(key("j")) // paleta
	m.Update(key("enter"))
	if m.th().Name == before {
		t.Fatalf("la paleta sigue en %q", before)
	}
	m.Update(key("enter")) // vuelve a la primera
	if m.th().Name != before {
		t.Fatalf("la paleta no da la vuelta: %q", m.th().Name)
	}
}

func TestSettingsCalmAndClickPersist(t *testing.T) {
	m := settings(t)
	m.Update(key("enter")) // animaciones (fila 0)
	if !m.Cfg.Calm {
		t.Fatal("enter no activa el modo calma")
	}
	_, _, panel, _ := layout(m.w, m.h)
	in := panel.inner()
	m.Update(click(in.x+2, in.y+optRow+1)) // clic en la paleta
	if m.Cfg.Palette != 1 {
		t.Fatalf("clic en la paleta: %d", m.Cfg.Palette)
	}
	got := LoadConfig(m.opts.SavePath)
	if got != m.Cfg {
		t.Fatalf("config guardada %+v, quiero %+v", got, m.Cfg)
	}
}

func TestSettingsLeftRightCycleWithoutLeaving(t *testing.T) {
	m := settings(t)
	m.Update(key("j"))
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.Cfg.Palette != 1 {
		t.Fatalf("← desde la primera paleta: %d", m.Cfg.Palette)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.Cfg.Palette != 0 {
		t.Fatalf("→: %d", m.Cfg.Palette)
	}
}

func TestSettingsSaveNowWritesGame(t *testing.T) {
	m := settings(t)
	m.Update(key("j"))
	m.Update(key("j"))
	m.Update(key("j"))
	m.Update(key("enter"))
	if !strings.Contains(m.led.lines[len(m.led.lines)-1].text, "archivada") {
		t.Fatalf("LEDGER-7 no confirma: %q", m.led.lines)
	}
	if _, err := os.Stat(m.opts.SavePath); err != nil {
		t.Fatalf("la partida no se escribió: %v", err)
	}
}

func TestSettingsReadOnlyInfoAndFit(t *testing.T) {
	m := settings(t)
	s := (&settingsScreen{}).view(m, 300, 12)
	for _, want := range []string{"x1", "fijada por el tribunal", m.opts.SavePath} {
		if !strings.Contains(s, want) {
			t.Errorf("AJUSTES sin %q", want)
		}
	}
	fits(t, (&settingsScreen{}).view(m, 60, 12), 60, 12)
	fits(t, (&settingsScreen{}).view(m, 18, 3), 18, 3)
}

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json.gz")
	if got := LoadConfig(path); got != (Config{}) {
		t.Fatalf("sin archivo: %+v", got)
	}
	m := New(Options{SavePath: path})
	m.Cfg = Config{Calm: true, Palette: 1}
	m.saveConfig()
	if got := LoadConfig(path); got != m.Cfg {
		t.Fatalf("LoadConfig = %+v, quiero %+v", got, m.Cfg)
	}
}

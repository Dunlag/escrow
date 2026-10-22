package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Dunlag/escrow/engine"
)

// boot crea un Model en el arranque, con reloj falso y terminal de 100×30. Con save,
// hay una partida guardada de dos horas antes.
func boot(t *testing.T, save, calm bool) (*Model, *engine.Universe) {
	t.Helper()
	var u *engine.Universe
	if save {
		u = engine.NewUniverse(1, 1, t0.Add(-2*time.Hour))
		u.AddPlayer(PlayerID, "Franquicia")
	}
	m := New(Options{Universe: u, SavePath: filepath.Join(t.TempDir(), "p.json.gz"), Speed: 1, Config: Config{Calm: calm}})
	m.now = func() time.Time { return t0 }
	t.Cleanup(func() { m.checkSave(true) })
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m, u
}

// finish deja correr el arranque hasta el final (los ticks valen 1/fps de segundo).
func finish(m *Model) {
	for i := 0; i <= 10*bootEnd && !m.bootDone(); i++ {
		m.Update(tickMsg(t0))
	}
	m.Update(tickMsg(t0))
}

func TestBootNoSaveHasNoContinue(t *testing.T) {
	m, _ := boot(t, false, false)
	m.Update(key("x")) // salta la animación
	v := m.View().Content
	if strings.Contains(v, "Continuar") {
		t.Error("sin partida guardada aparece Continuar")
	}
	if !strings.Contains(v, "Nueva partida") || !strings.Contains(v, "Salir") {
		t.Error("faltan opciones del menú")
	}
}

func TestBootContinueEntersGame(t *testing.T) {
	m, u := boot(t, true, false)
	m.Update(key("x"))
	if v := m.View().Content; !strings.Contains(v, "Continuar  ("+loreDate(u.Now)+")") {
		t.Fatal("Continuar no muestra la fecha de la partida")
	}
	m.Update(key("enter")) // Continuar es la opción marcada al haber partida
	if m.phase != phaseGame || m.U != u {
		t.Fatal("Enter en Continuar no entra en la partida guardada")
	}
}

func TestBootAnyKeySkipsAnimation(t *testing.T) {
	m, _ := boot(t, false, false)
	if strings.Contains(m.View().Content, "Nueva partida") {
		t.Fatal("el menú aparece antes de terminar la animación")
	}
	m.Update(key("x"))
	if m.phase != phaseBoot || !m.bootDone() {
		t.Fatal("una tecla no salta la animación o cambió de fase")
	}
	if !strings.Contains(m.View().Content, "Nueva partida") {
		t.Fatal("tras saltar no aparece el menú")
	}
}

func TestBootAnimationEndsByItself(t *testing.T) {
	m, _ := boot(t, false, false)
	finish(m)
	if !strings.Contains(m.View().Content, "Nueva partida") {
		t.Fatal("la animación no termina sola")
	}
}

func TestBootCalmGoesStraightToMenu(t *testing.T) {
	m, _ := boot(t, false, true)
	if !strings.Contains(m.View().Content, "Nueva partida") {
		t.Fatal("con Calm no se va directo al menú")
	}
}

func TestBootTicksDoNotAdvanceUniverse(t *testing.T) {
	m, u := boot(t, true, false)
	for i := range 5 {
		m.Update(tickMsg(t0.Add(time.Duration(i) * time.Second)))
	}
	if !u.Now.Equal(t0.Add(-2 * time.Hour)) {
		t.Fatal("el arranque avanzó el universo")
	}
	m.Update(key("x"))
	m.Update(key("enter")) // Continuar
	if n := len(m.led.lines); n == 0 || !strings.Contains(m.led.lines[n-1].text, "2.0") {
		t.Fatalf("sin aviso de bienvenida tras 2 h: %q", m.led.lines)
	}
}

func TestBootNewAsksBeforeReplacing(t *testing.T) {
	m, old := boot(t, true, false)
	m.Update(key("x"))
	m.Update(key("j")) // Nueva partida
	m.Update(key("enter"))
	if !strings.Contains(m.View().Content, "¿Confirmar? (s/n)") {
		t.Fatal("no pide confirmación")
	}
	m.Update(key("n"))
	if m.phase != phaseBoot || m.U != old || m.boot.confirm {
		t.Fatal("n no cancela")
	}
	m.Update(key("enter"))
	m.Update(key("s"))
	if m.phase != phaseGame || m.U == old {
		t.Fatal("s no crea una partida nueva")
	}
}

func TestBootClickRunsOption(t *testing.T) {
	m, _ := boot(t, false, false)
	m.Update(key("x"))
	row := bootMenuRows(m.w, m.h, false)[0]
	if line := strings.Split(m.View().Content, "\n")[row.y]; !strings.Contains(line, "Nueva partida") {
		t.Fatalf("la zona del clic no coincide con la fila: %q", line)
	}
	m.Update(click(row.x+2, row.y))
	if m.phase != phaseGame {
		t.Fatal("el clic en Nueva partida no entra al juego")
	}
}

func TestBootSalirQuits(t *testing.T) {
	m, _ := boot(t, false, false)
	m.Update(key("x"))
	m.Update(key("j")) // Salir
	_, cmd := m.Update(key("enter"))
	if cmd == nil {
		t.Fatal("Salir no devuelve comando")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("Salir no cierra el programa")
	}
}

func TestBootViewFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{MinW, MinH}, {100, 30}, {160, 50}} {
		m, _ := boot(t, true, false)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		check := func(state string) {
			t.Helper()
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != size[1] {
				t.Errorf("%v %s: %d líneas", size, state, len(lines))
			}
			for _, l := range lines {
				if w := lipgloss.Width(l); w > size[0] {
					t.Errorf("%v %s: línea de %d celdas", size, state, w)
				}
			}
		}
		check("animación")
		m.Update(key("x"))
		check("menú")
		m.Update(key("j"))
		m.Update(key("enter"))
		check("confirmación")
	}
}

// Al acabar el arranque en 160×45 están el prompt, el visor y el menú, y la vista
// mide exactamente h líneas. En los bordes del tamaño mínimo (80×30 con visor, 80×29
// y 80×24 sin él) también cabe todo.
func TestBootEndsWithPromptAndMenu(t *testing.T) {
	for _, size := range [][2]int{{160, 45}, {80, 30}, {80, 29}, {MinW, MinH}} {
		m, _ := boot(t, true, false)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		finish(m)
		v := m.View().Content
		if !strings.Contains(v, "Nueva partida") {
			t.Errorf("%v: al acabar el arranque no hay menú:\n%s", size, v)
		}
		if bootBig(size[0], size[1]) != strings.Contains(v, "‹") {
			t.Errorf("%v: el visor 3D debería estar=%v", size, bootBig(size[0], size[1]))
		}
		if !strings.Contains(v, bootPrompt) {
			t.Errorf("%v: al acabar el arranque falta %q:\n%s", size, bootPrompt, v)
		}
		if n := len(strings.Split(v, "\n")); n != size[1] {
			t.Errorf("%v: la vista tiene %d líneas, quiero %d", size, n, size[1])
		}
		fits(t, v, size[0], size[1])
	}
}

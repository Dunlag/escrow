package tui

import (
	"strings"
	"testing"

	"github.com/Dunlag/escrow/engine"
)

// Con un panel ancho, ACTIVOS muestra el visor 3D del edificio seleccionado con su
// etiqueta, y todo cabe en el panel.
func TestAssetsShowsBuildingViewer(t *testing.T) {
	m, _ := game(t)
	m.Cfg.Calm = true
	const w, h = 120, 24
	out := (&assetsScreen{}).view(m, w, h)
	for _, want := range []string{"‹", "run.ferrite_mine(nv0)"} {
		if !strings.Contains(out, want) {
			t.Errorf("ACTIVOS sin %q:\n%s", want, out)
		}
	}
	fits(t, out, w, h)
}

// Mientras se construye, el visor de ese edificio usa el progreso real de la obra.
func TestAssetsBuildingSceneTracksBuild(t *testing.T) {
	m, _ := game(t)
	if err := m.apply(engine.CmdBuild, "ferrite_mine"); err != nil {
		t.Fatal(err)
	}
	// En obra, Accents sube a 0,1 (chispas); el edificio que no se construye no.
	if s := assetsSpec.scene(m, "ferrite_mine", 0); s.Name != "bld:ferrite_mine" || s.Accents < 0.05 {
		t.Errorf("en obra: escena %q con acentos %v", s.Name, s.Accents)
	}
	if s := assetsSpec.scene(m, "lab", 2); s.Name != "bld:lab" || s.Accents >= 0.05 {
		t.Errorf("sin obra: escena %q con acentos %v", s.Name, s.Accents)
	}
}

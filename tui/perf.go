package tui

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// perfMeter mide la fluidez real: fotogramas por segundo y lo que tarda View.
// Se activa con ESCROW_DEBUG=fps y se ve en la barra superior; sirve para
// comparar terminales (lo que el terminal tarda en pintar no se ve aquí, pero sí
// los fotogramas que se pierden porque el programa espera a que escriba).
type perfMeter struct {
	on     bool
	since  time.Time // inicio de la ventana de un segundo
	count  int       // ticks en la ventana
	fps    int       // ticks del último segundo completo
	viewMs float64   // media móvil de View en ms
}

func newPerfMeter() perfMeter {
	return perfMeter{on: strings.Contains(os.Getenv("ESCROW_DEBUG"), "fps")}
}

// frame apunta un tick en t.
func (p *perfMeter) frame(t time.Time) {
	if !p.on {
		return
	}
	p.count++
	if p.since.IsZero() {
		p.since = t
	}
	if d := t.Sub(p.since); d >= time.Second {
		p.fps = int(float64(p.count)/d.Seconds() + 0.5)
		p.count, p.since = 0, t
	}
}

// view apunta lo que ha tardado un View.
func (p *perfMeter) view(d time.Duration) {
	if p.on {
		p.viewMs += (float64(d.Microseconds())/1000 - p.viewMs) * 0.1
	}
}

// label es el texto para la barra superior ("" si está apagado).
func (p *perfMeter) label(target int) string {
	if !p.on {
		return ""
	}
	return fmt.Sprintf("%d/%d fps · %.1f ms", p.fps, target, p.viewMs)
}

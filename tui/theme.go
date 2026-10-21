package tui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"time"

	"charm.land/lipgloss/v2"
)

// Theme son los tokens de color. Las pantallas usan estos tokens, nunca colores sueltos.
// Bubble Tea reduce el color automáticamente en terminales sin truecolor.
type Theme struct {
	Name                                          string
	Bg, Fg, Dim, Accent, Accent2, Warn, Good, Bad color.Color
}

// Themes son las paletas disponibles en Ajustes.
var Themes = []Theme{
	{
		Name: "Neón",
		Bg:   lipgloss.Color("#0a0a12"), Fg: lipgloss.Color("#d8d8f0"), Dim: lipgloss.Color("#5a5a7a"),
		Accent: lipgloss.Color("#ff2bd6"), Accent2: lipgloss.Color("#00e5ff"),
		Warn: lipgloss.Color("#ffb000"), Good: lipgloss.Color("#39ff88"), Bad: lipgloss.Color("#ff3355"),
	},
	{
		Name: "Ámbar CRT",
		Bg:   lipgloss.Color("#0d0800"), Fg: lipgloss.Color("#ffb000"), Dim: lipgloss.Color("#7a5200"),
		Accent: lipgloss.Color("#ffcc33"), Accent2: lipgloss.Color("#ff9900"),
		Warn: lipgloss.Color("#ffe066"), Good: lipgloss.Color("#ffd27f"), Bad: lipgloss.Color("#ff5c33"),
	},
}

// fg devuelve un estilo con ese color de texto.
func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// num formatea al estilo español: 1.204.330 (sin decimales, redondeo hacia abajo).
func num(v float64) string {
	n := int64(math.Floor(v))
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + s
}

// dur formatea una duración como hh:mm:ss (o "Nd hh:mm:ss" si pasa de un día).
func dur(d time.Duration) string {
	d = d.Round(time.Second)
	days := d / (24 * time.Hour)
	d -= days * 24 * time.Hour
	s := fmt.Sprintf("%02d:%02d:%02d", d/time.Hour, d%time.Hour/time.Minute, d%time.Minute/time.Second)
	if days > 0 {
		s = fmt.Sprintf("%dd %s", days, s)
	}
	return s
}

// loreYear desplaza el calendario real al del lore: 2026 → 2491.
const loreYear = 465

func loreDate(t time.Time) string {
	return t.AddDate(loreYear, 0, 0).Format("2006.01.02 15:04")
}

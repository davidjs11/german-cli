package main

import (
	"image/color"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// theme holds the colours, in a variant for dark or light terminals.
type theme struct {
	der, die, das                            color.Color // one fixed colour per gender
	green, red, orange, cyan, purple, yellow color.Color
	dim, faint, bar                          color.Color
}

func newTheme(dark bool) theme {
	pick := lipgloss.LightDark(dark)
	c := func(light, dark string) color.Color {
		return pick(lipgloss.Color(light), lipgloss.Color(dark))
	}
	return theme{
		der:    c("#1D5FD1", "#6CB6FF"),
		die:    c("#C2257A", "#FF7AB8"),
		das:    c("#8F6400", "#FFD166"),
		green:  c("#1B7F3B", "#6EE787"),
		red:    c("#C62828", "#FF6B6B"),
		orange: c("#B34700", "#FFA657"),
		cyan:   c("#007A87", "#56D4DD"),
		purple: c("#6F42C1", "#C297FF"),
		yellow: c("#8F6400", "#FFD166"),
		dim:    c("#66707B", "#8B949E"),
		faint:  c("#C4CAD1", "#3B434D"),
		bar:    c("#E8EBEF", "#21262D"),
	}
}

func fg(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Render(s)
}

func bold(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Bold(true).Render(s)
}

// gender returns the colour for der, die or das.
func (t theme) gender(article string) color.Color {
	switch article {
	case "der":
		return t.der
	case "die":
		return t.die
	case "das":
		return t.das
	}
	return t.cyan
}

func (t theme) word(w Word) string {
	c := t.gender(w.Article)
	if w.PluralOnly() {
		c = t.cyan
	}
	return bold(c, w.German())
}

// box draws a panel of exactly w by h cells with a title in its border.
// Content that does not fit is cut off.
func box(title, body string, w, h int, c color.Color) string {
	inner := w - 4
	title = ansi.Truncate(title, inner-2, "…")
	fill := max(0, w-5-lipgloss.Width(title))
	var b strings.Builder
	b.WriteString(fg(c, "┌─ ") + bold(c, title) + fg(c, " "+strings.Repeat("─", fill)+"┐"))
	lines := strings.Split(body, "\n")
	for i := range h - 2 {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], inner, "…")
		}
		pad := strings.Repeat(" ", max(0, inner-lipgloss.Width(line)))
		b.WriteString("\n" + fg(c, "│") + " " + line + pad + " " + fg(c, "│"))
	}
	b.WriteString("\n" + fg(c, "└"+strings.Repeat("─", w-2)+"┘"))
	return b.String()
}

// meter draws a bar of the given width, fading from one colour to another.
func (t theme) meter(part, total, width int, from, to color.Color) string {
	n := 0
	if total > 0 {
		n = part * width / total
		if part > 0 {
			n = max(n, 1)
		}
	}
	var b strings.Builder
	for i, c := range lipgloss.Blend1D(max(width, 2), from, to) {
		if i < n {
			b.WriteString(fg(c, "█"))
		}
	}
	return b.String() + fg(t.faint, strings.Repeat("░", width-n))
}

func center(w int, s string) string { return lipgloss.PlaceHorizontal(w, lipgloss.Center, s) }

var sheetTokens = regexp.MustCompile(
	`\b(nominative|nom|accusative|acc|dative|dat|genitive|gen|haben|sein)\b|→|"[^"]*"|\B-\(?[a-zäöü]+\)?[a-zäöü]*`)

// sheet colours a cheatsheet: each case has its own colour, endings stand out.
func (t theme) sheet(s string) string {
	return sheetTokens.ReplaceAllStringFunc(s, func(m string) string {
		switch m {
		case "nominative", "nom":
			return bold(t.green, m)
		case "accusative", "acc":
			return bold(t.orange, m)
		case "dative", "dat":
			return bold(t.purple, m)
		case "genitive", "gen":
			return bold(t.red, m)
		case "haben", "sein", "→":
			return fg(t.cyan, m)
		}
		return fg(t.yellow, m)
	})
}

// overlay puts a window in the middle of a screen of w by h cells.
func overlay(screen, window string, w, h int) string {
	x, y := (w-lipgloss.Width(window))/2, (h-lipgloss.Height(window))/2
	out := lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(window).X(max(0, x)).Y(max(0, y)).Z(1),
	).Render()
	// The compositor drops trailing blanks; without them the screen would be
	// centred anew and move.
	return lipgloss.NewStyle().Width(w).Render(out)
}

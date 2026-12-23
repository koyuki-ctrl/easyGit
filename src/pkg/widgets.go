package pkg

import (
	"image/color"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	cGreen   = lipgloss.Color("#3fdc3f")
	cRed     = lipgloss.Color("#ff5c5c")
	cYellow  = lipgloss.Color("#e5d04a")
	cCyan    = lipgloss.Color("#3fd7e0")
	cMagenta = lipgloss.Color("#d98cff")
	cBlue    = lipgloss.Color("#1c3fb0")
	cGray    = lipgloss.Color("#262626")
	cBorder  = lipgloss.Color("#4bbef3")
)

func distribute(total int, weights []int) []int {
	n := len(weights)
	sumW := 0
	for _, w := range weights {
		sumW += w
	}
	if sumW == 0 {
		weights = make([]int, n)
		for i := range weights {
			weights[i] = 1
		}
		sumW = n
	}
	res := make([]int, n)
	distributed := 0
	for i := 0; i < n-1; i++ {
		res[i] = total * weights[i] / sumW
		distributed += res[i]
	}
	res[n-1] = total - distributed
	return res
}

func leftPanelHeights(m Model) []int {
	total := max(m.hterm-1, 15)
	p0 := 3
	remaining := total - p0
	weights := make([]int, 4)
	for i := 0; i < 4; i++ {
		if m.panel == i+1 {
			weights[i] = 3
		} else {
			weights[i] = 1
		}
	}
	sizes := distribute(remaining, weights)
	return append([]int{p0}, sizes...)
}

func rightPanelHeights(m Model) []int {
	total := max(m.hterm-1, 8)
	return distribute(total, []int{4, 1})
}

// ---------- Box ----------

func boxWithTitle(title, content, footer string, w, h int, c color.Color, active bool) string {
	if w < 4 || h < 3 {
		return ""
	}
	b := lipgloss.RoundedBorder()
	titleStyle := lipgloss.NewStyle().Foreground(c)
	if active {
		titleStyle = titleStyle.Bold(true)
	}
	innerH := h - 2

	if footer != "" {
		maxContent := innerH - 1
		if maxContent < 0 {
			maxContent = 0
		}
		content = lipgloss.NewStyle().Height(maxContent).MaxHeight(maxContent).Render(content)
		content = lipgloss.JoinVertical(lipgloss.Left, content, footer)
	}

	body := lipgloss.NewStyle().
		Border(b).
		BorderTop(false).
		BorderForeground(c).
		PaddingLeft(1).
		Width(w).
		Height(h - 1).
		Render(content)

	label := " " + title + " "
	remaining := w - 3 - lipgloss.Width(label)
	if remaining < 0 {
		remaining = 0
	}
	top := b.TopLeft + b.Top + titleStyle.Render(label) + strings.Repeat(b.Top, remaining) + b.TopRight

	return top + "\n" + body
}

// ---------- Item rendering ----------

func clipLines(s string, maxLines int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[:min(len(lines), max(maxLines, 0))], "\n")
}

func fit(s string, width int) string {
	return ansi.Truncate(s, max(width, 0), "…")
}

func scroll(lines []string, sel, height, width int) string {
	start := max(0, sel-height+1)
	lines = lines[min(start, len(lines)):]
	for i := range lines {
		lines[i] = fit(lines[i], width)
	}
	return clipLines(strings.Join(lines, "\n"), height)
}

func renderListItem(text string, selected, active bool, width int) string {
	if selected {
		style := lipgloss.NewStyle().Width(width)
		if active {
			style = style.Background(cBlue).Foreground(lipgloss.Color("#ffffff")).Bold(true)
		} else {
			style = style.Background(cGray)
		}
		return style.Render(fit(text, width))
	}
	return text
}

func renderFileList(m Model, panelWidth, innerH int) string {
	if len(m.files) == 0 {
		return lipgloss.NewStyle().Foreground(cYellow).Render("Rien à valider.")
	}
	lines := make([]string, 0, len(m.files))
	for i, f := range m.files {
		var text, plain string
		plain = string([]byte{f.x, f.y, ' '}) + clean(f.name)
		sel := i == m.selected[1]
		active := m.panel == 1
		if sel {
			text = renderListItem(plain, true, active, panelWidth)
		} else if f.staged && f.y == ' ' {
			text = lipgloss.NewStyle().Foreground(cGreen).Render(plain)
		} else {
			text = lipgloss.NewStyle().Foreground(cRed).Render(plain)
		}
		lines = append(lines, text)
	}
	return scroll(lines, m.selected[1], innerH, panelWidth)
}

func renderBranchList(m Model, panelWidth, innerH int) string {
	lines := make([]string, 0, len(m.branches))
	for i, b := range m.branches {
		var plain string
		if b == m.cur {
			plain = "* " + b
		} else {
			plain = "  " + b
		}
		sel := i == m.selected[2]
		active := m.panel == 2
		if sel {
			lines = append(lines, renderListItem(plain, true, active, panelWidth))
		} else if b == m.cur {
			lines = append(lines, lipgloss.NewStyle().Foreground(cGreen).Render(plain))
		} else {
			lines = append(lines, plain)
		}
	}
	return scroll(lines, m.selected[2], innerH, panelWidth)
}

func renderCommitList(m Model, panelWidth, innerH int) string {
	lines := make([]string, 0, len(m.commits))
	for i, c := range m.commits {
		sel := i == m.selected[3]
		active := m.panel == 3
		if sel {
			lines = append(lines, renderListItem(c, true, active, panelWidth))
		} else {
			hash := lipgloss.NewStyle().Foreground(cYellow).Render(firstWord(c))
			msg := restOf(c)
			if msg != "" {
				lines = append(lines, hash+" "+msg)
			} else {
				lines = append(lines, hash)
			}
		}
	}
	return scroll(lines, m.selected[3], innerH, panelWidth)
}

func renderStashList(m Model, panelWidth, innerH int) string {
	if len(m.stash) == 0 {
		return lipgloss.NewStyle().Foreground(cYellow).Render("Stash vide.")
	}
	lines := make([]string, 0, len(m.stash))
	for i, s := range m.stash {
		plain := "stash@" + "{" + itoa(i) + "} " + s
		sel := i == m.selected[4]
		active := m.panel == 4
		if sel {
			lines = append(lines, renderListItem(plain, true, active, panelWidth))
		} else {
			lines = append(lines, plain)
		}
	}
	return scroll(lines, m.selected[4], innerH, panelWidth)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [8]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(b[pos:])
}

// ---------- Panels ----------

func renderStatePanel(m Model, innerH int) string {
	up := lipgloss.NewStyle().Foreground(cGreen).Render("↑" + itoa(m.ahead))
	down := lipgloss.NewStyle().Foreground(cRed).Render("↓" + itoa(m.behind))
	br := lipgloss.NewStyle().Foreground(cGreen).Render(m.cur)
	line := up + " " + down + " " + filepath.Base(m.root) + " → " + br
	if m.state != "" {
		line += " " + lipgloss.NewStyle().Foreground(cYellow).Render("("+m.state+" en cours)")
	}
	if m.busy {
		line += " …"
	}
	return clipLines(line, innerH)
}

func leftPanelTitles() []string {
	return []string{"État", "Fichiers", "Branches", "Commits", "Stash"}
}

func renderLeftPanels(m Model, w, totalH int) string {
	heights := leftPanelHeights(m)
	titles := leftPanelTitles()
	parts := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		active := i == m.panel
		c := cBorder
		if active {
			c = cGreen
		}
		innerW := w - 3
		innerH := heights[i] - 2
		if innerH < 1 {
			innerH = 1
		}
		var content string
		switch i {
		case 0:
			content = fit(renderStatePanel(m, innerH), innerW)
		case 1:
			content = renderFileList(m, innerW, innerH)
		case 2:
			content = renderBranchList(m, innerW, innerH)
		case 3:
			content = renderCommitList(m, innerW, innerH)
		case 4:
			content = renderStashList(m, innerW, innerH)
		}
		title := "[" + itoa(i+1) + "] " + titles[i]
		parts = append(parts, boxWithTitle(title, content, "", w, heights[i], c, active))
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// ---------- Right main panel ----------

func colorDiff(d string) string {
	var out []string
	for _, line := range strings.Split(d, "\n") {
		switch {
		case strings.HasPrefix(line, "+"):
			out = append(out, lipgloss.NewStyle().Foreground(cGreen).Render(line))
		case strings.HasPrefix(line, "-"):
			out = append(out, lipgloss.NewStyle().Foreground(cRed).Render(line))
		case strings.HasPrefix(line, "@"):
			out = append(out, lipgloss.NewStyle().Foreground(cCyan).Render(line))
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func renderRightMain(m Model, width, innerH int) (string, string) {
	// Returns (title, content)
	yellow := lipgloss.NewStyle().Foreground(cYellow)
	if m.inConflict() {
		f := m.conflict
		if f.name == "" {
			return "Conflits", "Tout est réglé.\nEnter : continuer   a : abandonner"
		}
		if len(f.hunks) == 0 {
			return "Conflit : " + clean(f.name), "Aucun marqueur (binaire ou suppression).\nCorrigez le fichier, R pour recharger,\npuis Enter pour le valider."
		}
		var lines []string
		start := 0
		for i, h := range f.hunks {
			marker := "  "
			if i == m.hunkIdx {
				marker, start = "> ", len(lines)
			}
			add := func(text string, c color.Color) {
				for _, l := range strings.Split(strings.TrimSuffix(clean(text), "\n"), "\n") {
					lines = append(lines, "  "+lipgloss.NewStyle().Foreground(c).Render(l))
				}
			}
			if h.done {
				lines = append(lines, marker+lipgloss.NewStyle().Foreground(cCyan).Render("✓ réglé"))
				add(h.resolved, cCyan)
			} else {
				lines = append(lines, marker+yellow.Render("<<<<<<< "+clean(h.labelA)+" (1)"))
				add(h.a, cGreen)
				add("=======", cYellow)
				add(h.b, cMagenta)
				add(">>>>>>> "+h.labelB+" (2)", cYellow)
			}
			lines = append(lines, "")
		}
		return "Conflits : " + clean(f.name), scroll(lines[start:], 0, innerH, width)
	}

	titles := []string{"easyGit", "Différences", "Journal de la branche", "Commit", "Contenu mis de côté"}
	title := titles[m.panel]
	var content string
	switch {
	case m.panel == 0:
		content = lipgloss.NewStyle().Foreground(cCyan).Render("Choisissez un panneau avec 1 à 5.\nz : revenir en arrière\nR : actualiser")
	case m.listLen(m.panel) == 0:
		content = yellow.Render([]string{"", "Rien à valider.", "Aucune branche.", "Aucun commit.", "Stash vide."}[m.panel])
	case m.previewFor != m.previewKey():
		content = "…"
	default:
		all := strings.Split(m.preText, "\n")
		content = colorDiff(strings.Join(all[min(m.preScroll, len(all)-1):], "\n"))
	}
	return title, scroll(strings.Split(content, "\n"), 0, innerH, width)
}

func renderGitCommands(m Model, width, innerH int) string {
	// Show last lines
	lines := m.cmdLog
	if len(lines) > innerH {
		lines = lines[len(lines)-max(innerH, 0):]
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = fit(l, width)
	}
	return strings.Join(out, "\n")
}

func renderRightPanels(m Model, w, totalH int) string {
	heights := rightPanelHeights(m)
	mainTitle, mainContent := renderRightMain(m, w-3, heights[0]-2)
	mainActive := m.inConflict()
	mainColor := cBorder
	if mainActive {
		mainColor = cGreen
	}
	mainBox := boxWithTitle(mainTitle, mainContent, "", w, heights[0], mainColor, mainActive)

	cmdContent := renderGitCommands(m, w-3, heights[1]-2)
	cmdBox := boxWithTitle("Commandes Git", cmdContent, "", w, heights[1], cBorder, false)

	return lipgloss.JoinVertical(lipgloss.Left, mainBox, cmdBox)
}

// ---------- Footer ----------

func renderKeys(m Model) string {
	type kv struct{ k, l string }
	var keys []kv
	if m.popup.open {
		if m.popup.input {
			keys = []kv{{"Enter", "valider"}, {"Esc", "annuler"}}
		} else {
			if len(m.popup.options) == 0 {
				keys = append(keys, kv{"Enter", "confirmer"})
			}
			for _, o := range m.popup.options {
				parts := strings.SplitN(o, ":", 2)
				if len(parts) == 2 {
					keys = append(keys, kv{parts[0], parts[1]})
				}
			}
			keys = append(keys, kv{"Esc", "annuler"})
		}
	} else if m.inConflict() {
		keys = []kv{
			{"1", "bloc du haut"}, {"2", "bloc du bas"}, {"3", "les deux"},
			{"e", "écrire"}, {"u", "effacer"}, {"n", "suivant"},
			{"Enter", "terminer"}, {"a", "abandonner"},
		}
	} else {
		switch m.panel {
		case 1:
			keys = []kv{{"espace", "préparer"}, {"a", "tout"}, {"x", "restaurer"}, {"s", "stash"}}
		case 2:
			keys = []kv{{"Enter", "changer"}, {"n", "nouvelle"}, {"m", "fusionner"}, {"d", "supprimer"}}
		case 3:
			keys = []kv{{"v", "annuler ce commit"}, {"r", "rebase"}}
		case 4:
			keys = []kv{{"g", "reprendre"}}
		}
		keys = append(keys, kv{"p", "pull"}, kv{"P", "push"})
		keys = append([]kv{{"?", "aide"}, {"o", "dépôts"}, {"b", "br. distantes"}, {"c", "commit"}}, keys...)
	}

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, lipgloss.NewStyle().Foreground(cBorder).Render(k.k+": ")+k.l)
	}
	line := strings.Join(parts, "  ")
	if m.status != "" {
		c := cGreen
		if m.statusErr {
			c = cRed
		}
		line = lipgloss.NewStyle().Foreground(c).Bold(true).Render(clean(m.status)) + "  " + line
	}
	return fit(line, m.wterm)
}

// ---------- Assembly ----------

func DrawBoxBorder(m Model) string {
	leftW := m.wterm * 45 / 100
	rightW := m.wterm - leftW
	totalH := max(m.hterm-1, 1)

	left := renderLeftPanels(m, leftW, totalH)
	right := renderRightPanels(m, rightW, totalH)

	return lipgloss.JoinHorizontal(lipgloss.Top, left, right) + "\n" + renderKeys(m)
}

// ---------- Popup ----------

func renderPopup(m Model) string {
	var body string
	if m.popup.input {
		body = m.popup.text + "\n\n" + m.popup.value + "_\n\nEnter: valider  Esc: annuler"
	} else {
		var opts []string
		for _, o := range m.popup.options {
			parts := strings.SplitN(o, ":", 2)
			if len(parts) == 2 {
				opts = append(opts, parts[1]+" ["+parts[0]+"]")
			}
		}
		if len(opts) == 0 {
			opts = []string{"Enter: confirmer"}
		}
		body = m.popup.text + "\n\n" + strings.Join(opts, "   ") + "\n\nEsc: annuler"
	}
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cGreen).
		Padding(1, 2).
		Width(min(m.wterm-10, 60))
	box := style.Render(body)
	return lipgloss.Place(m.wterm, m.hterm, lipgloss.Center, lipgloss.Center, box)
}

package pkg

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.editing {
		switch e := msg.(type) {
		case tea.WindowSizeMsg:
			m.editor.SetWidth(max(e.Width-2, 20))
			m.editor.SetHeight(max(e.Height-3, 5))
		case tea.KeyPressMsg:
			switch e.String() {
			case "ctrl+s":
				return m.saveEditor(), nil
			case "esc":
				m.editing = false
				return m, nil
			case "ctrl+c":
				return m, tea.Quit
			}
		}
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			m.wterm, m.hterm = size.Width, size.Height
		}
		return m, cmd
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.wterm, m.hterm = msg.Width, msg.Height
	case snapshot:
		m.busy = false
		m.noRepo = msg.err != nil && msg.root == ""
		if msg.err != nil {
			return m.note(msg.err.Error()), nil
		}
		m.snapshot = msg
		m = m.clampSelection().syncConflict()
		return m, m.preview()
	case doneMsg:
		m.cmdLog = append(m.cmdLog, msg.log...)
		m.status, m.statusErr = "✓ Terminé", msg.failed
		if msg.failed {
			m.status = "✗ Échec : voir Commandes Git"
		}
		if msg.rebased != nil {
			m.rebased = *msg.rebased
		}
		return m, loadSnapshot
	case previewMsg:
		if msg.key == m.previewKey() {
			if msg.key != m.previewFor {
				m.preScroll = 0
			}
			m.previewFor, m.preText = msg.key, msg.text
		}
	case tea.MouseClickMsg:
		return m.handleMouse(msg.Mouse())
	case tea.MouseWheelMsg:
		return m.handleMouse(msg.Mouse())
	case tea.PasteMsg:
		if m.popup.open && m.popup.input {
			m.popup.value += strings.Join(strings.Fields(msg.Content), " ")
		}
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" || (k == "q" && !m.popup.open) {
		return m, tea.Quit
	}
	if m.busy {
		return m, nil
	}
	if m.help {
		m.help = false
		return m, nil
	}
	m.status = ""
	if m.popup.open {
		return m.handlePopupKey(k, msg.Key().Text)
	}
	if next, cmd, ok := m.extraKey(k); ok {
		return next, cmd
	}
	if k == "?" {
		m.help = true
		return m, nil
	}
	if k == "R" {
		return m.reload()
	}
	if m.inConflict() {
		return m.handleConflictKey(k)
	}
	switch k {
	case "j":
		k = "down"
	case "k":
		k = "up"
	case "h":
		k = "left"
	case "l":
		k = "right"
	}
	if next, cmd, ok := m.handleUXKey(k); ok {
		return next, cmd
	}
	return m.handleMainKey(k)
}

func (m Model) reload() (Model, tea.Cmd) {
	m.busy = true
	return m, loadSnapshot
}

func (m Model) git(cmds ...[]string) (Model, tea.Cmd) {
	m.busy = true
	return m, run(m.root, nil, cmds...)
}

func (m Model) ask(action int, target, text string) Model {
	m.popup = popup{open: true, action: action, target: target, text: text}
	return m
}

func (m Model) prompt(action int, value, text string) Model {
	m = m.ask(action, "", text)
	m.popup.input, m.popup.value = true, value
	return m
}

// ---------- Popup ----------

func (m Model) handlePopupKey(k, text string) (tea.Model, tea.Cmd) {
	p := m.popup
	switch {
	case k == "esc":
		m.popup = popup{}
	case k == "enter" && len(p.options) == 0:
		m.popup = popup{}
		return m.apply(p)
	case p.input && k == "backspace":
		if r := []rune(p.value); len(r) > 0 {
			m.popup.value = string(r[:len(r)-1])
		}
	case p.input:
		m.popup.value += text // accents et espaces compris
	default:
		for _, opt := range p.options {
			if strings.HasPrefix(opt, k+":") {
				m.popup = popup{}
				if k == "r" {
					return m.git([]string{"pull", "--rebase"})
				}
				return m.git([]string{"pull", "--no-rebase", "--no-edit"})
			}
		}
	}
	return m, nil
}

func (m Model) apply(p popup) (tea.Model, tea.Cmd) {
	switch p.action {
	case popupCommit:
		if strings.TrimSpace(p.value) != "" {
			if p.target == "all" {
				return m.git([]string{"add", "-A"}, []string{"commit", "-m", p.value})
			}
			return m.git([]string{"commit", "-m", p.value})
		}
	case popupBranchName:
		if p.value != "" {
			return m.git([]string{"switch", "-c", p.value})
		}
	case popupDeleteBranch:
		return m.git([]string{"branch", "-d", p.target})
	case popupRestoreFile:
		for _, f := range m.files {
			if f.name != p.target {
				continue
			}
			if f.x == '?' {
				return m.git([]string{"clean", "-f", "--", f.name})
			}
			c := []string{"restore", "--source=HEAD", "--staged", "--worktree", "--", f.name}
			if f.orig != "" {
				c = append(c, f.orig)
			}
			return m.git(c)
		}
	case popupStash:
		return m.git([]string{"stash", "push", "-u"})
	case popupMerge:
		return m.git([]string{"merge", "--no-edit", p.target})
	case popupRevert:
		return m.git([]string{"revert", "--no-edit", p.target})
	case popupRebase:
		done := true
		m.busy = true
		return m, run(m.root, &done, []string{"rebase", p.target})
	case popupResetSoft:
		return m.git([]string{"reset", "--soft", "HEAD~1"})
	case popupForcePush:
		return m.pushAll(true)
	case popupAbandonConflict:
		m.conflict = conflictFile{}
		return m.git([]string{p.target, "--abort"})
	case popupResolveEdit:
		if m.hunkIdx < len(m.conflict.hunks) {
			h := &m.conflict.hunks[m.hunkIdx]
			h.resolved, h.done = p.value+"\n", true
		}
	case popupKeepFile:
		return m.git([]string{"add", "-A", "--", p.target})
	default:
		return m.applyExtra(p)
	}
	return m, nil
}

// ---------- Conflit ----------

func (m Model) handleConflictKey(k string) (tea.Model, tea.Cmd) {
	f := &m.conflict
	f.hunks = slices.Clone(f.hunks)
	var h *conflictHunk
	if m.hunkIdx < len(f.hunks) {
		h = &f.hunks[m.hunkIdx]
	}
	switch k {
	case "1", "2", "3":
		if h != nil {
			h.resolved = map[string]string{"1": h.a, "2": h.b, "3": h.a + h.b}[k]
			h.done = true
		}
	case "u":
		if h != nil {
			h.resolved, h.done = "", false
		}
	case "n":
		if h != nil {
			m.hunkIdx = (m.hunkIdx + 1) % len(f.hunks)
		}
	case "e":
		if h != nil {
			v := h.a
			if h.done {
				v = h.resolved
			}
			v = strings.TrimRight(v, "\r\n")
			if strings.Contains(v, "\n") {
				v = "" // la saisie ne gère qu'une ligne
			}
			return m.prompt(popupResolveEdit, v, "Écrivez le résultat (une ligne)"), nil
		}
	case "a":
		if m.state != "" {
			return m.ask(popupAbandonConflict, m.state, "Abandonner : "+m.state+" ?"), nil
		}
		return m.note("# rien à abandonner : réglez les fichiers"), nil
	case "enter":
		return m.finishConflict()
	}
	return m, nil
}

func (m Model) finishConflict() (tea.Model, tea.Cmd) {
	f := m.conflict
	if len(m.unmerged) == 0 {
		return m.git([]string{m.state, "--continue"})
	}
	if len(f.hunks) == 0 {
		return m.ask(popupKeepFile, f.name,
			"Pas de marqueurs. Valider "+f.name+" tel qu'il est sur le disque ?"), nil
	}
	for _, h := range f.hunks {
		if !h.done {
			return m.note("# il reste des conflits à régler"), nil
		}
	}
	path := filepath.Join(m.root, f.name)
	now, err := os.ReadFile(path)
	if err != nil {
		return m.note(err.Error()), nil
	}
	if string(now) != f.raw {
		m = m.note("# fichier modifié ailleurs, rechargé")
		return m.reload()
	}
	// WriteFile conserve les permissions d'un fichier existant.
	if err := os.WriteFile(path, []byte(f.resolved()), 0o644); err != nil {
		return m.note(err.Error()), nil
	}
	cmds := [][]string{{"add", "--", f.name}}
	if len(m.unmerged) == 1 && m.state != "" {
		cmds = append(cmds, []string{m.state, "--continue"})
	}
	return m.git(cmds...)
}

// ---------- Touches principales ----------

func (m Model) handleMainKey(k string) (tea.Model, tea.Cmd) {
	old := m.previewKey()
	switch {
	case len(k) == 1 && k >= "1" && k <= "5":
		m.panel = int(k[0] - '1')
	case k == "tab" || k == "right":
		m.panel = (m.panel + 1) % 5
	case k == "left":
		m.panel = (m.panel + 4) % 5
	case k == "up":
		m.selected[m.panel]--
	case k == "down":
		m.selected[m.panel]++
	case k == "p":
		m = m.ask(popupPullStrategy, "", "Pull : quelle stratégie ?")
		m.popup.options = []string{"m:fusionner", "r:rebaser"}
		return m, nil
	case k == "P":
		if m.rebased {
			return m.ask(popupForcePush, "", "Historique réécrit : push --force-with-lease ?"), nil
		}
		if _, err := gitOut(m.root, "rev-parse", "--abbrev-ref", "@{u}"); err != nil {
			return m.git([]string{"push", "-u", "origin", m.cur})
		}
		return m.git([]string{"push"})
	case k == "z":
		if len(m.commits) > 1 {
			m = m.ask(popupResetSoft, "", "Défaire le dernier commit en gardant le travail ?")
		}
		return m, nil
	default:
		return m.handlePanelKey(k)
	}
	m = m.clampSelection()
	if m.previewKey() != old {
		return m, m.preview()
	}
	return m, nil
}

func (m Model) handlePanelKey(k string) (tea.Model, tea.Cmd) {
	i := m.selected[m.panel]
	ok := i < m.listLen(m.panel)
	switch m.panel {
	case 1:
		switch {
		case k == "a":
			return m.git([]string{"add", "-A"})
		case k == "s" && ok:
			return m.ask(popupStash, "", "Mettre tout le travail de côté ?"), nil
		case k == "space" && ok:
			f := m.files[i]
			if f.y != ' ' {
				return m.git([]string{"add", "-A", "--", f.name})
			}
			c := []string{"reset", "-q", "--", f.name}
			if f.orig != "" {
				c = append(c, f.orig)
			}
			return m.git(c)
		case k == "x" && ok:
			n := m.files[i].name
			return m.ask(popupRestoreFile, n, "Jeter définitivement les changements de "+n+" ?"), nil
		}
	case 2:
		switch {
		case k == "n":
			return m.prompt(popupBranchName, "", "Nom de la nouvelle branche"), nil
		case !ok:
		case k == "enter":
			return m.git([]string{"switch", m.branches[i]})
		case k == "m" && m.branches[i] != m.cur:
			b := m.branches[i]
			return m.ask(popupMerge, b, "Fusionner "+b+" dans "+m.cur+" ?"), nil
		}
	case 3:
		switch {
		case k == "v" && ok:
			return m.ask(popupRevert, firstWord(m.commits[i]), "Créer un commit qui annule celui-ci ?"), nil
		case k == "r":
			base := "main"
			if !slices.Contains(m.branches, base) {
				base = "master"
			}
			return m.ask(popupRebase, base, "Rebaser vos commits sur "+base+" ?"), nil
		}
	case 4:
		if k == "g" && ok {
			return m.git([]string{"stash", "pop", "stash@{" + strconv.Itoa(i) + "}"})
		}
	}
	return m, nil
}

func firstWord(s string) string {
	a, _, _ := strings.Cut(s, " ")
	return a
}

func restOf(s string) string {
	_, b, found := strings.Cut(s, " ")
	if !found {
		return s
	}
	return b
}

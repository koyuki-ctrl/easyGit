package pkg

import (
	"os"
	"path"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
)

const (
	popupClone = iota + 100
	popupInit
	popupAddRemote
	popupDelRemote
	popupDelRemoteBranch
	popupForceDelete
)

type remote struct {
	name, url string
	selected  bool
}

func (s *snapshot) loadRemotes() {
	out, _ := gitOut(s.root, "remote")
	for _, n := range lines(out) {
		url, _ := gitOut(s.root, "remote", "get-url", n)
		skip, _ := gitOut(s.root, "config", "--bool", "remote."+n+".easygitskip")
		s.remotes = append(s.remotes, remote{n, strings.TrimSpace(url), strings.TrimSpace(skip) != "true"})
	}
	out, _ = gitOut(s.root, "for-each-ref", "--format=%(refname)", "refs/remotes")
	for _, r := range lines(out) {
		if !strings.HasSuffix(r, "/HEAD") {
			s.rbranches = append(s.rbranches, strings.TrimPrefix(r, "refs/remotes/"))
		}
	}
}

// splitRemote sépare "origin/feature/x" en dépôt et branche.
func (m Model) splitRemote(ref string) (string, string) {
	for _, r := range m.remotes {
		if b, ok := strings.CutPrefix(ref, r.name+"/"); ok {
			return r.name, b
		}
	}
	return "", ""
}

// pushAll envoie vers chaque dépôt coché, même si l'un d'eux échoue.
func (m Model) pushAll(force bool) (tea.Model, tea.Cmd) {
	var names []string
	for _, r := range m.remotes {
		if r.selected {
			names = append(names, r.name)
		}
	}
	if len(names) == 0 {
		return m.note("# aucun dépôt coché : touche o"), nil
	}
	root, cur := m.root, m.cur
	m.busy, m.screen = true, ""
	return m, func() tea.Msg {
		var msg doneMsg
		_, noUpstream := gitOut(root, "rev-parse", "--abbrev-ref", "@{u}")
		for i, n := range names {
			args := []string{"push"}
			if force {
				args = append(args, "--force-with-lease")
			}
			if i == 0 && noUpstream != nil {
				args = append(args, "-u")
			}
			one := run(root, nil, append(args, n, cur))().(doneMsg)
			msg.log = append(msg.log, one.log...)
			msg.failed = msg.failed || one.failed
		}
		if force && !msg.failed {
			done := false
			msg.rebased = &done
		}
		return msg
	}
}

func (m Model) extraKey(k string) (tea.Model, tea.Cmd, bool) {
	if m.noRepo {
		switch k {
		case "c":
			return m.prompt(popupClone, "", "URL du dépôt à cloner"), nil, true
		case "i":
			return m.ask(popupInit, "", "Créer un dépôt Git dans ce dossier ?"), nil, true
		}
		return m, nil, true
	}
	if m.screen != "" {
		next, cmd := m.screenKey(k)
		return next, cmd, true
	}
	if m.inConflict() {
		if k == "e" && m.hunkIdx < len(m.conflict.hunks) {
			next, cmd := m.openEditor()
			return next, cmd, true
		}
		return m, nil, false
	}
	switch k {
	case "o", "b":
		m.screen, m.cursor = k, 0
		return m, nil, true
	case "P":
		if m.rebased {
			return m.ask(popupForcePush, "", "Historique réécrit : forcer l'envoi vers les dépôts cochés ?"), nil, true
		}
		next, cmd := m.pushAll(false)
		return next, cmd, true
	case "D":
		if m.panel == 2 && m.selected[2] < len(m.branches) && m.branches[m.selected[2]] != m.cur {
			b := m.branches[m.selected[2]]
			return m.prompt2(popupForceDelete, b, "Suppression FORCÉE (commits non fusionnés perdus). Retapez : "+b), nil, true
		}
	}
	return m, nil, false
}

func (m Model) prompt2(action int, target, text string) Model {
	m = m.prompt(action, "", text)
	m.popup.target = target
	return m
}

// screenKey : écrans des dépôts distants (o) et des branches distantes (b).
func (m Model) screenKey(k string) (tea.Model, tea.Cmd) {
	n := len(m.remotes)
	if m.screen == "b" {
		n = len(m.rbranches)
	}
	i := max(0, min(m.cursor, n-1))
	switch {
	case k == "esc":
		m.screen = ""
	case k == "up" || k == "k":
		m.cursor = max(0, i-1)
	case k == "down" || k == "j":
		m.cursor = max(0, min(i+1, n-1))
	case k == "f":
		return m.git([]string{"fetch", "--all", "--prune"})
	case m.screen == "o" && k == "a":
		return m.prompt(popupAddRemote, "", "Ajouter un dépôt : nom URL"), nil
	case m.screen == "o" && k == "P":
		if m.rebased {
			return m.ask(popupForcePush, "", "Historique réécrit : forcer l'envoi ?"), nil
		}
		return m.pushAll(false)
	case n == 0:
	case m.screen == "o" && k == "space":
		r := m.remotes[i]
		skip := "false"
		if r.selected {
			skip = "true"
		}
		return m.git([]string{"config", "remote." + r.name + ".easygitskip", skip})
	case m.screen == "o" && k == "x":
		name := m.remotes[i].name
		return m.ask(popupDelRemote, name, "Retirer "+name+" de la liste ? (le serveur n'est pas effacé)"), nil
	case m.screen == "b" && k == "enter":
		m.screen = ""
		return m.git([]string{"switch", "--track", m.rbranches[i]})
	case m.screen == "b" && k == "x":
		ref := m.rbranches[i]
		return m.prompt2(popupDelRemoteBranch, ref, "Supprimer du SERVEUR, pour tout le monde. Retapez : "+ref), nil
	}
	return m, nil
}

func (m Model) applyExtra(p popup) (tea.Model, tea.Cmd) {
	v := strings.TrimSpace(p.value)
	switch p.action {
	case popupInit:
		return m.git([]string{"init"})
	case popupClone:
		if v == "" {
			return m, nil
		}
		s := strings.TrimSuffix(v, "/")
		dir := strings.TrimSuffix(path.Base(s[strings.LastIndex(s, ":")+1:]), ".git")
		m.busy = true
		clone := run("", nil, []string{"clone", "--", v, dir})
		return m, func() tea.Msg {
			msg := clone().(doneMsg)
			if !msg.failed {
				if err := os.Chdir(dir); err != nil {
					msg.log, msg.failed = append(msg.log, err.Error()), true
				}
			}
			return msg
		}
	case popupAddRemote:
		f := strings.Fields(v)
		if len(f) != 2 || strings.HasPrefix(f[0], "-") {
			return m.note("# format attendu : nom URL"), nil
		}
		return m.git([]string{"remote", "add", f[0], f[1]})
	case popupDelRemote:
		return m.git([]string{"remote", "remove", p.target})
	case popupDelRemoteBranch, popupForceDelete:
		if v != p.target {
			return m.note("# nom différent : rien n'a été supprimé"), nil
		}
		if p.action == popupForceDelete {
			return m.git([]string{"branch", "-D", p.target})
		}
		if r, b := m.splitRemote(p.target); r != "" {
			return m.git([]string{"push", r, "--delete", "refs/heads/" + b})
		}
	}
	return m, nil
}

// ---------- Éditeur de conflit ----------

func (m Model) openEditor() (Model, tea.Cmd) {
	h := m.conflict.hunks[m.hunkIdx]
	v := h.a + h.b
	if h.done {
		v = h.resolved
	}
	ed := textarea.New()
	ed.CharLimit, ed.MaxHeight = 0, 0
	ed.SetWidth(max(m.wterm-2, 20))
	ed.SetHeight(max(m.hterm-3, 5))
	ed.SetValue(strings.TrimSuffix(strings.ReplaceAll(v, "\r\n", "\n"), "\n"))
	cmd := ed.Focus()
	m.editor, m.editing = ed, true
	return m, cmd
}

func (m Model) saveEditor() Model {
	m.editing = false
	h := m.conflict.hunks[m.hunkIdx]
	orig := h.a + h.b
	out := strings.Split(m.editor.Value(), "\n")
	// textarea remplace les tabulations par 4 espaces : on les rétablit.
	if strings.HasPrefix(orig, "\t") || strings.Contains(orig, "\n\t") {
		for i, l := range out {
			n := 0
			for strings.HasPrefix(l[n*4:], "    ") {
				n++
			}
			out[i] = strings.Repeat("\t", n) + l[n*4:]
		}
	}
	eol := "\n"
	if strings.Contains(orig, "\r\n") {
		eol = "\r\n"
	}
	res := strings.Join(out, eol)
	if res != "" {
		res += eol
	}
	m.conflict.hunks = slices.Clone(m.conflict.hunks)
	m.conflict.hunks[m.hunkIdx].resolved, m.conflict.hunks[m.hunkIdx].done = res, true
	return m
}

// ---------- Vues ----------

func renderExtra(m Model) string {
	if m.noRepo {
		return "Aucun dépôt Git ici.\n\nc : cloner un dépôt\ni : initialiser ce dossier\nq : quitter\n\n" + m.status
	}
	title := "Dépôts distants\nespace: cocher  a: ajouter  x: retirer  P: envoyer  f: actualiser  Esc: retour"
	var items []string
	if m.screen == "b" {
		title = "Branches distantes\nEnter: récupérer  x: supprimer  f: actualiser  Esc: retour"
		items = slices.Clone(m.rbranches)
	} else {
		for _, r := range m.remotes {
			box := "[ ] "
			if r.selected {
				box = "[x] "
			}
			items = append(items, box+r.name+"  "+r.url)
		}
	}
	for i := range items {
		mark := "  "
		if i == m.cursor {
			mark = "> "
		}
		items[i] = mark + items[i]
	}
	return fit(m.status, m.wterm) + "\n" + title + "\n\n" + scroll(items, m.cursor, m.hterm-5, m.wterm)
}

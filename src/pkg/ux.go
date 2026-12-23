package pkg

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// handleUXKey traite les raccourcis disponibles depuis tous les panneaux.
func (m Model) handleUXKey(k string) (tea.Model, tea.Cmd, bool) {
	switch k {
	case "c":
		if len(m.files) == 0 {
			return m.note("# aucun changement à enregistrer"), nil, true
		}
		m = m.prompt(popupCommit, "", "Message du commit (fichiers préparés)")
		staged := false
		for _, f := range m.files {
			staged = staged || f.staged
		}
		if !staged {
			m.popup.target, m.popup.text = "all", "Message du commit (TOUS les changements)"
		}
		return m, nil, true
	case "d":
		if m.panel == 2 && m.selected[2] < len(m.branches) {
			b := m.branches[m.selected[2]]
			if b == m.cur {
				return m.note("# impossible de supprimer la branche actuelle"), nil, true
			}
			return m.ask(popupDeleteBranch, b, "Supprimer la branche "+b+" ?"), nil, true
		}
	case "pgdown", "J":
		return m.scrollPreview(10), nil, true
	case "pgup", "K":
		return m.scrollPreview(-10), nil, true
	}
	return m, nil, false
}

func (m Model) scrollPreview(d int) Model {
	m.preScroll = max(0, min(m.preScroll+d, strings.Count(m.preText, "\n")))
	return m
}

// handleMouse : clic pour choisir, molette pour parcourir.
func (m Model) handleMouse(e tea.Mouse) (tea.Model, tea.Cmd) {
	if m.busy || m.popup.open || m.help || m.noRepo || m.screen != "" || m.inConflict() || m.wterm < 80 || m.hterm < 24 {
		return m, nil
	}
	delta := 0
	switch e.Button {
	case tea.MouseWheelUp:
		delta = -1
	case tea.MouseWheelDown:
		delta = 1
	case tea.MouseLeft:
	default:
		return m, nil
	}
	if e.X >= m.wterm*45/100 {
		return m.scrollPreview(delta * 3), nil
	}
	old := m.previewKey()
	top := 0
	for p, h := range leftPanelHeights(m) {
		if e.Y >= top && e.Y < top+h {
			if delta != 0 {
				m.panel = p
				m.selected[p] += delta
			} else {
				row := e.Y - top - 1
				i := max(0, m.selected[p]-(h-2)+1) + row
				m.panel = p
				if row >= 0 && row < h-2 && i < m.listLen(p) {
					m.selected[p] = i
				}
			}
			break
		}
		top += h
	}
	m = m.clampSelection()
	if m.previewKey() != old {
		return m, m.preview()
	}
	return m, nil
}

func renderHelp(m Model) string {
	body := strings.Join([]string{
		"AIDE (une touche pour fermer)",
		"",
		"Naviguer     ↑↓ ou j/k, ←→, 1-5, souris",
		"Lire         PgUp/PgDn, K/J ou molette à droite",
		"Enregistrer  espace : choisir un fichier, c : commit",
		"Partager     p : recevoir (pull), P : envoyer (push)",
		"Fichiers     a : tout préparer, x : jeter, s : mettre de côté",
		"Branches     Enter : y aller, n : créer, m : fusionner,",
		"             d : supprimer, D : forcer",
		"Distant      o : dépôts, b : branches distantes",
		"Historique   v : annuler un commit, r : rebaser,",
		"             z : défaire le dernier commit",
		"Stash        g : reprendre",
		"Général      R : actualiser, q : quitter",
	}, "\n")
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cGreen).Padding(0, 2).Render(body)
	return lipgloss.Place(m.wterm, m.hterm, lipgloss.Center, lipgloss.Center, box)
}

package pkg

import tea "charm.land/bubbletea/v2"

func (m Model) View() tea.View {
	var content string
	if warning, tooSmall := terminalSizeChecker(m); tooSmall {
		content = warning
	} else if m.help {
		content = renderHelp(m)
	} else if m.popup.open {
		content = renderPopup(m)
	} else {
		content = DrawBoxBorder(m)
	}

	s := tea.NewView(content)
	s.AltScreen = true
	s.MouseMode = tea.MouseModeCellMotion
	return s
}

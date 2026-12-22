package pkg

import (
	"fmt"

	"charm.land/lipgloss/v2"
)

func terminalSizeChecker(m Model) (string, bool) {
	if m.wterm < 80 || m.hterm < 24 {
		warning := lipgloss.NewStyle().
			Bold(true).
			Align(lipgloss.Center).
			Render(fmt.Sprintf(
				"Your Terminal is small — 80 x 24 is required\n"+
					"Your current Terminal: %d x %d",
				m.wterm, m.hterm,
			))
		return lipgloss.Place(m.wterm, m.hterm, lipgloss.Center, lipgloss.Center, warning), true
	}
	return "", false
}

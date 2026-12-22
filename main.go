package main

import (
	"fmt"
	"os"

	"koyuki-ctrl/easyGit/src/pkg"

	tea "charm.land/bubbletea/v2"
)

func main() {
	p := tea.NewProgram(pkg.New())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Alas, there's been an error: %v", err)
		os.Exit(1)
	}
}

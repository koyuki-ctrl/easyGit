package pkg

import "charm.land/bubbles/v2/textarea"

type fileItem struct {
	name, orig string
	x, y       byte // codes de git status
	staged     bool
}

const (
	popupNone = iota
	popupCommit
	popupBranchName
	popupRestoreFile
	popupStash
	popupMerge
	popupRevert
	popupRebase
	popupResetSoft
	popupPullStrategy
	popupAbandonConflict
	popupResolveEdit
	popupForcePush
	popupKeepFile
	popupDeleteBranch
)

type popup struct {
	open    bool
	text    string
	input   bool
	value   string
	action  int
	target  string   // fichier, branche ou commit visé
	options []string // "k:label" ; vide = confirmation par Enter
}

type Model struct {
	hterm, wterm int

	panel    int
	selected [5]int

	snapshot // état réel du dépôt
	busy     bool
	rebased  bool // un rebase a réécrit l'historique

	cmdLog              []string
	previewFor, preText string

	conflict conflictFile
	hunkIdx  int

	popup popup

	help      bool
	noRepo    bool
	screen    string
	cursor    int
	editing   bool
	editor    textarea.Model
	preScroll int
	status    string
	statusErr bool
}

func New() Model {
	return Model{busy: true}
}

func (m Model) inConflict() bool {
	return m.state != "" || len(m.unmerged) > 0
}

func (m Model) note(s string) Model {
	m.cmdLog = append(m.cmdLog, s)
	m.status, m.statusErr = s, true
	return m
}

func (m Model) listLen(panel int) int {
	switch panel {
	case 1:
		return len(m.files)
	case 2:
		return len(m.branches)
	case 3:
		return len(m.commits)
	case 4:
		return len(m.stash)
	}
	return 0
}

func (m Model) clampSelection() Model {
	for p := 0; p < 5; p++ {
		m.selected[p] = max(0, min(m.selected[p], m.listLen(p)-1))
	}
	return m
}

func (m Model) previewKey() string {
	i := m.selected[m.panel]
	if i >= m.listLen(m.panel) {
		return ""
	}
	var item string
	switch m.panel {
	case 1:
		item = m.files[i].name
	case 2:
		item = m.branches[i]
	case 3:
		item = m.commits[i]
	case 4:
		item = m.stash[i]
	}
	return itoa(m.panel) + ":" + itoa(i) + ":" + item
}

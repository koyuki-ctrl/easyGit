package pkg

import (
	"os"
	"path/filepath"
	"strings"
)

type conflictHunk struct {
	before         string // texte précédant le conflit
	a, b           string
	labelA, labelB string
	resolved       string
	done           bool
}

type conflictFile struct {
	name, raw, tail string
	hunks           []conflictHunk
}

func parseConflict(name, raw string) conflictFile {
	f := conflictFile{name: name, raw: raw}
	var text strings.Builder
	var h conflictHunk
	part := 0 // 0 hors conflit, 1 A, 2 base (diff3), 3 B
	for _, l := range strings.SplitAfter(raw, "\n") {
		t := strings.TrimRight(l, "\r\n")
		switch {
		case part == 0 && strings.HasPrefix(t, "<<<<<<< "):
			h = conflictHunk{before: text.String(), labelA: t[8:]}
			text.Reset()
			part = 1
		case part == 1 && strings.HasPrefix(t, "||||||| "):
			part = 2
		case (part == 1 || part == 2) && t == "=======":
			part = 3
		case part == 3 && strings.HasPrefix(t, ">>>>>>> "):
			h.labelB = t[8:]
			f.hunks = append(f.hunks, h)
			part = 0
		case part == 0:
			text.WriteString(l)
		case part == 1:
			h.a += l
		case part == 3:
			h.b += l
		}
	}
	f.tail = text.String()
	return f
}

func (f conflictFile) resolved() string {
	var out strings.Builder
	for _, h := range f.hunks {
		out.WriteString(h.before + h.resolved)
	}
	out.WriteString(f.tail)
	return out.String()
}

// syncConflict charge le premier fichier en conflit, sans perdre les choix en cours.
func (m Model) syncConflict() Model {
	if len(m.unmerged) == 0 {
		m.conflict, m.hunkIdx = conflictFile{}, 0
		return m
	}
	name := m.unmerged[0]
	path := filepath.Join(m.root, name)
	var raw []byte
	// Les liens symboliques ne sont jamais suivis.
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		raw, _ = os.ReadFile(path)
	}
	if m.conflict.name != name || m.conflict.raw != string(raw) {
		m.conflict, m.hunkIdx = parseConflict(name, string(raw)), 0
	}
	return m
}

package pkg

// Lecture du dépôt avec go-git ; opérations avec la CLI git
// (go-git ne sait ni fusionner à trois voies, ni rebaser, ni gérer le stash).

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

type snapshot struct {
	root, cur, state string // state : "", "merge", "rebase", "revert"
	files            []fileItem
	remotes          []remote
	rbranches        []string
	branches         []string
	commits, stash   []string
	unmerged         []string
	ahead, behind    int
	err              error
}

type doneMsg struct {
	log     []string
	rebased *bool // nil : inchangé
	failed  bool
}

type previewMsg struct{ key, text string }

func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true",
		"GIT_LITERAL_PATHSPECS=1", "LC_ALL=C.UTF-8")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String() + "\n" + out.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), errors.New(clean(msg))
	}
	return out.String(), nil
}

// clean retire les séquences d'échappement et les tabulations qui cassent l'affichage.
func clean(s string) string {
	s = strings.ReplaceAll(ansi.Strip(s), "\t", "    ")
	return strings.ReplaceAll(s, "\r", "")
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func loadSnapshot() tea.Msg {
	var s snapshot
	root, err := gitOut(".", "rev-parse", "--show-toplevel")
	if err != nil {
		s.err = err
		return s
	}
	s.root = strings.TrimRight(root, "\r\n")

	repo, err := git.PlainOpenWithOptions(s.root, &git.PlainOpenOptions{EnableDotGitCommonDir: true})
	if err != nil {
		s.err = fmt.Errorf("go-git : %w", err)
		return s
	}
	if ref, err := repo.Reference(plumbing.HEAD, false); err == nil {
		if ref.Type() == plumbing.SymbolicReference {
			s.cur = ref.Target().Short()
		} else {
			s.cur = ref.Hash().String()[:7] // HEAD détachée
		}
	}
	if it, err := repo.Branches(); err == nil {
		_ = it.ForEach(func(r *plumbing.Reference) error {
			s.branches = append(s.branches, r.Name().Short())
			return nil
		})
	}
	// Échoue seulement quand il n'y a encore aucun commit.
	if it, err := repo.Log(&git.LogOptions{Order: git.LogOrderCommitterTime}); err == nil {
		_ = it.ForEach(func(c *object.Commit) error {
			title, _, _ := strings.Cut(c.Message, "\n")
			s.commits = append(s.commits, c.Hash.String()[:7]+" "+clean(title))
			if len(s.commits) >= 100 {
				return storer.ErrStop
			}
			return nil
		})
	}

	st, err := gitOut(s.root, "status", "--porcelain", "-z", "-uall")
	if err != nil {
		s.err = err
		return s
	}
	entries := strings.Split(st, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		f := fileItem{x: e[0], y: e[1], name: e[3:]}
		if f.x == 'R' || f.x == 'C' {
			i++
			f.orig = entries[i]
		}
		f.staged = f.x != ' ' && f.x != '?'
		s.files = append(s.files, f)
	}

	out, _ := gitOut(s.root, "diff", "--name-only", "--diff-filter=U", "-z")
	for _, n := range strings.Split(out, "\x00") {
		if n != "" {
			s.unmerged = append(s.unmerged, n)
		}
	}
	out, _ = gitOut(s.root, "stash", "list", "--format=%gs")
	s.stash = lines(clean(out))

	if out, err := gitOut(s.root, "rev-list", "--left-right", "--count", "@{u}...HEAD"); err == nil {
		if p := strings.Fields(out); len(p) == 2 {
			s.behind, _ = strconv.Atoi(p[0])
			s.ahead, _ = strconv.Atoi(p[1])
		}
	}

	for _, c := range [][2]string{{"rebase-merge", "rebase"}, {"rebase-apply", "rebase"},
		{"MERGE_HEAD", "merge"}, {"REVERT_HEAD", "revert"}} {
		p, _ := gitOut(s.root, "rev-parse", "--git-path", c[0])
		p = strings.TrimRight(p, "\r\n")
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.root, p)
		}
		if _, err := os.Stat(p); err == nil {
			s.state = c[1]
			break
		}
	}
	s.loadRemotes()
	return s
}

// run exécute les commandes à la suite et s'arrête à la première erreur.
func run(root string, rebased *bool, cmds ...[]string) tea.Cmd {
	return func() tea.Msg {
		var msg doneMsg
		for _, c := range cmds {
			msg.log = append(msg.log, "$ git "+strings.Join(c, " "))
			if _, err := gitOut(root, c...); err != nil {
				msg.failed = true
				l := lines(err.Error())
				msg.log = append(msg.log, l[:min(len(l), 4)]...)
				return msg
			}
		}
		msg.rebased = rebased
		return msg
	}
}

// preview charge en arrière-plan le panneau de droite pour la sélection.
func (m Model) preview() tea.Cmd {
	key, i, root := m.previewKey(), m.selected[m.panel], m.root
	if key == "" {
		return nil
	}
	var args []string
	var file fileItem
	switch m.panel {
	case 1:
		file = m.files[i]
		args = []string{"diff", "HEAD", "--", file.name}
		if len(m.commits) == 0 {
			args = []string{"diff", "--cached", "--", file.name}
		}
		if file.orig != "" {
			args = append(args, file.orig)
		}
	case 2:
		args = []string{"log", "--oneline", "--graph", "-40", m.branches[i], "--"}
	case 3:
		args = []string{"show", "--stat", "-p", firstWord(m.commits[i])}
	case 4:
		args = []string{"stash", "show", "-p", "-u", "stash@{" + strconv.Itoa(i) + "}"}
	}
	return func() tea.Msg {
		if file.x == '?' {
			return previewMsg{key, newFilePreview(filepath.Join(root, file.name))}
		}
		out, err := gitOut(root, args...)
		if err != nil {
			out = err.Error()
		}
		return previewMsg{key, clean(out[:min(len(out), 20000)])}
	}
}

func newFilePreview(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "(aperçu indisponible)"
	}
	f, err := os.Open(path)
	if err != nil {
		return err.Error()
	}
	defer f.Close()
	buf := make([]byte, 20000)
	n, _ := f.Read(buf)
	if bytes.IndexByte(buf[:n], 0) >= 0 {
		return "(fichier binaire)"
	}
	return "+" + strings.ReplaceAll(clean(strings.TrimRight(string(buf[:n]), "\n")), "\n", "\n+")
}

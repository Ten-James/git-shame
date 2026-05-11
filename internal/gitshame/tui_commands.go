package gitshame

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func runTUI(opts options, aliases map[string]string) error {
	spin := spinner.New()
	spin.Spinner = spinner.Dot
	spin.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("62"))

	input := textinput.New()
	input.Placeholder = "glob or path prefix, e.g. vendor, *.lock, **/generated/*"
	input.Prompt = "exclude> "
	input.CharLimit = 256
	input.Width = 70

	model := tuiState{
		opts:           opts,
		aliases:        aliases,
		spinner:        spin,
		filterInput:    input,
		progress:       make(chan loadProgress, 64),
		loading:        true,
		startedAt:      time.Now(),
		selectedUsers:  map[string]struct{}{},
		sessionJoins:   map[string]string{},
		expandedPaths:  map[string]struct{}{},
		sessionCommits: map[string]struct{}{},
	}
	_, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}

func (m tuiState) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		loadCommitCount(m.opts),
		pollProgress(m.progress),
		tickElapsed(),
		loadGitLog(m.opts, m.aliases, m.progress),
	)
}

func loadCommitCount(opts options) tea.Cmd {
	return func() tea.Msg {
		repo, err := filepath.Abs(opts.repo)
		if err != nil {
			return countMsg{err: err}
		}
		args := append([]string{"-C", repo}, gitCountArgs(opts)...)
		out, err := exec.Command("git", args...).Output()
		if err != nil {
			return countMsg{err: err}
		}
		total, err := strconv.Atoi(strings.TrimSpace(string(out)))
		return countMsg{total: total, err: err}
	}
}

func pollProgress(progress <-chan loadProgress) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg {
		var latest loadProgress
		ok := false
		for {
			select {
			case latest = <-progress:
				ok = true
			default:
				if ok {
					return progressMsg(latest)
				}
				return progressMsg{}
			}
		}
	})
}

func tickElapsed() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return elapsedMsg(t)
	})
}

func loadGitLog(opts options, aliases map[string]string, progress chan<- loadProgress) tea.Cmd {
	return func() tea.Msg {
		files, err := readGitLogStreaming(opts, aliases, progress)
		return loadedMsg{files: files, err: err}
	}
}

func readGitLogStreaming(opts options, aliases map[string]string, progress chan<- loadProgress) ([]commitFile, error) {
	repo, err := filepath.Abs(opts.repo)
	if err != nil {
		return nil, err
	}
	args := append([]string{"-C", repo}, gitLogArgs(opts)...)
	cmd := exec.Command("git", args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	files, parseErr := parseGitLogReader(out, opts.includes, opts.excludes, aliases, progress)
	waitErr := cmd.Wait()
	if parseErr != nil {
		return nil, parseErr
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, errors.New(msg)
		}
		return nil, waitErr
	}
	return files, nil
}

func (m tuiState) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loadedMsg:
		m.loading = false
		m.err = msg.err
		m.files = msg.files
		m.report = buildReport(m.reportFiles(), m.opts.bucket)
		m.clampCursor()
		return m, nil
	case countMsg:
		if msg.err == nil {
			m.totalCommits = msg.total
		}
		return m, nil
	case progressMsg:
		if msg.commits > 0 || msg.files > 0 {
			m.processed = msg.commits
			m.seenFiles = msg.files
		}
		if m.loading {
			return m, pollProgress(m.progress)
		}
		return m, nil
	case elapsedMsg:
		m.elapsed = time.Since(m.startedAt).Round(time.Second)
		if m.loading {
			return m, tickElapsed()
		}
		return m, nil
	case previewDueMsg:
		if m.filtering && msg.seq == m.filterSeq && msg.pattern == strings.TrimSpace(m.filterInput.Value()) {
			m.filterPattern = msg.pattern
			m.filterPreview = m.previewExclude(msg.pattern)
		}
		return m, nil
	case copyMsg:
		if msg.err != nil {
			m.status = "copy failed: " + msg.err.Error()
		} else {
			m.status = "copied: " + msg.text
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.filterInput.Width = max(20, m.width-14)
		m.clampCursor()
		return m, nil
	case tea.KeyMsg:
		if m.filtering {
			return m.updateFilterInput(msg)
		}
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "/", "f":
			if m.view != viewPaths {
				m.status = "glob filtering is available on the paths tab"
				return m, nil
			}
			m.filtering = true
			m.filterInput.Focus()
			m.filterInput.SetValue("")
			m.filterSeq++
			m.filterPattern = ""
			m.filterPreview = filterPreview{}
			m.status = "type a glob or prefix; enter applies it as --exclude"
			return m, textinput.Blink
		case "c":
			cli := m.cliCommand()
			m.status = "copying CLI..."
			return m, copyToClipboard(cli)
		case " ":
			authors := m.currentAuthors()
			if m.view != viewAuthors || len(authors) == 0 || m.cursor >= len(authors) {
				return m, nil
			}
			name := authors[m.cursor].Name
			if _, ok := m.selectedUsers[name]; ok {
				delete(m.selectedUsers, name)
			} else {
				m.selectedUsers[name] = struct{}{}
			}
			return m, nil
		case "enter":
			if m.view == viewAuthors {
				authors := m.currentAuthors()
				if len(authors) > 0 && m.cursor < len(authors) {
					m.activeAuthor = authors[m.cursor].Name
					m.view = viewAuthorFiles
					m.cursor = 0
					m.offset = 0
					m.status = "showing files for " + m.activeAuthor
				}
			} else if m.view == viewPaths {
				if m.pathSortMode != pathSortChanges {
					nodes := m.pathTreeNodes()
					if len(nodes) > 0 && m.cursor < len(nodes) && nodes[m.cursor].IsDir {
						m.togglePath(nodes[m.cursor].Path)
					}
				}
			} else if m.view == viewCommits {
				commits := m.currentCommits()
				if len(commits) > 0 && m.cursor < len(commits) {
					m.activeCommit = commits[m.cursor].SHA
					m.view = viewCommitFiles
					m.cursor = 0
					m.offset = 0
					m.status = "showing files for commit " + shortSHA(m.activeCommit)
				}
			}
			return m, nil
		case "J":
			if m.view == viewAuthors {
				m.joinSelectedAuthors()
			}
			return m, nil
		case "s":
			if m.view == viewAuthors {
				if m.authorScaleAge {
					m.authorSortMode = (m.authorSortMode + 1) % 3
				} else if m.authorSortMode == authorSortName {
					m.authorSortMode = authorSortScore
				} else {
					m.authorSortMode = authorSortName
				}
				m.cursor = 0
				m.offset = 0
				m.status = "authors sorted by " + m.authorSortLabel()
			} else if m.view == viewPaths {
				m.pathSortMode = (m.pathSortMode + 1) % 3
				m.cursor = 0
				m.offset = 0
				m.status = "paths sorted by " + pathSortModeName(m.pathSortMode)
			} else if m.view == viewCommits {
				m.commitSortSize = !m.commitSortSize
				m.cursor = 0
				m.offset = 0
				if m.commitSortSize {
					m.status = "commits sorted by size"
				} else {
					m.status = "commits sorted by history"
				}
			}
			return m, nil
		case "S":
			if m.view == viewAuthors {
				m.authorScaleAge = !m.authorScaleAge
				if !m.authorScaleAge && m.authorSortMode == authorSortTenure {
					m.authorSortMode = authorSortScore
				}
				m.cursor = 0
				m.offset = 0
				if m.authorScaleAge {
					m.status = "authors scaled by active time"
				} else {
					m.status = "authors scaled by total changes"
				}
			}
			return m, nil
		case "b", "backspace":
			if m.view == viewAuthorFiles {
				m.view = viewAuthors
				m.cursor = 0
				m.offset = 0
				m.status = "back to authors"
			} else if m.view == viewCommitFiles {
				m.view = viewCommits
				m.cursor = 0
				m.offset = 0
				m.status = "back to commits"
			}
			return m, nil
		case "tab", "right", "l":
			if m.view == viewAuthorFiles || m.view == viewCommitFiles {
				m.view = parentView(m.view)
			} else {
				m.view = (m.view + 1) % viewCount
			}
			m.cursor = 0
			m.offset = 0
		case "shift+tab", "left", "h":
			if m.view == viewAuthorFiles || m.view == viewCommitFiles {
				m.view = parentView(m.view)
			} else {
				m.view = (m.view + viewCount - 1) % viewCount
			}
			m.cursor = 0
			m.offset = 0
		case "down", "j":
			m.cursor++
			m.clampCursor()
		case "up", "k":
			m.cursor--
			m.clampCursor()
		case "pgdown":
			m.cursor += m.visibleRows()
			m.clampCursor()
		case "pgup":
			m.cursor -= m.visibleRows()
			m.clampCursor()
		case "home":
			m.cursor = 0
			m.offset = 0
		case "end":
			m.cursor = m.currentSize() - 1
			m.clampCursor()
		case "x":
			switch m.view {
			case viewPaths:
				selected, ok := m.selectedPathEntry()
				if !ok {
					return m, nil
				}
				m.sessionExclude = append(m.sessionExclude, selected.Path)
				m.report = buildReport(m.reportFiles(), m.opts.bucket)
				m.clampCursor()
				if selected.IsDir {
					m.status = "excluded folder " + selected.Path
				} else {
					m.status = "excluded file " + selected.Path
				}
			case viewCommits:
				commits := m.currentCommits()
				if len(commits) == 0 || m.cursor >= len(commits) {
					return m, nil
				}
				sha := commits[m.cursor].SHA
				if m.sessionCommits == nil {
					m.sessionCommits = map[string]struct{}{}
				}
				m.sessionCommits[sha] = struct{}{}
				m.report = buildReport(m.reportFiles(), m.opts.bucket)
				m.clampCursor()
				m.status = "excluded commit " + shortSHA(sha)
			}
		}
		return m, nil
	default:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
}

func (m tuiState) updateFilterInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.filtering = false
		m.filterInput.Blur()
		m.filterPattern = ""
		m.filterPreview = filterPreview{}
		m.status = "filter cancelled"
		return m, nil
	case "enter":
		pattern := strings.TrimSpace(m.filterInput.Value())
		if pattern != "" {
			m.sessionExclude = append(m.sessionExclude, pattern)
			m.report = buildReport(m.reportFiles(), m.opts.bucket)
			m.status = "excluded " + pattern
		}
		m.filtering = false
		m.filterInput.Blur()
		m.filterPattern = ""
		m.filterPreview = filterPreview{}
		m.clampCursor()
		return m, nil
	}
	var cmd tea.Cmd
	before := m.filterInput.Value()
	m.filterInput, cmd = m.filterInput.Update(msg)
	after := m.filterInput.Value()
	if after != before {
		m.filterSeq++
		return m, tea.Batch(cmd, debouncePreview(m.filterSeq, strings.TrimSpace(after)))
	}
	return m, cmd
}

func debouncePreview(seq int, pattern string) tea.Cmd {
	return tea.Tick(180*time.Millisecond, func(time.Time) tea.Msg {
		return previewDueMsg{seq: seq, pattern: pattern}
	})
}

package gitshame

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func (m tuiState) View() string {
	if m.width == 0 {
		m.width = 100
	}
	if m.height == 0 {
		m.height = 30
	}
	if m.loading {
		detail := m.loadingDetail()
		return lipgloss.Place(
			m.width,
			m.height,
			lipgloss.Center,
			lipgloss.Center,
			fmt.Sprintf("%s Reading git history...\n%s", m.spinner.View(), mutedStyle.Render(detail)),
		)
	}
	if m.err != nil {
		return errorStyle.Render("git-shame: "+m.err.Error()) + "\n\n" + mutedStyle.Render("q quits")
	}
	if len(m.report.Files) == 0 {
		return titleStyle.Render("Git Shame") + "\n\n" + mutedStyle.Render("No matching git changes found. q quits")
	}

	var b strings.Builder
	b.WriteString(m.header())
	b.WriteString("\n\n")
	if m.filtering {
		b.WriteString(m.filterBar())
		b.WriteString("\n\n")
	}
	switch m.view {
	case viewTimeline:
		b.WriteString(m.timelineView())
	case viewPaths:
		b.WriteString(m.pathsView())
	case viewCommits:
		b.WriteString(m.commitsView())
	case viewAuthorFiles:
		b.WriteString(m.authorFilesView())
	case viewCommitFiles:
		b.WriteString(m.commitFilesView())
	default:
		b.WriteString(m.authorsView())
	}
	b.WriteString("\n")
	b.WriteString(m.footer())
	return b.String()
}

func (m tuiState) loadingDetail() string {
	parts := []string{"elapsed " + formatDuration(m.elapsed)}
	if m.totalCommits > 0 {
		parts = append(parts, fmt.Sprintf("commits %d/%d", m.processed, m.totalCommits))
		if m.processed > 0 && m.elapsed > 0 {
			rate := float64(m.processed) / m.elapsed.Seconds()
			remaining := float64(max(0, m.totalCommits-m.processed)) / rate
			parts = append(parts, "eta "+formatDuration(time.Duration(remaining)*time.Second))
		} else {
			parts = append(parts, "eta calculating")
		}
	} else {
		parts = append(parts, fmt.Sprintf("commits %d", m.processed), "eta calculating")
	}
	if m.seenFiles > 0 {
		parts = append(parts, fmt.Sprintf("file changes %d", m.seenFiles))
	}
	return strings.Join(parts, "  ")
}

func (m tuiState) header() string {
	summary := fmt.Sprintf("files:%d commits:%d changes:%d", m.report.Total.Files, len(m.report.Total.Commits), m.report.Total.Changes())
	if len(m.sessionExclude) > 0 {
		summary += fmt.Sprintf(" hidden-paths:%d", len(m.sessionExclude))
	}
	if len(m.opts.excludeCommits)+len(m.sessionCommits) > 0 {
		summary += fmt.Sprintf(" hidden-commits:%d", len(m.opts.excludeCommits)+len(m.sessionCommits))
	}
	if len(m.sessionJoins) > 0 {
		summary += fmt.Sprintf(" joined-users:%d", len(m.sessionJoins))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, titleStyle.Render("Git Shame"), "  ", mutedStyle.Render(summary)) + "\n" + m.tabs()
}

func (m tuiState) tabs() string {
	names := []string{"authors", "timeline", "paths", "commits"}
	parts := make([]string, 0, len(names))
	for i, name := range names {
		if i == m.view {
			parts = append(parts, activeTabStyle.Render(name))
		} else {
			parts = append(parts, tabStyle.Render(name))
		}
	}
	if m.view == viewAuthorFiles {
		parts = append(parts, activeTabStyle.Render(truncate(m.activeAuthor+" files", 28)))
	}
	if m.view == viewCommitFiles {
		parts = append(parts, activeTabStyle.Render(shortSHA(m.activeCommit)+" files"))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m tuiState) authorsView() string {
	authors := m.currentAuthors()
	maxScore := 0.0
	for _, a := range authors {
		if score := m.authorScore(a); score > maxScore {
			maxScore = score
		}
	}
	rows := m.visibleRows()
	start, end := m.window(len(authors), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		a := authors[i]
		nameWidth := m.authorNameWidth()
		mark := " "
		if _, ok := m.selectedUsers[a.Name]; ok {
			mark = "*"
		}
		var line string
		if m.authorScaleAge {
			score := m.authorScore(a)
			line = fmt.Sprintf("%s %3d  %-*s %9d  %-10s %-10s %s",
				mark,
				i+1,
				nameWidth,
				truncate(a.Name, nameWidth),
				a.Changes(),
				dateLabel(a.First),
				dateLabel(a.Last),
				visualBarFloat(score, maxScore, m.width-nameWidth-54),
			)
		} else {
			line = fmt.Sprintf("%s %3d  %-*s %9d  %s %-8d %s %-8d %s",
				mark,
				i+1,
				nameWidth,
				truncate(a.Name, nameWidth),
				a.Changes(),
				addStyle.Render("+"),
				a.Adds,
				deleteStyle.Render("-"),
				a.Deletes,
				visualBarFloat(float64(a.Changes()), maxScore, m.width-nameWidth-43),
			)
		}
		b.WriteString(m.renderRow(i, line))
	}
	return b.String()
}

func (m tuiState) timelineView() string {
	max := 0
	for _, t := range m.report.Timeline {
		if t.Changes > max {
			max = t.Changes
		}
	}
	rows := m.visibleRows()
	start, end := m.window(len(m.report.Timeline), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		t := m.report.Timeline[i]
		line := fmt.Sprintf("%-12s %9d  commits:%-5d %s",
			t.Label,
			t.Changes,
			len(t.Commits),
			visualBar(t.Changes, max, m.barWidth(36)),
		)
		b.WriteString(m.renderRow(i, line))
	}
	return b.String()
}

func (m tuiState) pathsView() string {
	nodes := m.pathEntries()
	maxChanges := 0
	for _, n := range nodes {
		if n.Changes() > maxChanges {
			maxChanges = n.Changes()
		}
	}
	rows := m.visibleRows()
	start, end := m.window(len(nodes), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		n := nodes[i]
		pathWidth := m.pathNameWidth()
		label := n.Label()
		line := fmt.Sprintf("%3d  %-*s %9d  %s %-8d %s %-8d %s",
			i+1,
			pathWidth,
			truncate(label, pathWidth),
			n.Changes(),
			addStyle.Render("+"),
			n.Adds,
			deleteStyle.Render("-"),
			n.Deletes,
			visualBar(n.Changes(), maxChanges, m.width-pathWidth-41),
		)
		b.WriteString(m.renderRow(i, line))
	}
	if len(nodes) > 0 && m.cursor < len(nodes) {
		node := nodes[m.cursor]
		b.WriteString("\n")
		action := "file"
		if node.IsDir {
			action = "folder"
		}
		prefix := ""
		if m.pathSortMode != pathSortChanges {
			prefix = "enter opens/closes folders    "
		}
		b.WriteString(mutedStyle.Render(truncate(prefix+"x excludes selected "+action+"    CLI filter: --exclude "+strconv.Quote(node.Path), max(1, m.width))))
	}
	return b.String()
}

func (m tuiState) commitsView() string {
	maxChanges := 0
	commits := m.currentCommits()
	for _, c := range commits {
		if c.Changes() > maxChanges {
			maxChanges = c.Changes()
		}
	}
	rows := m.visibleRows()
	start, end := m.window(len(commits), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		c := commits[i]
		subjectWidth := m.commitSubjectWidth()
		line := fmt.Sprintf("%3d  %-8s  %-18s  %-*s %8d  files:%-4d %s",
			i+1,
			shortSHA(c.SHA),
			truncate(c.Author, 18),
			subjectWidth,
			truncate(c.Subject, subjectWidth),
			c.Changes(),
			c.Files,
			visualBar(c.Changes(), maxChanges, m.width-subjectWidth-53),
		)
		b.WriteString(m.renderRow(i, line))
	}
	if len(commits) > 0 && m.cursor < len(commits) {
		c := commits[m.cursor]
		b.WriteString("\n")
		b.WriteString(mutedStyle.Render(truncate("enter shows changed files    x excludes selected commit    CLI filter: --exclude-commit "+shortSHA(c.SHA)+"    "+c.Subject, max(1, m.width))))
	}
	return b.String()
}

func (m tuiState) commitFilesView() string {
	paths := m.commitPathStats(m.activeCommit)
	maxChanges := 0
	for _, p := range paths {
		if p.Changes() > maxChanges {
			maxChanges = p.Changes()
		}
	}
	rows := m.visibleRows()
	start, end := m.window(len(paths), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		p := paths[i]
		pathWidth := m.pathNameWidth()
		line := fmt.Sprintf("%3d  %-*s %9d  %s %-8d %s %-8d %s",
			i+1,
			pathWidth,
			truncate(p.Path, pathWidth),
			p.Changes(),
			addStyle.Render("+"),
			p.Adds,
			deleteStyle.Render("-"),
			p.Deletes,
			visualBar(p.Changes(), maxChanges, m.width-pathWidth-41),
		)
		b.WriteString(m.renderRow(i, line))
	}
	return b.String()
}

func (m tuiState) authorFilesView() string {
	paths := m.authorPathStats(m.activeAuthor)
	max := 0
	for _, p := range paths {
		if p.Changes() > max {
			max = p.Changes()
		}
	}
	rows := m.visibleRows()
	start, end := m.window(len(paths), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		p := paths[i]
		pathWidth := m.pathNameWidth()
		line := fmt.Sprintf("%3d  %-*s %9d  %s %-8d %s %-8d %s",
			i+1,
			pathWidth,
			truncate(p.Path, pathWidth),
			p.Changes(),
			addStyle.Render("+"),
			p.Adds,
			deleteStyle.Render("-"),
			p.Deletes,
			visualBar(p.Changes(), max, m.width-pathWidth-41),
		)
		b.WriteString(m.renderRow(i, line))
	}
	return b.String()
}

func (m tuiState) footer() string {
	help := "tab/h/l tabs  j/k move  pgup/pgdown jump  c copy CLI  q quit"
	switch m.view {
	case viewAuthors:
		scaleMode := "changes"
		if m.authorScaleAge {
			scaleMode = "time"
		}
		help += "  enter show files  space select  J join selected  s sort:" + m.authorSortLabel() + "  S scale:" + scaleMode
	case viewPaths:
		if m.pathSortMode == pathSortChanges {
			help += "  / filter glob  x hide selected file  s sort:" + pathSortModeName(m.pathSortMode)
		} else {
			help += "  enter open/close folder  / filter glob  x hide selected file/folder  s sort:" + pathSortModeName(m.pathSortMode)
		}
	case viewCommits:
		sortMode := "history"
		if m.commitSortSize {
			sortMode = "size"
		}
		help += "  enter show files  x exclude selected commit  s sort:" + sortMode
	case viewTimeline:
		help += "  timeline view"
	case viewAuthorFiles:
		help += "  b/backspace return to authors"
	case viewCommitFiles:
		help += "  b/backspace return to commits"
	}
	if m.status != "" {
		return mutedStyle.Render(help) + "\n" + mutedStyle.Render(truncate(m.status, max(20, m.width-2)))
	}
	return mutedStyle.Render(help)
}

func (m tuiState) filterBar() string {
	pattern := strings.TrimSpace(m.filterInput.Value())
	summary := "preview: no pattern"
	if pattern != "" {
		if pattern != m.filterPattern {
			summary = "preview: waiting for input to settle..."
		} else {
			matches := m.filterPreview
			summary = fmt.Sprintf("preview: hides %d paths, %d file changes, %d line changes", matches.paths, matches.files, matches.changes)
		}
	}
	return activeTabStyle.Render("filter") + " " + m.filterInput.View() + "\n" + mutedStyle.Render(summary)
}

func (m tuiState) renderRow(index int, line string) string {
	if index == m.cursor {
		return cursorStyle.Width(max(1, m.width)).Render(line) + "\n"
	}
	return rowStyle.Render(line) + "\n"
}

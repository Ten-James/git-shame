package gitshame

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func (m *tuiState) joinSelectedAuthors() {
	authors := m.currentAuthors()
	if len(m.selectedUsers) < 2 || len(authors) == 0 || m.cursor >= len(authors) {
		m.status = "select at least two authors with space, then press J on the canonical author"
		return
	}
	canonical := authors[m.cursor].Name
	if _, ok := m.selectedUsers[canonical]; !ok {
		m.selectedUsers[canonical] = struct{}{}
	}
	for name := range m.selectedUsers {
		if name != canonical {
			m.sessionJoins[name] = canonical
		}
	}
	m.selectedUsers = map[string]struct{}{}
	m.report = buildReport(m.reportFiles(), m.opts.bucket)
	m.status = "joined selected authors into " + canonical
	m.clampCursor()
}

func (m tuiState) cliCommand() string {
	parts := []string{"git-shame"}
	if m.opts.repo != "." && m.opts.repo != "" {
		parts = append(parts, "--repo", shellQuote(m.opts.repo))
	}
	if m.opts.since != "" {
		parts = append(parts, "--since", shellQuote(m.opts.since))
	}
	if m.opts.until != "" {
		parts = append(parts, "--until", shellQuote(m.opts.until))
	}
	if m.opts.bucket != "" && m.opts.bucket != "month" {
		parts = append(parts, "--bucket", shellQuote(m.opts.bucket))
	}
	if m.opts.merges {
		parts = append(parts, "--include-merges")
	}
	for _, include := range m.opts.includes {
		parts = append(parts, "--include", shellQuote(include))
	}
	for _, exclude := range append(append([]string{}, m.opts.excludes...), m.sessionExclude...) {
		parts = append(parts, "--exclude", shellQuote(exclude))
	}
	for _, exclude := range m.opts.excludeCommits {
		parts = append(parts, "--exclude-commit", shellQuote(exclude))
	}
	for sha := range m.sessionCommits {
		parts = append(parts, "--exclude-commit", shellQuote(shortSHA(sha)))
	}
	for _, join := range m.opts.joins {
		parts = append(parts, "--join", shellQuote(join))
	}
	for canonical, aliases := range joinGroups(m.sessionJoins) {
		parts = append(parts, "--join", shellQuote(canonical+"="+strings.Join(aliases, ",")))
	}
	return strings.Join(parts, " ")
}

func joinGroups(joins map[string]string) map[string][]string {
	groups := map[string][]string{}
	for alias, canonical := range joins {
		groups[canonical] = append(groups[canonical], alias)
	}
	for canonical := range groups {
		sort.Strings(groups[canonical])
	}
	return groups
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if strings.IndexFunc(s, func(r rune) bool {
		return !(r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == '@' || r == '=' || r == ',' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z')
	}) == -1 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func (m tuiState) currentSize() int {
	switch m.view {
	case viewTimeline:
		return len(m.report.Timeline)
	case viewPaths:
		return len(m.pathEntries())
	case viewCommits:
		return len(m.currentCommits())
	case viewAuthorFiles:
		return len(m.authorPathStats(m.activeAuthor))
	case viewCommitFiles:
		return len(m.commitPathStats(m.activeCommit))
	default:
		return len(m.currentAuthors())
	}
}

func parentView(view int) int {
	switch view {
	case viewAuthorFiles:
		return viewAuthors
	case viewCommitFiles:
		return viewCommits
	default:
		return view
	}
}

func (m tuiState) selectedPathEntry() (pathTreeNode, bool) {
	entries := m.pathEntries()
	if m.cursor < 0 || m.cursor >= len(entries) {
		return pathTreeNode{}, false
	}
	return entries[m.cursor], true
}

func (m tuiState) visibleRows() int {
	rows := m.height - 8
	if m.view == viewPaths {
		rows -= 2
	}
	if rows < 3 {
		rows = 3
	}
	return rows
}

func (m tuiState) window(size, rows int) (int, int) {
	if m.offset > m.cursor {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
	end := m.offset + rows
	if end > size {
		end = size
	}
	return m.offset, end
}

func (m *tuiState) clampCursor() {
	size := m.currentSize()
	if size == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= size {
		m.cursor = size - 1
	}
	rows := m.visibleRows()
	if m.offset > m.cursor {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
}

func (m tuiState) barWidth(reserved int) int {
	width := m.width - reserved
	if width < 8 {
		return 8
	}
	return width
}

func visualBar(value, maxValue, width int) string {
	return visualBarFloat(float64(value), float64(maxValue), width)
}

func visualBarFloat(value, maxValue float64, width int) string {
	return barStyle.Render(barFloat(value, maxValue, width))
}

func (m tuiState) currentAuthors() []authorStats {
	if m.authorSortMode == authorSortScore && !m.authorScaleAge {
		return m.report.Authors
	}
	authors := append([]authorStats(nil), m.report.Authors...)
	sort.Slice(authors, func(i, j int) bool {
		switch m.authorSortMode {
		case authorSortName:
			return strings.ToLower(authors[i].Name) < strings.ToLower(authors[j].Name)
		case authorSortTenure:
			left := authorActiveDays(authors[i])
			right := authorActiveDays(authors[j])
			if left == right {
				return authors[i].Name < authors[j].Name
			}
			return left > right
		default:
			left := m.authorScore(authors[i])
			right := m.authorScore(authors[j])
			if left == right {
				return authors[i].Name < authors[j].Name
			}
			return left > right
		}
	})
	return authors
}

func (m tuiState) authorSortLabel() string {
	switch m.authorSortMode {
	case authorSortName:
		return "name"
	case authorSortTenure:
		return "time-on-project"
	default:
		if m.authorScaleAge {
			return "scaled"
		}
		return "changes"
	}
}

func (m tuiState) authorScore(author authorStats) float64 {
	if !m.authorScaleAge {
		return float64(author.Changes())
	}
	days := authorActiveDays(author)
	return float64(author.Changes()) / days
}

func authorActiveDays(author authorStats) float64 {
	if author.First.IsZero() || author.Last.IsZero() {
		return 1
	}
	days := author.Last.Sub(author.First).Hours() / 24
	if days < 1 {
		return 1
	}
	return days
}

func dateLabel(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02")
}

func (m tuiState) currentCommits() []commitStats {
	if !m.commitSortSize {
		return m.report.Commits
	}
	commits := append([]commitStats(nil), m.report.Commits...)
	sort.Slice(commits, func(i, j int) bool {
		if commits[i].Changes() == commits[j].Changes() {
			return commits[i].Date.After(commits[j].Date)
		}
		return commits[i].Changes() > commits[j].Changes()
	})
	return commits
}

func (m tuiState) authorNameWidth() int {
	width := 28
	if m.width >= 120 {
		width = 34
	}
	if m.width < 84 {
		width = 20
	}
	return width
}

func (m tuiState) pathNameWidth() int {
	width := m.width - 48
	if width < 12 {
		return 12
	}
	if width > 96 {
		return 96
	}
	return width
}

func (m tuiState) commitSubjectWidth() int {
	width := m.width - 62
	if width < 16 {
		return 16
	}
	if width > 90 {
		return 90
	}
	return width
}

func shortSHA(sha string) string {
	if len(sha) <= 8 {
		return sha
	}
	return sha[:8]
}

func (m tuiState) authorPathStats(author string) []pathStats {
	files := make([]commitFile, 0)
	for _, file := range m.reportFiles() {
		if file.Author == author {
			files = append(files, file)
		}
	}
	return buildPathStats(files)
}

func (m tuiState) commitPathStats(sha string) []pathStats {
	files := make([]commitFile, 0)
	for _, file := range m.reportFiles() {
		if file.CommitSHA == sha {
			files = append(files, file)
		}
	}
	return buildPathStats(files)
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

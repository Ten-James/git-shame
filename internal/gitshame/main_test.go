package gitshame

import (
	"strings"
	"testing"
	"time"
)

func TestParseGitLogFiltersAndJoins(t *testing.T) {
	aliases, err := parseJoins([]string{"Team=Alice,alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}

	log := strings.Join([]string{
		"--GIT-SHAME-COMMIT--",
		"abc123\x00Alice\x00alice@example.com\x002026-05-10T12:00:00+02:00\x00initial docs",
		"1\t0\tREADME.md",
		"3\t1\tvendor/generated.go",
		"--GIT-SHAME-COMMIT--",
		"def456\x00Bob\x00bob@example.com\x002026-05-11T12:00:00+02:00\x00add root command",
		"2\t4\tcmd/root.go",
		"",
	}, "\n")

	files, err := parseGitLog([]byte(log), []string{"README.md", "cmd"}, []string{"vendor"}, aliases)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	if files[0].Author != "Team" {
		t.Fatalf("expected joined author Team, got %q", files[0].Author)
	}
	if files[1].Path != "cmd/root.go" {
		t.Fatalf("expected cmd/root.go, got %q", files[1].Path)
	}
	if files[1].Subject != "add root command" {
		t.Fatalf("expected subject, got %q", files[1].Subject)
	}
}

func TestBuildReportSortsAuthorsAndBucketsTimeline(t *testing.T) {
	files, err := parseGitLog([]byte(strings.Join([]string{
		"--GIT-SHAME-COMMIT--",
		"a\x00Alice\x00alice@example.com\x002026-04-10T12:00:00+02:00",
		"1\t1\ta.go",
		"--GIT-SHAME-COMMIT--",
		"b\x00Bob\x00bob@example.com\x002026-05-10T12:00:00+02:00",
		"5\t1\tb.go",
	}, "\n")), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	rep := buildReport(files, "month")
	if got := rep.Total.Changes(); got != 8 {
		t.Fatalf("expected 8 total changes, got %d", got)
	}
	if rep.Authors[0].Name != "Bob" {
		t.Fatalf("expected Bob first, got %q", rep.Authors[0].Name)
	}
	if rep.Authors[0].First.Format("2006-01-02") != "2026-05-10" || rep.Authors[0].Last.Format("2006-01-02") != "2026-05-10" {
		t.Fatalf("unexpected Bob date range: %#v", rep.Authors[0])
	}
	if len(rep.Timeline) != 2 || rep.Timeline[0].Label != "2026-04" || rep.Timeline[1].Label != "2026-05" {
		t.Fatalf("unexpected timeline: %#v", rep.Timeline)
	}
	if len(rep.Commits) != 2 || rep.Commits[0].SHA != "b" || rep.Commits[0].Changes() != 6 {
		t.Fatalf("unexpected commits: %#v", rep.Commits)
	}
}

func TestAuthorScoreScalesByActiveDays(t *testing.T) {
	first := mustTime(t, "2026-05-01T00:00:00+02:00")
	last := mustTime(t, "2026-05-11T00:00:00+02:00")
	m := tuiState{authorScaleAge: true}

	score := m.authorScore(authorStats{Adds: 100, First: first, Last: last})
	if score != 10 {
		t.Fatalf("score = %v, want 10", score)
	}
}

func TestCurrentAuthorsSortsByScaledScore(t *testing.T) {
	first := mustTime(t, "2026-05-01T00:00:00+02:00")
	last := mustTime(t, "2026-05-11T00:00:00+02:00")
	m := tuiState{
		authorScaleAge: true,
		report: report{
			Authors: []authorStats{
				{Name: "Slow", Adds: 100, First: first, Last: last},
				{Name: "Fast", Adds: 20, First: first, Last: first},
			},
		},
	}

	authors := m.currentAuthors()
	if authors[0].Name != "Fast" {
		t.Fatalf("expected Fast first by scaled score, got %#v", authors)
	}
}

func TestCurrentAuthorsSortsByTimeOnProject(t *testing.T) {
	first := mustTime(t, "2026-05-01T00:00:00+02:00")
	last := mustTime(t, "2026-05-11T00:00:00+02:00")
	m := tuiState{
		authorScaleAge: true,
		authorSortMode: authorSortTenure,
		report: report{
			Authors: []authorStats{
				{Name: "Short", Adds: 100, First: first, Last: first},
				{Name: "Long", Adds: 1, First: first, Last: last},
			},
		},
	}

	authors := m.currentAuthors()
	if authors[0].Name != "Long" {
		t.Fatalf("expected Long first by time on project, got %#v", authors)
	}
}

func TestFilterCommitFilesSupportsShortSHA(t *testing.T) {
	files := []commitFile{
		{CommitSHA: "abcdef123456", Path: "a.go", Adds: 1},
		{CommitSHA: "999999123456", Path: "b.go", Adds: 2},
	}

	filtered := filterCommitFiles(files, []string{"abcdef"}, nil)
	if len(filtered) != 1 || filtered[0].Path != "b.go" {
		t.Fatalf("unexpected filtered files: %#v", filtered)
	}
}

func TestCurrentCommitsSortsBySize(t *testing.T) {
	oldDate := mustTime(t, "2026-05-10T12:00:00+02:00")
	newDate := mustTime(t, "2026-05-11T12:00:00+02:00")
	m := tuiState{
		commitSortSize: true,
		report: report{
			Commits: []commitStats{
				{SHA: "small", Date: newDate, Adds: 1},
				{SHA: "large", Date: oldDate, Adds: 10},
			},
		},
	}

	commits := m.currentCommits()
	if commits[0].SHA != "large" {
		t.Fatalf("expected large commit first, got %#v", commits)
	}
}

func TestCommitPathStatsShowsFilesForCommit(t *testing.T) {
	m := tuiState{
		files: []commitFile{
			{CommitSHA: "abc", Path: "a.go", Adds: 1},
			{CommitSHA: "abc", Path: "b.go", Adds: 2},
			{CommitSHA: "def", Path: "c.go", Adds: 100},
		},
	}

	paths := m.commitPathStats("abc")
	if len(paths) != 2 || paths[0].Path != "b.go" || paths[1].Path != "a.go" {
		t.Fatalf("unexpected paths: %#v", paths)
	}
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestNormalizePathKeepsGitRenameDestination(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "old.go", want: "old.go"},
		{input: "old.go => new.go", want: "new.go"},
		{input: "src/{old.go => new.go}", want: "src/new.go"},
		{input: "{old => new}/file.go", want: "new/file.go"},
		{input: "src/{old => new}/file.go", want: "src/new/file.go"},
		{input: "src/{old => new}.go", want: "src/new.go"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := normalizePath(tt.input); got != tt.want {
				t.Fatalf("normalizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestMatchesAnySupportsPrefixesAndGitStyleGlobs(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		patterns []string
		want     bool
	}{
		{name: "directory prefix", path: "vendor/module/file.go", patterns: []string{"vendor"}, want: true},
		{name: "basename star matches nested file", path: "cmd/app/package-lock.json", patterns: []string{"*.json"}, want: true},
		{name: "single star does not cross slash in path glob", path: "src/internal/app.go", patterns: []string{"src/*.go"}, want: false},
		{name: "double star crosses directories", path: "src/internal/app.go", patterns: []string{"src/**/*.go"}, want: true},
		{name: "double star also matches direct child", path: "src/app.go", patterns: []string{"src/**/*.go"}, want: true},
		{name: "suffix glob", path: "web/generated/client.ts", patterns: []string{"**/generated/**"}, want: true},
		{name: "no match", path: "README.md", patterns: []string{"src/**/*.go"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchesAny(tt.path, tt.patterns); got != tt.want {
				t.Fatalf("matchesAny(%q, %#v) = %v, want %v", tt.path, tt.patterns, got, tt.want)
			}
		})
	}
}

func TestPreviewExcludeUsesGlobMatcher(t *testing.T) {
	m := tuiState{
		files: []commitFile{
			{Path: "src/app.go", Adds: 2, Deletes: 1},
			{Path: "src/internal/app.go", Adds: 4, Deletes: 0},
			{Path: "package-lock.json", Adds: 10, Deletes: 1},
		},
	}

	preview := m.previewExclude("src/**/*.go")
	if preview.paths != 2 || preview.files != 2 || preview.changes != 7 {
		t.Fatalf("unexpected preview: %#v", preview)
	}
}

func TestBuildPathTreeNodesAggregatesAndExpandsFolders(t *testing.T) {
	paths := []pathStats{
		{Path: "src/app.go", Adds: 2, Deletes: 1},
		{Path: "src/internal/app.go", Adds: 4, Deletes: 0},
		{Path: "README.md", Adds: 1, Deletes: 0},
	}

	collapsed := buildPathTreeNodes(paths, nil, pathSortChanges)
	if len(collapsed) != 2 {
		t.Fatalf("expected 2 root nodes, got %#v", collapsed)
	}
	if collapsed[0].Path != "src" || !collapsed[0].IsDir || collapsed[0].Changes() != 7 {
		t.Fatalf("unexpected root folder: %#v", collapsed[0])
	}

	expanded := buildPathTreeNodes(paths, map[string]struct{}{"src": {}}, pathSortChanges)
	got := []string{}
	for _, node := range expanded {
		got = append(got, node.Path)
	}
	want := []string{"src", "src/internal", "src/app.go", "README.md"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestBuildPathTreeNodesSortModes(t *testing.T) {
	paths := []pathStats{
		{Path: "zeta/file.go", Adds: 1, Deletes: 0},
		{Path: "alpha.txt", Adds: 20, Deletes: 0},
		{Path: "beta/file.go", Adds: 5, Deletes: 0},
	}

	tests := []struct {
		name string
		mode int
		want []string
	}{
		{name: "changes", mode: pathSortChanges, want: []string{"alpha.txt", "beta", "zeta"}},
		{name: "name", mode: pathSortName, want: []string{"alpha.txt", "beta", "zeta"}},
		{name: "folder", mode: pathSortFolder, want: []string{"beta", "zeta", "alpha.txt"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nodes := buildPathTreeNodes(paths, nil, tt.mode)
			got := []string{}
			for _, node := range nodes {
				got = append(got, node.Path)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("paths = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestPathEntriesChangesModeIsFlat(t *testing.T) {
	m := tuiState{
		pathSortMode: pathSortChanges,
		report: report{
			Paths: []pathStats{
				{Path: "src/app.go", Adds: 2, Deletes: 0},
				{Path: "src/internal/app.go", Adds: 5, Deletes: 0},
			},
		},
	}

	got := []string{}
	for _, node := range m.pathEntries() {
		got = append(got, node.Path)
		if node.IsDir {
			t.Fatalf("changes mode returned directory node: %#v", node)
		}
	}
	want := []string{"src/app.go", "src/internal/app.go"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestPathsViewRowsFitViewport(t *testing.T) {
	m := tuiState{
		width:         60,
		height:        20,
		expandedPaths: map[string]struct{}{"src": {}},
		report: report{
			Paths: []pathStats{
				{Path: "src/really/long/folder/name/that/would/otherwise/wrap/file.go", Adds: 100, Deletes: 20},
			},
		},
	}

	for _, line := range strings.Split(m.pathsView(), "\n") {
		if strings.TrimSpace(line) == "" || strings.Contains(line, "enter opens/closes") {
			continue
		}
		if got := len(line); got > m.width {
			t.Fatalf("row width = %d, want <= %d: %q", got, m.width, line)
		}
	}
}

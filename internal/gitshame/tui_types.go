package gitshame

import (
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

type tuiState struct {
	opts           options
	aliases        map[string]string
	files          []commitFile
	report         report
	spinner        spinner.Model
	filterInput    textinput.Model
	progress       chan loadProgress
	loading        bool
	err            error
	view           int
	cursor         int
	offset         int
	width          int
	height         int
	startedAt      time.Time
	elapsed        time.Duration
	processed      int
	seenFiles      int
	totalCommits   int
	filtering      bool
	filterSeq      int
	filterPattern  string
	filterPreview  filterPreview
	status         string
	activeAuthor   string
	activeCommit   string
	authorSortMode int
	authorScaleAge bool
	commitSortSize bool
	pathSortMode   int
	expandedPaths  map[string]struct{}
	selectedUsers  map[string]struct{}
	sessionJoins   map[string]string
	sessionExclude []string
	sessionCommits map[string]struct{}
}

type loadedMsg struct {
	files []commitFile
	err   error
}

type countMsg struct {
	total int
	err   error
}

type loadProgress struct {
	commits int
	files   int
}

type progressMsg loadProgress

type elapsedMsg time.Time

type previewDueMsg struct {
	seq     int
	pattern string
}

type copyMsg struct {
	text string
	err  error
}

const (
	viewAuthors = iota
	viewTimeline
	viewPaths
	viewCommits
	viewAuthorFiles
	viewCommitFiles
	viewCount
)

const (
	pathSortChanges = iota
	pathSortName
	pathSortFolder
)

const (
	authorSortScore = iota
	authorSortName
	authorSortTenure
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(lipgloss.Color("62")).
			Padding(0, 1)
	tabStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244")).
			Padding(0, 1)
	activeTabStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(lipgloss.Color("30")).
			Padding(0, 1)
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	barStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	deleteStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	addStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	rowStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(lipgloss.Color("236"))
)

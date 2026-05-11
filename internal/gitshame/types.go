package gitshame

import (
	"time"
)

type multiFlag []string

type options struct {
	repo           string
	since          string
	until          string
	bucket         string
	limit          int
	noTUI          bool
	merges         bool
	includes       []string
	excludes       []string
	excludeCommits []string
	joins          []string
}

type commitFile struct {
	Path      string
	Adds      int
	Deletes   int
	IsBinary  bool
	CommitSHA string
	Subject   string
	Author    string
	Email     string
	Date      time.Time
}

type authorStats struct {
	Name    string
	Commits map[string]struct{}
	Adds    int
	Deletes int
	Files   int
	First   time.Time
	Last    time.Time
}

type bucketStats struct {
	Label   string
	Start   time.Time
	Changes int
	Adds    int
	Deletes int
	Commits map[string]struct{}
}

type pathStats struct {
	Path    string
	Adds    int
	Deletes int
	Commits map[string]struct{}
}

type commitStats struct {
	SHA     string
	Subject string
	Author  string
	Date    time.Time
	Adds    int
	Deletes int
	Files   int
}

type report struct {
	Files    []commitFile
	Authors  []authorStats
	Timeline []bucketStats
	Paths    []pathStats
	Commits  []commitStats
	Total    authorStats
}

func (a authorStats) Changes() int {
	return a.Adds + a.Deletes
}

func (p pathStats) Changes() int {
	return p.Adds + p.Deletes
}

func (c commitStats) Changes() int {
	return c.Adds + c.Deletes
}

func (n pathTreeNode) Changes() int {
	return n.Adds + n.Deletes
}

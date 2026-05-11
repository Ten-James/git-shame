package gitshame

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

func buildReport(files []commitFile, bucket string) report {
	var authors []authorStats
	var timeline []bucketStats
	var paths []pathStats
	var commits []commitStats
	var total authorStats

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		authors, total = buildAuthorStats(files)
	}()
	go func() {
		defer wg.Done()
		timeline = buildTimelineStats(files, bucket)
	}()
	go func() {
		defer wg.Done()
		paths = buildPathStats(files)
	}()
	go func() {
		defer wg.Done()
		commits = buildCommitStats(files)
	}()
	wg.Wait()

	return report{Files: files, Authors: authors, Timeline: timeline, Paths: paths, Commits: commits, Total: total}
}

func buildAuthorStats(files []commitFile) ([]authorStats, authorStats) {
	authorMap := map[string]*authorStats{}
	total := authorStats{Name: "Total", Commits: map[string]struct{}{}}

	for _, file := range files {
		a := authorMap[file.Author]
		if a == nil {
			a = &authorStats{Name: file.Author, Commits: map[string]struct{}{}}
			authorMap[file.Author] = a
		}
		a.Adds += file.Adds
		a.Deletes += file.Deletes
		a.Files++
		a.Commits[file.CommitSHA] = struct{}{}
		if a.First.IsZero() || file.Date.Before(a.First) {
			a.First = file.Date
		}
		if a.Last.IsZero() || file.Date.After(a.Last) {
			a.Last = file.Date
		}

		total.Adds += file.Adds
		total.Deletes += file.Deletes
		total.Files++
		total.Commits[file.CommitSHA] = struct{}{}
		if total.First.IsZero() || file.Date.Before(total.First) {
			total.First = file.Date
		}
		if total.Last.IsZero() || file.Date.After(total.Last) {
			total.Last = file.Date
		}
	}

	authors := make([]authorStats, 0, len(authorMap))
	for _, stats := range authorMap {
		authors = append(authors, *stats)
	}
	sort.Slice(authors, func(i, j int) bool {
		if authors[i].Changes() == authors[j].Changes() {
			return authors[i].Name < authors[j].Name
		}
		return authors[i].Changes() > authors[j].Changes()
	})

	return authors, total
}

func buildTimelineStats(files []commitFile, bucket string) []bucketStats {
	bucketMap := map[string]*bucketStats{}
	for _, file := range files {
		start, label := bucketStart(file.Date, bucket)
		b := bucketMap[label]
		if b == nil {
			b = &bucketStats{Label: label, Start: start, Commits: map[string]struct{}{}}
			bucketMap[label] = b
		}
		b.Adds += file.Adds
		b.Deletes += file.Deletes
		b.Changes += file.Adds + file.Deletes
		b.Commits[file.CommitSHA] = struct{}{}
	}

	timeline := make([]bucketStats, 0, len(bucketMap))
	for _, stats := range bucketMap {
		timeline = append(timeline, *stats)
	}
	sort.Slice(timeline, func(i, j int) bool {
		return timeline[i].Start.Before(timeline[j].Start)
	})

	return timeline
}

func buildPathStats(files []commitFile) []pathStats {
	pathMap := map[string]*pathStats{}
	for _, file := range files {
		p := pathMap[file.Path]
		if p == nil {
			p = &pathStats{Path: file.Path, Commits: map[string]struct{}{}}
			pathMap[file.Path] = p
		}
		p.Adds += file.Adds
		p.Deletes += file.Deletes
		p.Commits[file.CommitSHA] = struct{}{}
	}

	paths := make([]pathStats, 0, len(pathMap))
	for _, stats := range pathMap {
		paths = append(paths, *stats)
	}
	sort.Slice(paths, func(i, j int) bool {
		if paths[i].Changes() == paths[j].Changes() {
			return paths[i].Path < paths[j].Path
		}
		return paths[i].Changes() > paths[j].Changes()
	})

	return paths
}

func buildCommitStats(files []commitFile) []commitStats {
	commitMap := map[string]*commitStats{}
	for _, file := range files {
		c := commitMap[file.CommitSHA]
		if c == nil {
			c = &commitStats{
				SHA:     file.CommitSHA,
				Subject: file.Subject,
				Author:  file.Author,
				Date:    file.Date,
			}
			commitMap[file.CommitSHA] = c
		}
		c.Adds += file.Adds
		c.Deletes += file.Deletes
		c.Files++
		if file.Date.After(c.Date) {
			c.Date = file.Date
		}
	}

	commits := make([]commitStats, 0, len(commitMap))
	for _, stats := range commitMap {
		commits = append(commits, *stats)
	}
	sort.Slice(commits, func(i, j int) bool {
		if commits[i].Date.Equal(commits[j].Date) {
			return commits[i].SHA < commits[j].SHA
		}
		return commits[i].Date.After(commits[j].Date)
	})
	return commits
}

func bucketStart(t time.Time, bucket string) (time.Time, string) {
	t = t.Local()
	switch bucket {
	case "day":
		start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		return start, start.Format("2006-01-02")
	case "week":
		weekday := int(t.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start := time.Date(t.Year(), t.Month(), t.Day()-weekday+1, 0, 0, 0, 0, t.Location())
		y, w := start.ISOWeek()
		return start, fmt.Sprintf("%04d-W%02d", y, w)
	case "year":
		start := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, t.Location())
		return start, start.Format("2006")
	default:
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
		return start, start.Format("2006-01")
	}
}

func printReport(w io.Writer, rep report, limit int) {
	fmt.Fprintf(w, "git-shame: %d changed files, %d commits, %d changes\n\n", rep.Total.Files, len(rep.Total.Commits), rep.Total.Changes())
	fmt.Fprintln(w, "Most changes by author")
	printAuthors(w, rep.Authors, limit, 80)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Timeline")
	printTimeline(w, rep.Timeline, limit, 80)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Most changed paths")
	printPaths(w, rep.Paths, limit, 80)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commits")
	printCommits(w, rep.Commits, limit, 100)
}

func printAuthors(w io.Writer, authors []authorStats, limit int, width int) {
	if limit <= 0 || limit > len(authors) {
		limit = len(authors)
	}
	max := 0
	for _, a := range authors {
		if a.Changes() > max {
			max = a.Changes()
		}
	}
	for i := 0; i < limit; i++ {
		a := authors[i]
		bar := bar(a.Changes(), max, width-45)
		fmt.Fprintf(w, "%2d. %-24s %8d %s\n", i+1, truncate(a.Name, 24), a.Changes(), bar)
	}
}

func printTimeline(w io.Writer, timeline []bucketStats, limit int, width int) {
	if limit <= 0 || limit > len(timeline) {
		limit = len(timeline)
	}
	max := 0
	for _, b := range timeline {
		if b.Changes > max {
			max = b.Changes
		}
	}
	start := len(timeline) - limit
	if start < 0 {
		start = 0
	}
	for i := start; i < len(timeline); i++ {
		b := timeline[i]
		fmt.Fprintf(w, "%-10s %8d %s\n", b.Label, b.Changes, bar(b.Changes, max, width-24))
	}
}

func printPaths(w io.Writer, paths []pathStats, limit int, width int) {
	if limit <= 0 || limit > len(paths) {
		limit = len(paths)
	}
	max := 0
	for _, p := range paths {
		if p.Changes() > max {
			max = p.Changes()
		}
	}
	for i := 0; i < limit; i++ {
		p := paths[i]
		bar := bar(p.Changes(), max, width-55)
		fmt.Fprintf(w, "%2d. %-34s %8d %s\n", i+1, truncate(p.Path, 34), p.Changes(), bar)
	}
}

func printCommits(w io.Writer, commits []commitStats, limit int, width int) {
	if limit <= 0 || limit > len(commits) {
		limit = len(commits)
	}
	max := 0
	for _, c := range commits {
		if c.Changes() > max {
			max = c.Changes()
		}
	}
	for i := 0; i < limit; i++ {
		c := commits[i]
		bar := bar(c.Changes(), max, width-78)
		fmt.Fprintf(w, "%2d. %-8s %-18s %-30s %8d %s\n", i+1, shortSHA(c.SHA), truncate(c.Author, 18), truncate(c.Subject, 30), c.Changes(), bar)
	}
}

func bar(value, max, width int) string {
	return barFloat(float64(value), float64(max), width)
}

func barFloat(value, max float64, width int) string {
	if width <= 0 {
		return ""
	}
	if max == 0 {
		return ""
	}
	n := int(value * float64(width) / max)
	if n == 0 && value > 0 {
		n = 1
	}
	return strings.Repeat("#", n)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 1 {
		return s[:max]
	}
	return s[:max-1] + "~"
}

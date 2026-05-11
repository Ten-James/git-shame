package gitshame

import (
	"strings"
)

type filterPreview struct {
	paths   int
	files   int
	changes int
}

func (m tuiState) reportFiles() []commitFile {
	files := filterCommitFiles(m.files, m.opts.excludeCommits, m.sessionCommits)
	if len(m.sessionExclude) == 0 && len(m.sessionJoins) == 0 {
		return files
	}
	excludes := compilePatterns(m.sessionExclude)
	filtered := make([]commitFile, 0, len(files))
	for _, file := range files {
		if !matchCompiledAny(file.Path, excludes) {
			if canonical, ok := m.sessionJoins[file.Author]; ok {
				file.Author = canonical
			}
			filtered = append(filtered, file)
		}
	}
	return filtered
}

func filterCommitFiles(files []commitFile, cliExcludes []string, sessionExcludes map[string]struct{}) []commitFile {
	if len(cliExcludes) == 0 && len(sessionExcludes) == 0 {
		return files
	}
	filtered := make([]commitFile, 0, len(files))
	for _, file := range files {
		if commitExcluded(file.CommitSHA, cliExcludes, sessionExcludes) {
			continue
		}
		filtered = append(filtered, file)
	}
	return filtered
}

func commitExcluded(sha string, cliExcludes []string, sessionExcludes map[string]struct{}) bool {
	for _, exclude := range cliExcludes {
		exclude = strings.TrimSpace(exclude)
		if exclude != "" && strings.HasPrefix(sha, exclude) {
			return true
		}
	}
	if _, ok := sessionExcludes[sha]; ok {
		return true
	}
	for exclude := range sessionExcludes {
		if exclude != "" && strings.HasPrefix(sha, exclude) {
			return true
		}
	}
	return false
}

func (m tuiState) previewExclude(pattern string) filterPreview {
	if pattern == "" {
		return filterPreview{}
	}
	patterns := compilePatterns([]string{pattern})
	seen := map[string]struct{}{}
	var preview filterPreview
	for _, file := range m.reportFiles() {
		if matchCompiledAny(file.Path, patterns) {
			preview.files++
			preview.changes += file.Adds + file.Deletes
			seen[file.Path] = struct{}{}
		}
	}
	preview.paths = len(seen)
	return preview
}

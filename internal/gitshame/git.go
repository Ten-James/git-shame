package gitshame

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"path/filepath"
)

func readGitLog(opts options, aliases map[string]string) ([]commitFile, error) {
	repo, err := filepath.Abs(opts.repo)
	if err != nil {
		return nil, err
	}
	args := append([]string{"-C", repo}, gitLogArgs(opts)...)
	cmd := exec.Command("git", args...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			msg := strings.TrimSpace(string(ee.Stderr))
			if msg != "" {
				return nil, errors.New(msg)
			}
		}
		return nil, err
	}
	return parseGitLog(out, opts.includes, opts.excludes, aliases)
}

func gitLogArgs(opts options) []string {
	args := []string{"log", "--date=iso-strict", "--pretty=format:--GIT-SHAME-COMMIT--%n%H%x00%an%x00%ae%x00%ad%x00%s", "--numstat"}
	if !opts.merges {
		args = append(args, "--no-merges")
	}
	if opts.since != "" {
		args = append(args, "--since="+opts.since)
	}
	if opts.until != "" {
		args = append(args, "--until="+opts.until)
	}
	return args
}

func gitCountArgs(opts options) []string {
	args := []string{"rev-list", "--count", "HEAD"}
	if !opts.merges {
		args = append(args, "--no-merges")
	}
	if opts.since != "" {
		args = append(args, "--since="+opts.since)
	}
	if opts.until != "" {
		args = append(args, "--until="+opts.until)
	}
	return args
}

func parseGitLog(data []byte, includes, excludes []string, aliases map[string]string) ([]commitFile, error) {
	return parseGitLogReader(bytes.NewReader(data), includes, excludes, aliases, nil)
}

func parseGitLogReader(r io.Reader, includes, excludes []string, aliases map[string]string, progress chan<- loadProgress) ([]commitFile, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024), 1024*1024)

	includePatterns := compilePatterns(includes)
	excludePatterns := compilePatterns(excludes)
	var files []commitFile
	var sha, author, email, subject string
	var date time.Time
	commits := 0

	for scanner.Scan() {
		line := scanner.Text()
		if line == "--GIT-SHAME-COMMIT--" {
			commits++
			if progress != nil && commits%100 == 0 {
				sendProgress(progress, loadProgress{commits: commits, files: len(files)})
			}
			if !scanner.Scan() {
				break
			}
			header := strings.Split(scanner.Text(), "\x00")
			if len(header) != 4 && len(header) != 5 {
				return nil, fmt.Errorf("invalid git log header: %q", scanner.Text())
			}
			sha, author, email = header[0], header[1], header[2]
			subject = ""
			if len(header) == 5 {
				subject = header[4]
			}
			parsed, err := time.Parse(time.RFC3339, header[3])
			if err != nil {
				return nil, fmt.Errorf("parse commit date %q: %w", header[3], err)
			}
			date = parsed
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		path := normalizePath(parts[len(parts)-1])
		if !pathAllowedCompiled(path, includePatterns, excludePatterns) {
			continue
		}
		cf := commitFile{
			Path:      path,
			CommitSHA: sha,
			Subject:   subject,
			Author:    canonicalAuthor(author, email, aliases),
			Email:     email,
			Date:      date,
		}
		if parts[0] == "-" || parts[1] == "-" {
			cf.IsBinary = true
		} else {
			adds, err := strconv.Atoi(parts[0])
			if err != nil {
				return nil, fmt.Errorf("parse additions %q for %s: %w", parts[0], path, err)
			}
			deletes, err := strconv.Atoi(parts[1])
			if err != nil {
				return nil, fmt.Errorf("parse deletions %q for %s: %w", parts[1], path, err)
			}
			cf.Adds = adds
			cf.Deletes = deletes
		}
		files = append(files, cf)
	}
	if progress != nil {
		sendProgress(progress, loadProgress{commits: commits, files: len(files)})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

func sendProgress(progress chan<- loadProgress, p loadProgress) {
	select {
	case progress <- p:
	default:
	}
}

func normalizePath(path string) string {
	path = strings.TrimSpace(path)
	if !strings.Contains(path, " => ") {
		return filepath.ToSlash(path)
	}
	if open := strings.LastIndex(path, "{"); open >= 0 {
		close := strings.Index(path[open:], "}")
		if close >= 0 {
			close += open
			before := path[:open]
			inside := path[open+1 : close]
			after := path[close+1:]
			if _, right, ok := strings.Cut(inside, " => "); ok {
				return filepath.ToSlash(before + right + after)
			}
		}
	}
	_, right, ok := strings.Cut(path, " => ")
	if ok {
		return filepath.ToSlash(strings.TrimSpace(right))
	}
	return filepath.ToSlash(path)
}

func canonicalAuthor(name, email string, aliases map[string]string) string {
	if canonical, ok := aliases[strings.ToLower(strings.TrimSpace(name))]; ok {
		return canonical
	}
	if canonical, ok := aliases[strings.ToLower(strings.TrimSpace(email))]; ok {
		return canonical
	}
	if name != "" {
		return name
	}
	return email
}

func pathAllowed(path string, includes, excludes []string) bool {
	return pathAllowedCompiled(path, compilePatterns(includes), compilePatterns(excludes))
}

func pathAllowedCompiled(path string, includes, excludes []compiledPattern) bool {
	if len(includes) > 0 && !matchCompiledAny(path, includes) {
		return false
	}
	return !matchCompiledAny(path, excludes)
}

func matchesAny(path string, patterns []string) bool {
	return matchCompiledAny(path, compilePatterns(patterns))
}

type compiledPattern struct {
	raw      string
	prefix   string
	basename bool
	regex    *regexp.Regexp
}

func compilePatterns(patterns []string) []compiledPattern {
	compiled := make([]compiledPattern, 0, len(patterns))
	for _, pattern := range patterns {
		pattern = filepath.ToSlash(strings.TrimSpace(pattern))
		if pattern == "" {
			continue
		}
		re, err := regexp.Compile(globRegex(pattern))
		if err != nil {
			continue
		}
		compiled = append(compiled, compiledPattern{
			raw:      pattern,
			prefix:   strings.TrimSuffix(pattern, "/"),
			basename: !strings.Contains(pattern, "/"),
			regex:    re,
		})
	}
	return compiled
}

func matchCompiledAny(path string, patterns []compiledPattern) bool {
	path = filepath.ToSlash(strings.TrimSpace(path))
	for _, pattern := range patterns {
		if strings.HasPrefix(path, pattern.prefix+"/") || path == pattern.prefix {
			return true
		}
		target := path
		if pattern.basename {
			target = filepath.Base(path)
		}
		if pattern.regex.MatchString(target) {
			return true
		}
	}
	return false
}

func globRegex(pattern string) string {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pattern); {
		switch pattern[i] {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				if i+2 < len(pattern) && pattern[i+2] == '/' {
					b.WriteString("(?:.*/)?")
					i += 3
				} else {
					b.WriteString(".*")
					i += 2
				}
			} else {
				b.WriteString("[^/]*")
				i++
			}
		case '?':
			b.WriteString("[^/]")
			i++
		default:
			b.WriteString(regexp.QuoteMeta(string(pattern[i])))
			i++
		}
	}
	b.WriteByte('$')
	return b.String()
}

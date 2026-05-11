package gitshame

import (
	"flag"
	"fmt"
	"strings"
)

func (m *multiFlag) String() string {
	return strings.Join(*m, ",")
}

func (m *multiFlag) Set(value string) error {
	*m = append(*m, value)
	return nil
}

func parseFlags() options {
	var includes multiFlag
	var excludes multiFlag
	var excludeCommits multiFlag
	var joins multiFlag

	opts := options{}
	flag.StringVar(&opts.repo, "repo", ".", "path inside the git repository to analyze")
	flag.StringVar(&opts.since, "since", "", "only include commits after this date, passed to git log")
	flag.StringVar(&opts.until, "until", "", "only include commits before this date, passed to git log")
	flag.StringVar(&opts.bucket, "bucket", "month", "timeline bucket: day, week, month, or year")
	flag.IntVar(&opts.limit, "limit", 20, "maximum rows to show in each view")
	flag.BoolVar(&opts.noTUI, "no-tui", false, "print a static report instead of opening the TUI")
	flag.BoolVar(&opts.merges, "include-merges", false, "include merge commits; merge commits are ignored by default")
	flag.Var(&includes, "include", "include paths matching this prefix or glob; repeatable")
	flag.Var(&excludes, "exclude", "exclude paths matching this prefix or glob; repeatable")
	flag.Var(&excludeCommits, "exclude-commit", "exclude a commit by full or short SHA; repeatable")
	flag.Var(&joins, "join", "join accounts: Canonical=Name,email@example.com; repeatable")
	flag.Parse()

	opts.includes = includes
	opts.excludes = excludes
	opts.excludeCommits = excludeCommits
	opts.joins = joins
	return opts
}

func parseJoins(values []string) (map[string]string, error) {
	aliases := map[string]string{}
	for _, raw := range values {
		left, right, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
			return nil, fmt.Errorf("invalid --join %q, expected Canonical=alias1,alias2", raw)
		}
		canonical := strings.TrimSpace(left)
		aliases[strings.ToLower(canonical)] = canonical
		for _, alias := range strings.Split(right, ",") {
			alias = strings.TrimSpace(alias)
			if alias != "" {
				aliases[strings.ToLower(alias)] = canonical
			}
		}
	}
	return aliases, nil
}

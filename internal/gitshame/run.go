package gitshame

import (
	"fmt"
	"os"
)

func Run() error {
	opts := parseFlags()
	aliases, err := parseJoins(opts.joins)
	if err != nil {
		return fmt.Errorf("git-shame: %w", err)
	}

	if opts.noTUI {
		files, err := readGitLog(opts, aliases)
		if err != nil {
			return fmt.Errorf("git-shame: %w", err)
		}

		rep := buildReport(filterCommitFiles(files, opts.excludeCommits, nil), opts.bucket)
		printReport(os.Stdout, rep, opts.limit)
		return nil
	}

	if err := runTUI(opts, aliases); err != nil {
		return err
	}
	return nil
}

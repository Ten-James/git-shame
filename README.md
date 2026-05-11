# git-shame

`git-shame` is a small Go CLI/TUI that reads the current git repository and shows:

- a histogram of authors with the most changed lines
- a timeline of changes over day, week, month, or year buckets
- a path tab showing files/directories with the largest chunks of churn
- path filtering with repeatable include/exclude flags
- account joining with repeatable `--join` flags
- a colored Bubble Tea TUI with a loader while git history is being read
- elapsed time, commit progress, and estimated time remaining while loading
- an interactive filter command bar with live preview before applying a glob
- author selection in the UI so multiple accounts can be joined and copied as a reusable CLI
- author drilldown for seeing that author's most changed files
- author scale toggle between total changes and changes normalized by active time, with first/last commit dates
- parallel aggregation of author, timeline, and path stats after git history is parsed
- collapsible path tree with folder-level exclude
- paths sorting by flat changed files, tree by name, or tree with folders first
- commit tab showing SHA, author, subject, files, and changes with commit-level exclude
- commit sorting by history or size, with commit changed-file drilldown

Merge commits are ignored by default.

It uses `git log --numstat`, so it must be run in or pointed at a git repository.

## Build

```sh
go build -o git-shame .
```

## Usage

```sh
git-shame
git-shame --repo /path/to/repo
git-shame --since 2025-01-01 --bucket week
git-shame --exclude vendor --exclude "*.lock"
git-shame --exclude-commit abc1234
git-shame --include cmd --include internal
git-shame --join "Jane Doe=jane@example.com,Jane D."
git-shame --join "Team A=Alice,alice@example.com" --join "Team B=Bob,bob@example.com"
git-shame --include-merges
git-shame --no-tui --limit 10
```

## TUI Keys

- `tab`, `h`, `l`: switch between authors, timeline, and paths
- `j`, `k`, arrow keys: move selection
- `pgup`, `pgdown`, `home`, `end`: jump
- `/`, `f` on paths: type an exclude glob/prefix and preview the effect before applying
- `space`: select an author in the authors tab
- `enter` on authors: show that author's files ordered by most changes
- `s` on authors: switch sorting between changes/scaled, time on project, and name
- `S` on authors: switch scale between total changes and active-time-normalized changes
- `enter` on paths: open or close a folder
- `s` on paths: switch between flat changes, tree by name, and tree with folders first
- `x` on commits: hide the selected commit in the current session
- `enter` on commits: show files changed by the selected commit
- `s` on commits: switch sorting between history and size
- `b`, `backspace`: return from commit files to commits
- `J` on authors: join selected authors into the author under the cursor
- `b`, `backspace`: return from author files to authors
- `x` on paths: hide the selected file or whole folder in the current session
- `c`: copy a CLI command that preserves current excludes and joins
- `q`, `esc`: quit

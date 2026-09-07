# enforce-tabs-spaces

A small CLI to enforce indentation with either tabs or spaces across files.

Prefer dedicated formatters like gofmt and prettier when available. Use this tool only for languages without a satisfactory formatter, to enforce basic sanity.

## Usage

```
$ enforce-tabs-spaces --help
Usage: enforce-tabs-spaces [--tabs N] [--spaces N] [--ext extensions] [--check] [--verbose] [files...]

Options:
  -c, --check        Only check, don't modify files.
  -e, --ext string   Comma-separated file extensions to include (no dot). Required.
  -s, --spaces int   Use spaces; every tab becomes N spaces.
  -t, --tabs int     Use tabs; every N spaces become a tab.
      --verbose      Print each file as processed.

Notes:
  • One of --tabs or --spaces must be specified; they are mutually exclusive.
  • --ext is required; only files with the given extensions are considered.
  • Directories are listed via git, so files git ignores are skipped; a directory outside a work tree is walked in full.
  • Files named explicitly are always processed, whether or not git ignores them.
  • If no files are provided via args or stdin, the current directory is used.
  • Prefer dedicated formatters (e.g., gofmt, prettier) when available; use this tool as a fallback.
```

## How directories are expanded

Directory arguments are expanded with `git ls-files --cached --others --exclude-standard`, which yields the tracked files plus the untracked ones git would not ignore. Delegating to git buys the complete exclude chain — per-directory `.gitignore`, the repository's `info/exclude`, and `core.excludesfile`, including the `$XDG_CONFIG_HOME/git/ignore` default — and keeps the cost proportional to the files of interest, since ignored directories and nested repositories are never descended into.

Two consequences worth knowing:

- A tracked file is processed even when a pattern matches it. `--exclude-standard` filters only the untracked half of the listing, and a file in the index should be well-formed regardless.
- A directory outside a work tree is walked in full, with nothing excluded, so the tool still works on plain directories. If git is missing from `PATH` entirely, that same unfiltered walk applies and a warning goes to stderr.

It is recommended that you use this in git pre-commit hook `.git/hooks/pre-commit`. e.g.,

```sh
git diff --cached --name-only --diff-filter=ACMR | enforce-tabs-spaces --ext sql --tabs 4 --check || exit 1
```

## Disclosure

This tool was 95% LLM-generated. Code was reviewed, but not thoroughly so.

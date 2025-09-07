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
  • Directories passed as arguments are walked recursively, and files ignored by git are skipped.
  • If no files are provided via args or stdin, the current directory is walked with gitignore filtering.
  • Prefer dedicated formatters (e.g., gofmt, prettier) when available; use this tool as a fallback.
```

It is recommended that you use this in git pre-commit hook `.git/hooks/pre-commit`. e.g.,

```sh
git diff --cached --name-only --diff-filter=ACMR | enforce-tabs-spaces --ext sql --tabs 4 --check || exit 1
```

## Disclosure

This tool was 95% LLM-generated. Code was reviewed, but not thoroughly so.

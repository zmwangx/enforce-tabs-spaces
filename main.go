package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/spf13/pflag"

	"github.com/zmwangx/enforce-tabs-spaces/internal/indent"
)

// Name of the directory holding git metadata, skipped when walking a tree.
const _gitDir = ".git"

// Global flags and state configured from command-line options.
var (
	_mode    indent.Mode
	_size    int
	_check   bool
	_verbose bool
	_exts    map[string]struct{}
)

// usage prints the command usage information.
func usage() {
	fmt.Fprintf(os.Stderr, "Usage: %s [--tabs N] [--spaces N] [--ext extensions] [--check] [--verbose] [files...]\n\n", filepath.Base(os.Args[0]))
	fmt.Fprintln(os.Stderr, "Options:")
	// Let pflag render the actual flag defaults and help strings.
	pflag.PrintDefaults()
	fmt.Fprintln(os.Stderr, "\nNotes:")
	fmt.Fprintln(os.Stderr, "  • One of --tabs or --spaces must be specified; they are mutually exclusive.")
	fmt.Fprintln(os.Stderr, "  • --ext is required; only files with the given extensions are considered.")
	fmt.Fprintln(os.Stderr, "  • Directories are listed via git, so files git ignores are skipped; a directory outside a work tree is walked in full.")
	fmt.Fprintln(os.Stderr, "  • Files named explicitly are always processed, whether or not git ignores them.")
	fmt.Fprintln(os.Stderr, "  • If no files are provided via args or stdin, the current directory is used.")
	fmt.Fprintln(os.Stderr, "  • Prefer dedicated formatters (e.g., gofmt, prettier) when available; use this tool as a fallback.")
}

func main() {
	var tabsSize int
	var spacesSize int
	var extCSV string
	var err error

	pflag.Usage = usage
	pflag.IntVarP(&tabsSize, "tabs", "t", 0, "Use tabs; every N spaces become a tab.")
	pflag.IntVarP(&spacesSize, "spaces", "s", 0, "Use spaces; every tab becomes N spaces.")
	pflag.StringVarP(&extCSV, "ext", "e", "", "Comma-separated file extensions to include (no dot). Required.")
	pflag.BoolVarP(&_check, "check", "c", false, "Only check, don't modify files.")
	pflag.BoolVar(&_verbose, "verbose", false, "Print each file as processed.")
	pflag.Parse()

	if tabsSize > 0 && spacesSize > 0 {
		usage()
		fatalf("--tabs and --spaces are incompatible")
	}
	if tabsSize == 0 && spacesSize == 0 {
		usage()
		fatalf("one of --tabs or --spaces must be specified")
	} else if tabsSize > 0 {
		_mode = indent.ModeTabs
		_size = tabsSize
	} else {
		_mode = indent.ModeSpaces
		_size = spacesSize
	}
	if _size <= 0 {
		fatalf("tab or space size must be positive")
	}

	if extCSV == "" {
		usage()
		fatalf("--ext is required (comma-separated list without dots)")
	}
	_exts = parseExts(extCSV)

	var files []string
	args := pflag.Args()
	if len(args) > 0 {
		files = expandInputs(args)
	} else if !isInputFromTerminal() {
		// Read file list from stdin.
		rdr := bufio.NewReader(os.Stdin)
		var line string
		// Note: reuse outer 'err' to avoid shadowing.
		for {
			line, err = rdr.ReadString('\n')
			if len(line) > 0 {
				files = append(files, strings.TrimSpace(line))
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				fatalf("read stdin: %v", err)
			}
		}
		files = expandInputs(files)
	} else {
		// Fall back to the current directory, honoring gitignore.
		files, err = discoverFiles(".")
		if err != nil {
			fatalf("discover files: %v", err)
		}
	}

	var hadViolations bool
	var ok bool
	for _, f := range files {
		// Skip files that don't match extension filters early.
		if !shouldProcess(f) {
			continue
		}

		// Process file.
		ok, err = processFile(f)
		if err != nil {
			fatalf("%s: %v", f, err)
		}
		if !ok {
			hadViolations = true
		}
	}

	if _check && hadViolations {
		os.Exit(1)
	}
}

// parseExts parses a comma-separated list of extensions, normalizing them to lowercase without dots.
func parseExts(csv string) map[string]struct{} {
	out := make(map[string]struct{})
	if csv == "" {
		return out
	}
	for e := range strings.SplitSeq(csv, ",") {
		e = strings.TrimSpace(e)
		e = strings.TrimPrefix(e, ".")
		if e == "" {
			continue
		}
		out[strings.ToLower(e)] = struct{}{}
	}
	return out
}

// shouldProcess returns true if the path matches the extension filter (or no filter is set).
func shouldProcess(path string) bool {
	if len(_exts) == 0 {
		return true
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	if ext == "" {
		return false
	}
	_, ok := _exts[ext]
	return ok
}

// processFile applies indentation conversion to a single file, or prints violations in check mode.
// It returns ok=true if the file is compliant (or was successfully modified when not in check mode).
func processFile(path string) (ok bool, err error) {
	b, rerr := os.ReadFile(path)
	if rerr != nil {
		return false, fmt.Errorf("read file: %w", rerr)
	}
	out, changed := indent.ConvertBuffer(b, _mode, _size)
	if _check {
		if !changed {
			if _verbose {
				fmt.Println(path)
			}
			return true, nil
		}
		// Find and report violating lines.
		lines := strings.Split(string(b), "\n")
		for i, line := range lines {
			if i == len(lines)-1 && len(b) > 0 && b[len(b)-1] != '\n' && line == "" {
				// Trailing empty from Split; skip if due to missing newline.
				continue
			}
			beforeTabs, beforeSpaces := indent.AnalyzeLeading([]byte(line))
			converted, _ := indent.ConvertLeading([]byte(line), _mode, _size)
			if string(converted) != line {
				var parts []string
				if beforeTabs > 0 {
					if beforeTabs == 1 {
						parts = append(parts, "1 tab")
					} else {
						parts = append(parts, fmt.Sprintf("%d tabs", beforeTabs))
					}
				}
				if beforeSpaces > 0 {
					if beforeSpaces == 1 {
						parts = append(parts, "1 space")
					} else {
						parts = append(parts, fmt.Sprintf("%d spaces", beforeSpaces))
					}
				}
				desc := "0"
				if len(parts) > 0 {
					desc = strings.Join(parts, ", ")
				}
				fmt.Printf("%s:%d: %s\n", path, i+1, desc)
			}
		}
		if _verbose {
			fmt.Println(path)
		}
		return false, nil
	}

	if !changed {
		if _verbose {
			fmt.Println(path)
		}
		return true, nil
	}
	werr := os.WriteFile(path, out, 0o666)
	if werr != nil {
		return false, fmt.Errorf("write file: %w", werr)
	}
	if _verbose {
		fmt.Println(path)
	}
	return true, nil
}

// fatalf prints an error message and exits with status 2.
func fatalf(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}

// discoverFiles returns the files under root that git does not ignore and that match the extension filter.
//
// Inside a work tree the listing comes from git itself, so the full standard exclude chain applies:
// per-directory .gitignore files, the repository's info/exclude, and core.excludesfile. Ignored
// directories and nested repositories are never descended into, which keeps the cost proportional to
// the files of interest rather than to everything on disk. Outside a work tree root is walked directly
// and nothing is excluded.
func discoverFiles(root string) (files []string, err error) { // nolint:nonamedreturns
	paths, listed := gitListFiles(root)
	if !listed {
		paths, err = walkFiles(root)
		if err != nil {
			return nil, err
		}
	}
	for _, path := range paths {
		if shouldProcess(path) {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return files, nil
}

// gitListFiles lists the files under dir that git tracks, plus those that are untracked without being
// ignored, as paths relative to the working directory. listed is false when dir lies outside a work
// tree or git cannot be run, leaving the caller to walk dir unfiltered.
func gitListFiles(dir string) (files []string, listed bool) { // nolint:nonamedreturns
	// --cached covers tracked files, --others adds untracked ones, and --exclude-standard narrows
	// those to the ones git would not ignore. Note that --exclude-standard does not filter --cached:
	// a tracked file stays listed even when a pattern matches it, which is what a formatter wants.
	cmd := exec.Command("git", "-C", dir,
		"ls-files", "--cached", "--others", "--exclude-standard", "-z")
	out, err := cmd.Output()
	if err != nil {
		// Status 128 is git's generic fatal status, which covers the unremarkable case of dir
		// sitting outside any work tree. Every other failure — git missing from PATH above all —
		// silently costs the caller ignore filtering, so it is worth a word.
		exitErr, isExit := errors.AsType[*exec.ExitError](err)
		if !isExit || exitErr.ExitCode() != 128 {
			fmt.Fprintf(os.Stderr, "warning: git ls-files %s: %v; proceeding without ignore filtering\n", dir, err)
		}
		return nil, false
	}
	// Entries are NUL-terminated rather than separated, so the final split element is empty.
	for path := range strings.SplitSeq(string(out), "\x00") {
		if path == "" {
			continue
		}
		path = filepath.Join(dir, path)
		// The index names entries that cannot be read as files: those deleted from the work
		// tree but not yet staged, gitlinks standing in for nested repositories, and symlinks
		// to nowhere. Dropping them here leaves a read failure downstream a genuine error,
		// so that a mistyped path argument still fails loudly.
		info, serr := os.Stat(path)
		if serr != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, path)
	}
	return files, true
}

// walkFiles returns every file under root, descending into all but git metadata directories. It
// applies no ignore rules, and serves as the fallback for trees git declines to list.
func walkFiles(root string) (files []string, err error) { // nolint:nonamedreturns
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if d.Name() == _gitDir {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// isInputFromTerminal reports whether stdin is a terminal device.
func isInputFromTerminal() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
}

// expandInputs expands directories in the input list to their non-ignored contents. Files named
// directly are passed through untouched, so an explicit argument is honored even when git ignores it.
func expandInputs(inputs []string) []string {
	var out []string
	for _, p := range inputs {
		var info fs.FileInfo
		var err error
		info, err = os.Stat(p)
		if err == nil && info.IsDir() {
			var sub []string
			sub, err = discoverFiles(p)
			if err == nil {
				out = append(out, sub...)
			}
			continue
		}
		out = append(out, p)
	}
	return out
}

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-git/go-billy/v5/osfs"
	gitignore "github.com/go-git/go-git/v5/plumbing/format/gitignore"
	"github.com/mattn/go-isatty"
	"github.com/spf13/pflag"

	"github.com/zmwangx/enforce-tabs-spaces/internal/indent"
)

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
	fmt.Fprintln(os.Stderr, "  • Directories passed as arguments are walked recursively, and files ignored by git are skipped.")
	fmt.Fprintln(os.Stderr, "  • If no files are provided via args or stdin, the current directory is walked with gitignore filtering.")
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
		// Walk current directory, honoring gitignore.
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

// discoverFiles walks the given root, returning files that are not ignored by git and match the extension filter.
func discoverFiles(root string) (files []string, err error) { // nolint:nonamedreturns
	// Load gitignore patterns using go-git's loader over a billy filesystem.
	var matcher gitignore.Matcher
	fsys := osfs.New(".")
	var ps []gitignore.Pattern
	ps, err = gitignore.ReadPatterns(fsys, nil)
	if err != nil {
		matcher = gitignore.NewMatcher(nil)
	} else {
		matcher = gitignore.NewMatcher(ps)
	}

	var paths []string
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if path == ".git" || strings.HasPrefix(path, ".git/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// Check directory via matcher; if excluded, skip.
			if isIgnored(matcher, path, true) {
				return filepath.SkipDir
			}
			return nil
		}
		if isIgnored(matcher, path, false) {
			return nil
		}
		if shouldProcess(path) {
			paths = append(paths, path)
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.Strings(paths)
	return paths, nil
}

// isIgnored checks whether a path is ignored by the gitignore matcher.
func isIgnored(m gitignore.Matcher, path string, isDir bool) bool {
	if m == nil {
		return false
	}
	parts := strings.Split(path, string(filepath.Separator))
	return m.Match(parts, isDir)
}

// isInputFromTerminal reports whether stdin is a terminal device.
func isInputFromTerminal() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
}

// expandInputs expands directories in the input list by walking contents honoring gitignore.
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

// Package walk finds the source files of a service and runs work on them
// with bounded parallelism.
package walk

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

const gitDir = ".git"

// Options say which files of Root to find.
type Options struct {
	// Root is the directory to walk.
	Root string
	// Base is the directory of the configuration. The .gitignore files from
	// Base down to Root apply, and Ignore globs match paths relative to it.
	Base string
	// Ignore are the globs of paths to leave out.
	Ignore []string
	// Extensions are the file extensions to keep, dot included.
	Extensions []string
}

type walker struct {
	options Options
}

// Files returns the paths, relative to Root and slash separated, of the files
// with a wanted extension that neither a .gitignore nor an ignore glob leaves
// out. They are sorted, so the same tree always gives the same list.
// Symbolic links are not followed.
func Files(options Options) ([]string, error) {
	patterns, err := ancestorPatterns(options.Base, options.Root)
	if err != nil {
		return nil, err
	}

	w := walker{options: options}

	files, err := w.directory(options.Root, patterns)
	if err != nil {
		return nil, err
	}

	slices.Sort(files)

	return files, nil
}

// ancestorPatterns reads the .gitignore files of the directories above root,
// from base down, which apply to everything below them.
func ancestorPatterns(base, root string) ([]gitignore.Pattern, error) {
	relative, err := filepath.Rel(base, root)
	if err != nil {
		return nil, fmt.Errorf("locating %s from %s: %w", root, base, err)
	}

	var patterns []gitignore.Pattern

	dir := base

	segments := []string{}
	if relative != "." {
		segments = strings.Split(filepath.ToSlash(relative), "/")
	}

	for i := 0; i <= len(segments); i++ {
		read, err := readGitignore(dir, segments[:i])
		if err != nil {
			return nil, err
		}

		patterns = append(patterns, read...)

		if i < len(segments) {
			dir = filepath.Join(dir, segments[i])
		}
	}

	return patterns, nil
}

func readGitignore(dir string, domain []string) ([]gitignore.Pattern, error) {
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, ".gitignore")))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("reading the .gitignore of %s: %w", dir, err)
	}

	var patterns []gitignore.Pattern

	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		patterns = append(patterns, gitignore.ParsePattern(line, domain))
	}

	return patterns, nil
}

func (w walker) directory(
	dir string,
	inherited []gitignore.Pattern,
) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}

	patterns := inherited

	if dir != w.options.Root {
		own, err := readGitignore(dir, w.segments(dir))
		if err != nil {
			return nil, err
		}

		patterns = append(slices.Clone(inherited), own...)
	}

	matcher := gitignore.NewMatcher(patterns)

	var files []string

	for _, entry := range entries {
		found, err := w.entry(dir, entry, matcher, patterns)
		if err != nil {
			return nil, err
		}

		files = append(files, found...)
	}

	return files, nil
}

func (w walker) entry(
	dir string,
	entry fs.DirEntry,
	matcher gitignore.Matcher,
	patterns []gitignore.Pattern,
) ([]string, error) {
	path := filepath.Join(dir, entry.Name())

	if entry.Name() == gitDir || entry.Type()&fs.ModeSymlink != 0 {
		return nil, nil
	}

	segments := w.segments(path)
	if matcher.Match(segments, entry.IsDir()) || w.ignored(segments) {
		return nil, nil
	}

	if entry.IsDir() {
		return w.directory(path, patterns)
	}

	if !slices.Contains(w.options.Extensions, filepath.Ext(path)) {
		return nil, nil
	}

	relative, err := filepath.Rel(w.options.Root, path)
	if err != nil {
		return nil, fmt.Errorf("locating %s: %w", path, err)
	}

	return []string{filepath.ToSlash(relative)}, nil
}

// segments is the path relative to the configuration directory.
func (w walker) segments(path string) []string {
	relative, err := filepath.Rel(w.options.Base, path)
	if err != nil || relative == "." {
		return nil
	}

	return strings.Split(filepath.ToSlash(relative), "/")
}

func (w walker) ignored(segments []string) bool {
	path := strings.Join(segments, "/")

	return slices.ContainsFunc(w.options.Ignore, func(glob string) bool {
		matched, err := doublestar.Match(glob, path)

		return err == nil && matched
	})
}

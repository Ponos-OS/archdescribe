package config

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

const maxTypos = 2

func validGlob(glob string) bool {
	return doublestar.ValidatePattern(glob)
}

func inside(child, parent string) bool {
	relative, err := filepath.Rel(parent, child)

	return err == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func overlap(a, b located) bool {
	return inside(a.absolute, b.absolute) || inside(b.absolute, a.absolute)
}

func (r *reader) checkLayout(roots, outputDirs []located) {
	for i, root := range roots {
		for _, other := range roots[:i] {
			if overlap(root, other) {
				r.addf(
					root.node,
					"%s %q overlaps %s %q: a service root must not be inside another",
					root.path,
					root.written,
					other.path,
					other.written,
				)
			}
		}
	}

	for i, dir := range outputDirs {
		r.checkOutputDir(dir, roots, outputDirs[:i])
	}
}

func (r *reader) checkOutputDir(dir located, roots, earlier []located) {
	for _, root := range roots {
		if inside(dir.absolute, root.absolute) {
			r.addf(
				dir.node,
				"%s %q is inside %s %q, which is read by extract",
				dir.path, dir.written, root.path, root.written,
			)
		}
	}

	for _, other := range earlier {
		if overlap(dir, other) {
			r.addf(
				dir.node,
				"%s %q overlaps %s %q: outputs must not share a directory",
				dir.path, dir.written, other.path, other.written,
			)
		}
	}
}

// suggestion names the sibling directory that is one or two typos away.
func suggestion(written, absolute string) string {
	entries, err := os.ReadDir(filepath.Dir(absolute))
	if err != nil {
		return ""
	}

	wanted := filepath.Base(absolute)
	best, bestDistance := "", maxTypos+1

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		if distance := editDistance(
			wanted,
			entry.Name(),
		); distance < bestDistance {
			best, bestDistance = entry.Name(), distance
		}
	}

	if best == "" {
		return ""
	}

	return " (did you mean " + `"` + path.Join(
		path.Dir(written),
		best,
	) + `"` + "?)"
}

func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}

	for i := 1; i <= len(a); i++ {
		current := make([]int, len(b)+1)
		current[0] = i

		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}

			current[j] = min(
				previous[j]+1,
				current[j-1]+1,
				previous[j-1]+cost,
			)
		}

		previous = current
	}

	return previous[len(b)]
}

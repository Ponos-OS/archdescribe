package check

import (
	"slices"
	"strings"
)

// maxTypo is how many letters a name may differ in to be suggested.
const maxTypo = 2

// suggestion is "; did you mean ...?" for the candidate closest to name, or
// nothing when none is close.
func suggestion(name string, candidates []string) string {
	sorted := slices.Clone(candidates)
	slices.Sort(sorted)

	best, nearest := "", maxTypo+1

	for _, candidate := range sorted {
		if distance := editDistance(name, candidate); distance < nearest {
			best, nearest = candidate, distance
		}
	}

	if best == "" {
		return ""
	}

	return `; did you mean "` + best + `"?`
}

// editDistance is the number of single-letter changes from one name to the
// other. Case matters, so two queues that differ only in case are two queues.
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
				previous[j]+1, current[j-1]+1, previous[j-1]+cost,
			)
		}

		previous = current
	}

	return previous[len(b)]
}

func normalized(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

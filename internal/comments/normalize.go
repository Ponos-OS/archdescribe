package comments

import "strings"

// collapse trims a value and reduces every run of whitespace, line breaks
// included, to one space.
func collapse(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// tidy makes the Markdown of a comment the same however it was spaced: trailing
// spaces off, no blank line at the start or the end, and a run of blank lines
// reduced to one.
func tidy(lines []string) string {
	var kept []string

	blank := false

	for _, raw := range lines {
		text := strings.TrimRight(raw, " \t\r")

		if text == "" {
			blank = len(kept) > 0

			continue
		}

		if blank {
			kept = append(kept, "")
		}

		blank = false

		kept = append(kept, text)
	}

	return strings.Join(kept, "\n")
}

package python

import "strings"

// commentContent is what a comment says: the marker, and the one space after
// it, taken off, and the trailing spaces.
func commentContent(text string) string {
	text = strings.TrimPrefix(text, "#")
	text = strings.TrimPrefix(text, " ")

	return strings.TrimRight(text, " \t\r")
}

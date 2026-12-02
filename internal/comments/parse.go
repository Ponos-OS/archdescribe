// Package comments reads the archdescribe comments of a source file: the tags
// that say what the code does to other systems and where a flow starts. It
// works on what a language's parser extracted (the content of each comment
// and the lines of the symbols and calls), so it knows no language.
package comments

import (
	"strings"
	"unicode"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	prefix       = "archdescribe"
	openMarker   = "<" + prefix + ":"
	closeMarker  = "</" + prefix + ":"
	selfClosing  = "/>"
	tagEnd       = ">"
	attributeSep = "="
)

// Problem is something wrong with a comment.
type Problem struct {
	File    string
	Line    int
	Message string
}

// line is one line of a block of comments.
type line struct {
	number  int
	content string
}

// block is comment lines on consecutive lines of the file.
type block struct {
	lines []line
}

func (b block) first() int { return b.lines[0].number }

func (b block) last() int { return b.lines[len(b.lines)-1].number }

// blocks groups the comments of a file that are on consecutive lines.
func blocks(comments []model.RawComment) []block {
	var found []block

	for _, comment := range comments {
		next := line{number: comment.Line, content: comment.Content}

		if count := len(found); count > 0 &&
			found[count-1].last() == comment.Line-1 {
			found[count-1].lines = append(found[count-1].lines, next)

			continue
		}

		found = append(found, block{lines: []line{next}})
	}

	return found
}

// token is a tag of a block: an opening tag, a closing tag or a tag that is
// both.
type token struct {
	name       string
	attributes []attribute
	closing    bool
	self       bool
	first      int
	last       int
}

type attribute struct {
	name  string
	value string
}

// tokens finds the tags of a block, and reports the ones that are malformed.
// A tag starts a line (after the space) and ends at the > that follows, which
// may be on a later line.
func tokens(file string, b block) ([]token, []Problem) {
	var (
		found    []token
		problems []Problem
	)

	for index := 0; index < len(b.lines); index++ {
		trimmed := strings.TrimSpace(b.lines[index].content)
		if !strings.HasPrefix(trimmed, openMarker) &&
			!strings.HasPrefix(trimmed, closeMarker) {
			continue
		}

		text, end := tagText(b, index)

		parsed, err := parseTag(text)
		if err != "" {
			problems = append(problems, Problem{
				File: file, Line: b.lines[index].number, Message: err,
			})
		} else {
			parsed.first = b.lines[index].number
			parsed.last = b.lines[end].number
			found = append(found, parsed)
		}

		index = end
	}

	return found, problems
}

// tagText joins the lines of a tag, from the one it starts on to the first
// one that holds a > outside quotes.
func tagText(b block, start int) (string, int) {
	var text strings.Builder

	var quote rune

	for index := start; index < len(b.lines); index++ {
		text.WriteString(strings.TrimSpace(b.lines[index].content))
		text.WriteByte(' ')

		for _, char := range b.lines[index].content {
			switch {
			case quote != 0:
				if char == quote {
					quote = 0
				}
			case char == '"' || char == '\'':
				quote = char
			case char == '>':
				return text.String(), index
			}
		}
	}

	return text.String(), len(b.lines) - 1
}

// parseTag reads <archdescribe:name key="value" ... > and its closing and
// self-closing forms.
func parseTag(text string) (token, string) {
	text = strings.TrimSpace(text)

	parsed := token{}

	switch {
	case strings.HasPrefix(text, closeMarker):
		parsed.closing = true
		text = strings.TrimPrefix(text, closeMarker)
	default:
		text = strings.TrimPrefix(text, openMarker)
	}

	end := strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || r == '>' || r == '/'
	})
	if end <= 0 {
		return token{}, "the tag has no name"
	}

	parsed.name, text = text[:end], text[end:]

	return readAttributes(parsed, text)
}

func readAttributes(parsed token, text string) (token, string) {
	for {
		text = strings.TrimLeftFunc(text, unicode.IsSpace)

		switch {
		case strings.HasPrefix(text, selfClosing):
			parsed.self = true

			return parsed, ""
		case strings.HasPrefix(text, tagEnd):
			return parsed, ""
		case text == "":
			return token{}, "the tag is not closed with >"
		}

		found, rest, err := readAttribute(text)
		if err != "" {
			return token{}, err
		}

		parsed.attributes = append(parsed.attributes, found)
		text = rest
	}
}

func readAttribute(text string) (attribute, string, string) {
	end := strings.IndexAny(text, attributeSep+" \t>")
	if end <= 0 || text[end] != attributeSep[0] {
		return attribute{}, "", "an attribute is written name=\"value\""
	}

	name := text[:end]
	text = text[end+1:]

	if text == "" || (text[0] != '"' && text[0] != '\'') {
		return attribute{}, "", "the value of " + name + " is not quoted"
	}

	closing := strings.IndexByte(text[1:], text[0])
	if closing < 0 {
		return attribute{}, "", "the value of " + name + " is not closed"
	}

	return attribute{
		name:  name,
		value: text[1 : closing+1],
	}, text[closing+2:], ""
}

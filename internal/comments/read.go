package comments

import (
	"slices"
	"sort"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Declared is what the comments of one file say.
type Declared struct {
	Comments    []model.Comment
	Operations  []model.Operation
	EntryPoints []model.EntryPoint
	Problems    []Problem
}

// open is a tag waiting for its closing tag.
type open struct {
	tag   token
	block block
	body  []string
}

type reader struct {
	file      model.SourceFile
	codeLines []int
	stack     []open
	declared  Declared
}

// Read finds the tags in the comments of a file, binds each to the code it is
// about and derives from them the operations and the entry points they
// declare. Everything wrong is returned as a problem with its line.
func Read(file model.SourceFile) Declared {
	found := &reader{file: file, codeLines: codeLines(file)}

	for _, group := range blocks(file.Comments) {
		found.read(group)
	}

	for _, left := range found.stack {
		found.problem(
			left.tag.first,
			"<"+prefix+":"+left.tag.name+"> is never closed",
		)
	}

	sort.SliceStable(found.declared.Comments, func(i, j int) bool {
		return found.declared.Comments[i].Location.Line <
			found.declared.Comments[j].Location.Line
	})

	return found.declared
}

func (r *reader) problem(line int, message string) {
	r.declared.Problems = append(r.declared.Problems, Problem{
		File: r.file.Path, Line: line, Message: message,
	})
}

func (r *reader) read(group block) {
	found, problems := tokens(r.file.Path, group)
	r.declared.Problems = append(r.declared.Problems, problems...)

	for index, tag := range found {
		switch {
		case tag.self:
			r.add(tag, nil, r.below(group, tag))
		case !tag.closing:
			r.stack = append(r.stack, open{
				tag:   tag,
				block: group,
				body:  bodyAfter(group, found, index),
			})
		default:
			r.close(group, tag)
		}
	}
}

// bodyAfter is the comment lines under a tag, up to the next tag.
func bodyAfter(group block, found []token, index int) []string {
	end := group.last() + 1
	if index+1 < len(found) {
		end = found[index+1].first
	}

	var body []string

	for _, text := range group.lines {
		if text.number > found[index].last && text.number < end {
			body = append(body, text.content)
		}
	}

	return body
}

func (r *reader) close(group block, tag token) {
	if len(r.stack) == 0 || r.stack[len(r.stack)-1].tag.name != tag.name {
		r.problem(
			tag.first,
			"</"+prefix+":"+tag.name+"> closes nothing that is open",
		)

		return
	}

	opened := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]

	if opened.block.first() == group.first() {
		r.add(opened.tag, opened.body, r.below(group, opened.tag))

		return
	}

	r.add(opened.tag, opened.body, r.between(opened, tag))
}

// below is the code right under a block of comments: the function that
// starts there, or the statement.
func (r *reader) below(group block, tag token) model.Span {
	covers, found := r.codeAfter(group.last())
	if !found {
		r.problem(
			tag.first,
			"<"+prefix+":"+tag.name+"> covers no code: nothing follows it",
		)
	}

	return covers
}

// between is the code from the comments of an opening tag to a closing tag
// written after code; both must be in the same function.
func (r *reader) between(opened open, closing token) model.Span {
	from, to := opened.block.last()+1, closing.first-1

	if r.enclosing(opened.tag.first) != r.enclosing(closing.first) {
		r.problem(
			closing.first,
			"<"+prefix+":"+closing.name+"> opened on line "+
				itoa(opened.tag.first)+" is closed in another function",
		)

		return model.Span{}
	}

	if !slices.ContainsFunc(r.codeLines, func(code int) bool {
		return code >= from && code <= to
	}) {
		r.problem(
			opened.tag.first,
			"<"+prefix+":"+opened.tag.name+"> covers no code",
		)

		return model.Span{}
	}

	return model.Span{From: from, To: to}
}

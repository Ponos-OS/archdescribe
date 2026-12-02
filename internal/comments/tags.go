package comments

import (
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	tagFlow   = "flow"
	tagStep   = "step"
	tagWhen   = "when"
	tagDoes   = "does"
	tagIgnore = "ignore"
	tagEntry  = "entry"

	kindHTTP = "http"

	attrTitle   = "title"
	attrVia     = "via"
	attrPayload = "payload"
)

// entryKinds are what an entry comment can be started by, and what the entry
// point shows for each (its method).
func entryKinds() map[string]string {
	return map[string]string{
		kindHTTP:   "",
		"message":  "CONSUME",
		"schedule": "SCHEDULE",
		"command":  "RUN",
	}
}

// allowed are the attributes each tag takes besides the kind of a does and the
// start of an entry.
func allowed() map[string][]string {
	return map[string][]string{
		tagFlow:   {attrTitle},
		tagStep:   {attrTitle},
		tagWhen:   {attrTitle},
		tagIgnore: {},
		tagDoes:   {attrVia, attrPayload},
		tagEntry:  {attrTitle},
	}
}

func operationKinds() []string {
	kinds := make([]string, 0, len(model.OperationKinds()))
	for _, kind := range model.OperationKinds() {
		kinds = append(kinds, string(kind))
	}

	return kinds
}

// add checks a tag, and when it is valid keeps it, with what it declares.
func (r *reader) add(tag token, body []string, covers model.Span) {
	if covers == (model.Span{}) {
		return
	}

	attributes, problems := r.attributes(tag)
	problems = append(problems, r.validate(tag, attributes, covers)...)

	for _, message := range problems {
		r.problem(tag.first, message)
	}

	if len(problems) > 0 {
		return
	}

	comment := model.Comment{
		Tag:        tag.name,
		Attributes: attributes,
		Body:       tidy(body),
		In:         r.enclosing(tag.first),
		Covers:     covers,
		Location:   model.Location{File: r.file.Path, Line: tag.first},
	}
	r.declared.Comments = append(r.declared.Comments, comment)

	switch tag.name {
	case tagDoes:
		r.declared.Operations = append(
			r.declared.Operations,
			r.operation(comment),
		)
	case tagEntry:
		r.declared.EntryPoints = append(
			r.declared.EntryPoints,
			r.entryPoint(comment),
		)
	}
}

// attributes reads the attributes of a tag with their values tidied.
func (*reader) attributes(tag token) (map[string]string, []string) {
	found := map[string]string{}

	var problems []string

	for _, attribute := range tag.attributes {
		if _, seen := found[attribute.name]; seen {
			problems = append(problems, attribute.name+" is written twice")

			continue
		}

		value := collapse(attribute.value)
		if value == "" {
			problems = append(problems, attribute.name+" is empty")

			continue
		}

		found[attribute.name] = value
	}

	return found, problems
}

func (r *reader) validate(
	tag token,
	attributes map[string]string,
	covers model.Span,
) []string {
	accepted, known := allowed()[tag.name]
	if !known {
		return []string{
			"<" + prefix + ":" + tag.name + "> is not a tag; the tags are " +
				"flow, step, when, does, ignore and entry",
		}
	}

	var problems []string

	switch tag.name {
	case tagDoes:
		accepted = append(slices.Clone(accepted), operationKinds()...)
		problems = r.validateDoes(attributes, covers)
	case tagEntry:
		accepted = append(slices.Clone(accepted), keys(entryKinds())...)
		problems = r.validateEntry(attributes, covers)
	case tagFlow:
		problems = r.requireFunction(tag.name, covers)
	}

	for name := range attributes {
		if len(problems) == 0 && !slices.Contains(accepted, name) {
			problems = append(
				problems,
				name+" is not an attribute of "+tag.name+
					"; it takes "+strings.Join(accepted, ", "),
			)
		}
	}

	slices.Sort(problems)

	return problems
}

func keys(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}

// only returns the attributes of a tag that are one of names.
func only(attributes map[string]string, names []string) []string {
	var found []string

	for _, name := range names {
		if _, present := attributes[name]; present {
			found = append(found, name)
		}
	}

	return found
}

func (r *reader) requireFunction(tag string, covers model.Span) []string {
	symbol, found := r.symbol(covers.Symbol)
	if !found || symbol.Kind == model.Class {
		return []string{tag + " has to be above a function"}
	}

	return nil
}

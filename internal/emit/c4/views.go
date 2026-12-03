package c4

import "github.com/kasir-barati/archdescribe/internal/model"

const callerID = "caller"

// View is one dynamic view: the flow of one entry point.
type View struct {
	ID          string
	Title       string
	Description string
	Steps       []Step
}

// Step is one arrow of a View, between two element ids.
type Step struct {
	From  string
	To    string
	Label string
	// NavigateTo is the view of the flow the step leads into.
	NavigateTo string
}

// buildViews draws the entry points that are worth reading: a message, a
// schedule or a command, a flow that crosses into another system, or a flow
// that a flow comment above the handler names. The other HTTP routes stay in
// the extracted files.
func buildViews(extracted model.Extracted) []View {
	var views []View

	for _, service := range extracted.Services {
		for _, ep := range service.EntryPoints {
			title, marked := flowTitle(service, ep)
			if marked || crossesBoundary(service, ep) {
				views = append(views, buildView(service, ep, title))
			}
		}
	}

	return withReachableLinks(views)
}

// withReachableLinks removes the navigation to a view that is not drawn.
func withReachableLinks(views []View) []View {
	drawn := map[string]bool{}
	for _, view := range views {
		drawn[view.ID] = true
	}

	for _, view := range views {
		for i, step := range view.Steps {
			if !drawn[step.NavigateTo] {
				view.Steps[i].NavigateTo = ""
			}
		}
	}

	return views
}

// flowTitle is the title of the flow comment above the handler of an entry
// point; marked is false when there is none.
func flowTitle(service model.Service, ep model.EntryPoint) (string, bool) {
	for _, comment := range service.Comments {
		if comment.Tag == "flow" &&
			comment.Location.File == ep.Location.File &&
			comment.Covers.Symbol == ep.Handler {
			return comment.Attributes["title"], true
		}
	}

	return "", false
}

// crossesBoundary tells whether an entry point is started from outside the
// HTTP API, or its flow reaches a broker, an external system or another flow,
// rather than only a database or a cache.
func crossesBoundary(service model.Service, ep model.EntryPoint) bool {
	if ep.Kind != "" && ep.Kind != model.HTTP {
		return true
	}

	for _, flow := range service.Flows {
		if flow.EntryPoint != ep.ID {
			continue
		}

		for _, op := range withSystem(flow.Operations) {
			if op.Link != nil || systemKind(op.Kind) != "database" &&
				systemKind(op.Kind) != "cache" {
				return true
			}
		}
	}

	return false
}

func buildView(service model.Service, ep model.EntryPoint, title string) View {
	serviceID := elementID(service.Name)
	entry := ep.Method + " " + ep.Path

	if title == "" {
		title = entry
	}

	view := View{
		ID:          viewID(service.Name, ep.ID),
		Title:       title,
		Description: ep.Summary,
		Steps:       []Step{{From: callerID, To: serviceID, Label: entry}},
	}

	for _, flow := range service.Flows {
		if flow.EntryPoint != ep.ID {
			continue
		}

		for _, op := range withSystem(flow.Operations) {
			view.Steps = append(view.Steps, buildStep(serviceID, op))
		}
	}

	return view
}

func buildStep(serviceID string, op model.Operation) Step {
	step := Step{
		From:  serviceID,
		To:    elementID(op.System),
		Label: stepLabel(op),
	}

	if op.Kind == model.BrokerConsume {
		step.From, step.To = step.To, step.From
	}

	if op.Link != nil {
		step.NavigateTo = viewID(op.Link.Service, op.Link.EntryPoint)
	}

	return step
}

func viewID(service, entryPoint string) string {
	return elementID(service) + "_" + elementID(entryPoint)
}

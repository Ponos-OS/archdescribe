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

func buildViews(extracted model.Extracted) []View {
	var views []View

	for _, service := range extracted.Services {
		for _, ep := range service.EntryPoints {
			views = append(views, buildView(service, ep))
		}
	}

	return views
}

func buildView(service model.Service, ep model.EntryPoint) View {
	serviceID := elementID(service.Name)
	entry := ep.Method + " " + ep.Path

	view := View{
		ID:          viewID(service.Name, ep.ID),
		Title:       entry,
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

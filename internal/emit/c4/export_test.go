package c4

import "github.com/kasir-barati/archdescribe/internal/model"

// The functions below expose internals to the tests in package c4_test only.

func BuildViews(extracted model.Extracted) []View {
	return buildViews(extracted)
}

func Verbs() map[model.OperationKind]string {
	return verbs()
}

func StepLabel(op model.Operation) string {
	return stepLabel(op)
}

func RenderViews(views []View) string {
	return renderViews(views)
}

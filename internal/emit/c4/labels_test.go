package c4_test

import (
	"testing"

	"github.com/kasir-barati/archdescribe/internal/emit/c4"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestEveryOperationKindHasAVerb(t *testing.T) {
	for _, kind := range model.OperationKinds() {
		if c4.Verbs()[kind] == "" {
			t.Errorf("operation kind %q has no verb in labels.go", kind)
		}
	}
}

func TestStepLabelMarksDeclaredOperations(t *testing.T) {
	op := model.Operation{
		Kind:   model.HTTPCall,
		Target: "https://api.stripe.com/v1/charges",
		Origin: model.Declared,
	}

	got := c4.StepLabel(op)

	if want := "CALL https://api.stripe.com/v1/charges (declared)"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

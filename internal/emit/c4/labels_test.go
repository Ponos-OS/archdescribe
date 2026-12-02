package c4

import (
	"testing"

	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestEveryOperationKindHasAVerb(t *testing.T) {
	for _, kind := range model.OperationKinds() {
		if verbs()[kind] == "" {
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

	got := stepLabel(op)

	if want := "CALL https://api.stripe.com/v1/charges (declared)"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

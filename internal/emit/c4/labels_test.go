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

func TestStepLabelPutsTheConditionBeforeTheVerb(t *testing.T) {
	op := model.Operation{
		Kind:   model.HTTPCall,
		Target: "https://api.stripe.com/v1/charges",
		When:   "payment is card",
	}

	got := c4.StepLabel(op)

	want := "[payment is card] CALL https://api.stripe.com/v1/charges"
	if got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

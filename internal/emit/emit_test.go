package emit_test

import (
	"slices"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/emit"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type format string

func (f format) Format() string { return string(f) }

func (format) Prepare(map[string]any) (emit.Writer, []emit.OptionError) {
	return nil, nil
}

func TestRegistryListsItsFormatsSortedAndLooksOneUp(t *testing.T) {
	registry := emit.NewRegistry(format("mermaid"), format("c4"))

	got := registry.Formats()
	_, found := registry.Lookup("c4")
	_, missing := registry.Lookup("c5")

	if !slices.Equal(got, []string{"c4", "mermaid"}) || !found || missing {
		t.Errorf("formats = %v, found = %v, missing = %v", got, found, missing)
	}
}

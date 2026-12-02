package lang_test

import (
	"slices"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/lang"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type language string

func (l language) Language() string   { return string(l) }
func (language) Extensions() []string { return nil }
func (language) Parse(string, []byte) (model.SourceFile, error) {
	return model.SourceFile{}, nil
}

func TestRegistryListsItsLanguagesSortedAndLooksOneUp(t *testing.T) {
	registry := lang.NewRegistry(language("typescript"), language("python"))

	got := registry.Languages()
	_, found := registry.Lookup("python")
	_, missing := registry.Lookup("cobol")

	if !slices.Equal(got, []string{"python", "typescript"}) || !found ||
		missing {
		t.Errorf(
			"languages = %v, found = %v, missing = %v",
			got,
			found,
			missing,
		)
	}
}

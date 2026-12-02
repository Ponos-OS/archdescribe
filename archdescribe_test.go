package archdescribe_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe"
	"github.com/kasir-barati/archdescribe/internal/emit"
	"github.com/kasir-barati/archdescribe/internal/emit/c4"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

const configFile = `version: 1
services:
  - name: orders-api
    root: orders-api
    language: python
extraction:
  dir: extracted
outputs:
  - format: c4
    dir: out/first
    options:
      project: shop
  - format: c4
    dir: out/second
    options:
      project: shop-copy
`

func tool() archdescribe.Tool {
	return archdescribe.Tool{
		Emitters:  emit.NewRegistry(c4.Emitter{}),
		Languages: []string{"python"},
	}
}

func project(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orders-api"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "extracted"), 0o750); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"archdescribe.yaml":         configFile,
		"extracted/index.json":      `{"archdescribeVersion": "0.1.0", "services": [{"name": "orders-api", "file": "orders-api.json"}]}`,
		"extracted/orders-api.json": `{"archdescribeVersion": "0.1.0", "name": "orders-api", "language": "python", "entryPoints": [], "operations": [], "unresolved": [], "comments": []}`,
	}

	for name, content := range files {
		if err := os.WriteFile(
			filepath.Join(dir, name),
			[]byte(content),
			0o600,
		); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func TestGenerateWritesEveryConfiguredOutput(t *testing.T) {
	dir := project(t)

	err := tool().Generate(filepath.Join(dir, "archdescribe.yaml"), "")
	if err != nil {
		t.Fatal(err)
	}

	for _, output := range []string{"out/first", "out/second"} {
		if _, err := os.Stat(
			filepath.Join(dir, output, "likec4.config.json"),
		); err != nil {
			t.Errorf("%s was not written: %v", output, err)
		}
	}
}

func TestGenerateWithAFormatThatNoOutputUsesFails(t *testing.T) {
	dir := project(t)

	err := tool().Generate(filepath.Join(dir, "archdescribe.yaml"), "mermaid")

	if err == nil ||
		!strings.Contains(err.Error(), `no output uses the format "mermaid"`) {
		t.Errorf("error = %v", err)
	}
}

func TestGenerateStopsOnAnInvalidConfigurationBeforeReadingAnything(
	t *testing.T,
) {
	dir := project(t)
	invalid := strings.Replace(configFile, "format: c4", "format: c5", 1)

	if err := os.WriteFile(
		filepath.Join(dir, "archdescribe.yaml"),
		[]byte(invalid),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	err := tool().Generate(filepath.Join(dir, "archdescribe.yaml"), "")

	want := `outputs[0].format "c5" is not a known format; known formats: c4`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want one containing %q", err, want)
	}

	if _, statErr := os.Stat(filepath.Join(dir, "out")); statErr == nil {
		t.Error("an output was written for an invalid configuration")
	}
}

func TestExtractAndCheckValidateTheConfigurationFirst(t *testing.T) {
	dir := project(t)
	invalid := strings.Replace(
		configFile,
		"language: python",
		"language: cobol",
		1,
	)

	if err := os.WriteFile(
		filepath.Join(dir, "archdescribe.yaml"),
		[]byte(invalid),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	for name, run := range map[string]func(string) error{
		"extract": tool().Extract,
		"check":   tool().Check,
	} {
		err := run(filepath.Join(dir, "archdescribe.yaml"))

		if err == nil ||
			!strings.Contains(
				err.Error(),
				`services[0].language "cobol" is not a known language`,
			) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

package archdescribe_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe"
	"github.com/kasir-barati/archdescribe/internal/detect"
	"github.com/kasir-barati/archdescribe/internal/detect/fastapi"
	"github.com/kasir-barati/archdescribe/internal/emit"
	"github.com/kasir-barati/archdescribe/internal/emit/c4"
	"github.com/kasir-barati/archdescribe/internal/lang"
	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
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
		Parsers:   lang.NewRegistry(python.New()),
		Detectors: detect.NewRegistry(fastapi.New()),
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

	configPath := filepath.Join(dir, "archdescribe.yaml")
	_, extractErr := tool().Extract(t.Context(), configPath)
	checkErr := tool().Check(configPath)

	for name, err := range map[string]error{"extract": extractErr, "check": checkErr} {
		if err == nil ||
			!strings.Contains(
				err.Error(),
				`services[0].language "cobol" is not a known language`,
			) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func extractedProject(t *testing.T) (string, archdescribe.Report) {
	t.Helper()

	dir := project(t)
	sources := map[string]string{
		"orders-api/routes.py":  "from fastapi import APIRouter, FastAPI\n\nrouter = APIRouter()\napp = FastAPI()\napp.include_router(router, prefix=\"/v1\")\n\n\n@router.post(\"/orders\")\ndef create_order():\n    \"\"\"Places an order.\"\"\"\n    return {}\n",
		"orders-api/broken.py":  "def broken(:\n    pass\n",
		"orders-api/notes.txt":  "not python",
		"orders-api/.gitignore": "ignored.py\n",
		"orders-api/ignored.py": "x = 1\n",
	}

	for name, content := range sources {
		if err := os.WriteFile(
			filepath.Join(dir, name),
			[]byte(content),
			0o600,
		); err != nil {
			t.Fatal(err)
		}
	}

	report, err := tool().Extract(t.Context(), filepath.Join(dir, "archdescribe.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	return dir, report
}

func TestExtractReportsSyntaxErrorsAndReadsTheOtherFiles(t *testing.T) {
	_, report := extractedProject(t)

	if report.Files != 2 {
		t.Errorf("read %d files, want routes.py and broken.py", report.Files)
	}

	want := archdescribe.SyntaxProblem{
		Service: "orders-api",
		File:    "broken.py",
		Line:    1,
		Message: "missing )",
	}
	if len(report.SyntaxErrors) == 0 || report.SyntaxErrors[0] != want {
		t.Errorf(
			"syntax errors = %+v, want first %+v",
			report.SyntaxErrors,
			want,
		)
	}
}

func TestExtractWritesTheFilesOfEveryServiceSortedByPath(t *testing.T) {
	dir, _ := extractedProject(t)

	extracted, err := model.Read(
		filepath.Join(dir, "extracted"),
		archdescribe.Version,
	)
	if err != nil {
		t.Fatal(err)
	}

	files := extracted.Services[0].Files
	if len(files) != 2 || files[0].Path != "broken.py" ||
		files[1].Path != "routes.py" {
		t.Fatalf("files = %+v, want broken.py then routes.py", files)
	}

	if got := files[1].Symbols[0].Decorators[0].Name; got != "router.post" {
		t.Errorf("decorator = %q, want router.post", got)
	}
}

func TestExtractWritesTheEntryPointsTheDetectorsFound(t *testing.T) {
	dir, report := extractedProject(t)

	if report.EntryPoints != 1 {
		t.Errorf("found %d entry points, want 1", report.EntryPoints)
	}

	extracted, err := model.Read(
		filepath.Join(dir, "extracted"),
		archdescribe.Version,
	)
	if err != nil {
		t.Fatal(err)
	}

	want := model.EntryPoint{
		ID:       "POST /v1/orders",
		Kind:     model.HTTP,
		Method:   "POST",
		Path:     "/v1/orders",
		Handler:  "create_order",
		Summary:  "Places an order.",
		Location: model.Location{File: "routes.py", Line: 9},
	}

	got := extracted.Services[0].EntryPoints
	if len(got) != 1 || got[0] != want {
		t.Errorf("entry points = %+v, want %+v", got, want)
	}
}

func TestExtractWithADetectorSwitchedOffFindsNoEntryPoints(t *testing.T) {
	dir := project(t)

	config := configFile + "detectors:\n  disable: [fastapi]\n"
	if err := os.WriteFile(
		filepath.Join(dir, "archdescribe.yaml"), []byte(config), 0o600,
	); err != nil {
		t.Fatal(err)
	}

	source := "from fastapi import FastAPI\n\napp = FastAPI()\n\n\n@app.get(\"/health\")\ndef health():\n    pass\n"
	if err := os.WriteFile(
		filepath.Join(dir, "orders-api", "main.py"), []byte(source), 0o600,
	); err != nil {
		t.Fatal(err)
	}

	report, err := tool().Extract(t.Context(), filepath.Join(dir, "archdescribe.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	if report.EntryPoints != 0 {
		t.Errorf(
			"found %d entry points, want none with fastapi disabled",
			report.EntryPoints,
		)
	}
}

func TestListDetectorsShowsEachOneWithItsOrigin(t *testing.T) {
	dir := project(t)

	config := configFile + `detectors:
  disable: [fastapi]
  rules:
    - name: publisher
      call: shop.queues.Publisher.send
      kind: broker.publish
      target: 0
`
	path := filepath.Join(dir, "archdescribe.yaml")

	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := tool().ListDetectors(path)
	if err != nil {
		t.Fatal(err)
	}

	want := []archdescribe.DetectorInfo{
		{
			Name: "fastapi", Origin: archdescribe.BuiltIn,
			Language: "python", Disabled: true,
		},
		{
			Name:   "publisher",
			Origin: archdescribe.Configuration,
			Detail: path + ":" + "20: shop.queues.Publisher.send is broker.publish",
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("detectors = %+v, want %+v", got, want)
	}
}

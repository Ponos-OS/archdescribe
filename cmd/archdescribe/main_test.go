package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestVersionPrintsTheToolTheExtractedFilesAndTheFormats(t *testing.T) {
	var out bytes.Buffer

	err := run([]string{"version"}, &out)

	want := "archdescribe " + archdescribe.Version + "\nformats: c4\n"
	if err != nil || out.String() != want {
		t.Errorf("output = %q, err = %v, want %q", out.String(), err, want)
	}
}

func TestAnUnknownCommandIsAUsageError(t *testing.T) {
	err := run([]string{"explode"}, &bytes.Buffer{})

	if err == nil ||
		!strings.Contains(err.Error(), `unknown command "explode"`) {
		t.Errorf("error = %v", err)
	}
}

func TestNoCommandPrintsTheUsage(t *testing.T) {
	var out bytes.Buffer

	err := run(nil, &out)

	if err != nil || !strings.Contains(out.String(), "Available Commands:") {
		t.Errorf("output = %q, err = %v", out.String(), err)
	}
}

func TestGenerateReadsTheConfigurationNamedByTheFlag(t *testing.T) {
	err := run(
		[]string{"generate", "--config", "/nonexistent/archdescribe.yaml"},
		&bytes.Buffer{},
	)

	if err == nil ||
		!strings.Contains(err.Error(), "reading the configuration") {
		t.Errorf("error = %v", err)
	}
}

func TestCheckFailsWithTheLineOfEachProblemAndPassesWithNone(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "api"), 0o750); err != nil {
		t.Fatal(err)
	}

	config := "version: 1\nservices:\n  - name: api\n    root: api\n    language: python\nextraction:\n  dir: extracted\noutputs:\n  - format: c4\n    dir: out\n    options:\n      project: shop\n"
	path := filepath.Join(dir, "archdescribe.yaml")

	for name, content := range map[string]string{
		"archdescribe.yaml": config,
		"api/ok.py":         "# <archdescribe:does db.read=\"orders\" via=\"PostgreSQL\" />\ndef f():\n    pass\n",
	} {
		if err := os.WriteFile(
			filepath.Join(dir, name),
			[]byte(content),
			0o600,
		); err != nil {
			t.Fatal(err)
		}
	}

	if err := run(
		[]string{"check", "--config", path},
		&bytes.Buffer{},
	); err != nil {
		t.Fatalf("a project with correct comments failed: %v", err)
	}

	wrong := "# <archdescribe:does db.read=\"orders\" />\ndef f():\n    pass\n"
	if err := os.WriteFile(
		filepath.Join(dir, "api", "wrong.py"), []byte(wrong), 0o600,
	); err != nil {
		t.Fatal(err)
	}

	err := run([]string{"check", "--config", path}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "1 problems") {
		t.Errorf("error = %v, want the check to fail with 1 problem", err)
	}
}

func TestInitWritesAConfigurationTheToolAcceptsAndNeverReplacesOne(
	t *testing.T,
) {
	dir := t.TempDir()
	path := filepath.Join(dir, "archdescribe.yaml")

	if err := os.Mkdir(filepath.Join(dir, "src"), 0o750); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := run([]string{"init", "--config", path}, &out); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "wrote "+path) {
		t.Errorf("output = %q, want it to name the file", out.String())
	}

	if err := run(
		[]string{"check", "--config", path},
		&bytes.Buffer{},
	); err != nil {
		t.Errorf("the starter configuration was rejected: %v", err)
	}

	err := run([]string{"init", "--config", path}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("error = %v, want one saying the file already exists", err)
	}
}

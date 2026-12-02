package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestVersionPrintsTheToolTheExtractedFilesAndTheFormats(t *testing.T) {
	var out bytes.Buffer

	err := run([]string{"version"}, &out)

	want := "archdescribe 0.1.0\nformats: c4\n"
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

func TestDetectorsListsTheBuiltInOnesAndTheRulesOfTheConfiguration(
	t *testing.T,
) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "api"), 0o750); err != nil {
		t.Fatal(err)
	}

	config := `version: 1
services:
  - name: api
    root: api
    language: python
extraction:
  dir: extracted
outputs:
  - format: c4
    dir: out
    options:
      project: shop
detectors:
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

	var out bytes.Buffer

	if err := run([]string{"detectors", "--config", path}, &out); err != nil {
		t.Fatal(err)
	}

	want := [][]string{
		{"fastapi", "built-in", "python", "in effect"},
		{
			"publisher",
			"configuration",
			"shop.queues.Publisher.send",
			"is",
			"broker.publish",
		},
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != len(want) {
		t.Fatalf("output = %q, want %d lines", out.String(), len(want))
	}

	for i, words := range want {
		for _, word := range words {
			if !strings.Contains(lines[i], word) {
				t.Errorf("line %q does not mention %q", lines[i], word)
			}
		}
	}
}

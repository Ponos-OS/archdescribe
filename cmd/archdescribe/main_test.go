package main

import (
	"bytes"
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

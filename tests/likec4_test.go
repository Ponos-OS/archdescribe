//go:build integration

package tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTheGoldenProjectPassesLikeC4Validate(t *testing.T) {
	likec4 := os.Getenv("LIKEC4_BIN")
	if likec4 == "" {
		t.Fatal(
			"LIKEC4_BIN must point to the likec4 executable; run make integration_test",
		)
	}

	golden, err := filepath.Abs(
		filepath.Join("..", "internal", "emit", "c4", "testdata", "golden"),
	)
	if err != nil {
		t.Fatal(err)
	}

	output, err := exec.CommandContext(t.Context(), likec4, "validate", "--max-warnings", "0", golden).
		CombinedOutput()
	if err != nil {
		t.Errorf("likec4 validate failed: %v\n%s", err, output)
	}
}

func TestGenerateProducesAProjectThatPassesLikeC4Validate(t *testing.T) {
	likec4 := os.Getenv("LIKEC4_BIN")
	if likec4 == "" {
		t.Fatal(
			"LIKEC4_BIN must point to the likec4 executable; run make integration_test",
		)
	}

	extracted, err := filepath.Abs(
		filepath.Join("..", "internal", "emit", "c4", "testdata", "extracted"),
	)
	if err != nil {
		t.Fatal(err)
	}

	workspace := t.TempDir()
	config := "version: 1\nservices:\n  - name: orders-api\n    root: src\n    language: python\nextraction:\n  dir: " + extracted + "\noutputs:\n  - format: c4\n    dir: out/one\n    options:\n      project: shop\n  - format: c4\n    dir: out/two\n    options:\n      project: shop-copy\n"

	if err := os.Mkdir(filepath.Join(workspace, "src"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(workspace, "archdescribe.yaml"),
		[]byte(config),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	generate := exec.CommandContext(
		t.Context(),
		"go",
		"run",
		"../cmd/archdescribe",
		"generate",
		"--config",
		filepath.Join(workspace, "archdescribe.yaml"),
	)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("generate failed: %v\n%s", err, output)
	}

	for _, project := range []string{"one", "two"} {
		output, err := exec.CommandContext(t.Context(), likec4, "validate", "--max-warnings", "0", filepath.Join(workspace, "out", project)).
			CombinedOutput()
		if err != nil {
			t.Errorf(
				"likec4 validate of %s failed: %v\n%s",
				project,
				err,
				output,
			)
		}
	}
}

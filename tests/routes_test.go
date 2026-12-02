//go:build integration

package tests_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// repository is the root of the repository this tool lives in. The test
// reads Nestral's own services and the OpenAPI files committed next to them.
func repository(t *testing.T) string {
	t.Helper()

	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	return root
}

func openAPIRoutes(t *testing.T, file string) map[string]bool {
	t.Helper()

	raw, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		t.Fatal(err)
	}

	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}

	routes := map[string]bool{}

	for path, methods := range document.Paths {
		for method := range methods {
			routes[strings.ToUpper(method)+" "+path] = true
		}
	}

	return routes
}

func extractedRoutes(t *testing.T, file string) map[string]bool {
	t.Helper()

	raw, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		t.Fatal(err)
	}

	var service struct {
		EntryPoints []struct {
			ID     string `json:"id"`
			Hidden bool   `json:"hidden"`
		} `json:"entryPoints"`
	}

	if err := json.Unmarshal(raw, &service); err != nil {
		t.Fatal(err)
	}

	routes := map[string]bool{}

	for _, entry := range service.EntryPoints {
		if !entry.Hidden {
			routes[entry.ID] = true
		}
	}

	return routes
}

func difference(a, b map[string]bool) []string {
	var only []string

	for key := range a {
		if !b[key] {
			only = append(only, key)
		}
	}

	sort.Strings(only)

	return only
}

func TestTheRoutesOfNestralAndPersistorAreTheOnesInTheirOpenAPIFiles(
	t *testing.T,
) {
	root := repository(t)
	workspace := t.TempDir()

	config := fmt.Sprintf(`version: 1
services:
  - name: nestral
    root: %[1]s/backend/nestral/src
    language: python
  - name: persistor
    root: %[1]s/backend/persistor/src
    language: python
extraction:
  dir: extracted
outputs:
  - format: c4
    dir: out
    options:
      project: nestral
ignore:
  - "**/*__test.py"
  - "**/tests/**"
`, root)

	if err := os.WriteFile(
		filepath.Join(workspace, "archdescribe.yaml"),
		[]byte(config),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	extract := exec.CommandContext(
		t.Context(),
		"go", "run", "../cmd/archdescribe", "extract",
		"--config", filepath.Join(workspace, "archdescribe.yaml"),
	)

	if output, err := extract.CombinedOutput(); err != nil {
		t.Fatalf("extract failed: %v\n%s", err, output)
	}

	for _, service := range []string{"nestral", "persistor"} {
		want := openAPIRoutes(
			t,
			filepath.Join(root, "docs", service, "openapi.json"),
		)
		got := extractedRoutes(
			t,
			filepath.Join(workspace, "extracted", service+".json"),
		)

		if missing := difference(want, got); len(missing) > 0 {
			t.Errorf(
				"%s: routes in openapi.json that were not found: %v",
				service,
				missing,
			)
		}

		if extra := difference(got, want); len(extra) > 0 {
			t.Errorf(
				"%s: routes found that are not in openapi.json: %v",
				service,
				extra,
			)
		}
	}
}

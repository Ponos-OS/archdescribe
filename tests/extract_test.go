//go:build integration

package tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const projectConfig = `version: 1

services:
  - name: orders-api
    root: services/orders-api
    language: python

extraction:
  dir: .archdescribe/extracted

outputs:
  - format: c4
    dir: architecture/generated
    options:
      project: shop

ignore:
  - "**/migrations/**"
`

// The project is written here, not kept as files: git would not keep what its
// own .gitignore leaves out, and the repository's Python tooling would read
// the sources and the deliberately broken one.
func writeProject(t *testing.T) string {
	t.Helper()

	files := map[string]string{
		"archdescribe.yaml": projectConfig,
		".gitignore":        "build/\n",
		"services/orders-api/src/routes/orders.py": `from fastapi import APIRouter, Depends

from ..db import get_db
from ..messaging import broker

router = APIRouter(prefix="/orders")


# <archdescribe:flow title="Place an order">
# Creates the order and returns **immediately**.
# </archdescribe:flow>
@router.post("/", status_code=201)
async def create_order(order, db=Depends(get_db)):
    row = Order(name=order.name)
    db.add(row)
    await broker.publish("OrderPlaced", row.id)
    return row
`,
		"services/orders-api/src/db.py":                  "def get_db():\n    return Session()\n",
		"services/orders-api/src/broken.py":              "def broken(:\n    pass\n",
		"services/orders-api/build/generated.py":         "def never_read():\n    pass\n",
		"services/orders-api/migrations/0001_initial.py": "def upgrade():\n    pass\n",
	}

	project := t.TempDir()

	for name, content := range files {
		path := filepath.Join(project, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return project
}

func extract(t *testing.T, project string) (string, string) {
	t.Helper()

	command := exec.CommandContext(
		t.Context(), "go", "run", "../cmd/archdescribe", "extract",
		"--config", filepath.Join(project, "archdescribe.yaml"),
	)

	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr

	if err := command.Run(); err != nil {
		t.Fatalf("extract failed: %v\n%s", err, stderr.String())
	}

	return stdout.String(), stderr.String()
}

func read(t *testing.T, dir string) map[string]string {
	t.Helper()

	files := map[string]string{}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}

		files[entry.Name()] = string(data)
	}

	return files
}

func TestExtractTwiceGivesIdenticalOutput(t *testing.T) {
	project := writeProject(t)
	extracted := filepath.Join(project, ".archdescribe", "extracted")

	extract(t, project)
	first := read(t, extracted)

	if err := os.RemoveAll(extracted); err != nil {
		t.Fatal(err)
	}

	extract(t, project)
	second := read(t, extracted)

	if len(first) == 0 || len(first) != len(second) {
		t.Fatalf("wrote %d files then %d", len(first), len(second))
	}

	for name, content := range first {
		if second[name] != content {
			t.Errorf("%s differs between the two runs", name)
		}
	}
}

func TestExtractReadsTheFilesTheIgnoreRulesLeaveIn(t *testing.T) {
	project := writeProject(t)

	stdout, stderr := extract(t, project)

	service := read(t, filepath.Join(project, ".archdescribe", "extracted"))["orders-api.json"]

	var paths []string

	for _, path := range []string{"src/db.py", "src/broken.py", "src/routes/orders.py", "build", "migrations"} {
		if strings.Contains(service, `"path": "`+path) {
			paths = append(paths, path)
		}
	}

	slices.Sort(paths)

	if want := []string{
		"src/broken.py",
		"src/db.py",
		"src/routes/orders.py",
	}; !slices.Equal(
		paths,
		want,
	) {
		t.Errorf("extracted %v, want %v", paths, want)
	}

	if !strings.Contains(stdout, "read 3 files, 1 syntax errors") ||
		!strings.Contains(stderr, "orders-api: src/broken.py:1: missing )") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}

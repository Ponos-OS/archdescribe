//go:build integration

package tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const shopConfig = `version: 1
services:
  - name: shop
    root: src
    language: python
extraction:
  dir: extracted
outputs:
  - format: c4
    dir: out
    options:
      project: shop
`

const shopSource = `from fastapi import APIRouter, FastAPI


class RedisCache:
    # <archdescribe:does cache.read="{key}" via="Redis" />
    async def get(self, key):
        pass


router = APIRouter()
app = FastAPI()
app.include_router(router)


# <archdescribe:entry http="GET /profile" title="Shows a profile" />
@router.get("/profile")
async def profile(cache: RedisCache):
    # <archdescribe:does cache.read="profile:{user}" via="Redis" />
    await cache.get("profile:42")
    # <archdescribe:does broker.publish="ResearchRequests" via="RabbitMQ" />
    await publish("ResearchRequests")


# <archdescribe:entry message="ResearchRequests" title="Research a profile" />
async def handle(request):
    # <archdescribe:does db.insert="runs" via="PostgreSQL" payload="Request" />
    await save(request)
`

// project writes a project into a directory of its own. Its Python is written
// here and not committed, so the repository's own linters never read it.
func project(t *testing.T, sources map[string]string) string {
	t.Helper()

	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "src"), 0o750); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{"archdescribe.yaml": shopConfig}
	for name, source := range sources {
		files[filepath.Join("src", name)] = source
	}

	for name, content := range files {
		if err := os.WriteFile(
			filepath.Join(workspace, name), []byte(content), 0o600,
		); err != nil {
			t.Fatal(err)
		}
	}

	return workspace
}

func archdescribe(
	t *testing.T,
	workspace string,
	command string,
) (string, error) {
	t.Helper()

	run := exec.CommandContext(
		t.Context(),
		"go", "run", "../cmd/archdescribe", command,
		"--config", filepath.Join(workspace, "archdescribe.yaml"),
	)
	output, err := run.CombinedOutput()

	return string(output), err
}

func TestCheckPassesOnCorrectCommentsAndExtractFindsWhatTheySay(t *testing.T) {
	workspace := project(t, map[string]string{"shop.py": shopSource})

	if output, err := archdescribe(t, workspace, "check"); err != nil {
		t.Fatalf("check failed: %v\n%s", err, output)
	}

	output, err := archdescribe(t, workspace, "extract")
	if err != nil {
		t.Fatalf("extract failed: %v\n%s", err, output)
	}

	if !strings.Contains(
		output, "found 2 entry points and 4 operations",
	) {
		t.Errorf("extract said %q", output)
	}

	raw, err := os.ReadFile(filepath.Join(workspace, "extracted", "shop.json"))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"id": "GET /profile"`,
		`"id": "CONSUME ResearchRequests"`,
		`"target": "{key}"`,
		`"target": "profile:{user}"`,
		`"payload": "Request"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the extracted file does not hold %s", want)
		}
	}
}

func TestCheckFailsOnAWrongCommentWithItsFileAndLineAndExtractStillRuns(
	t *testing.T,
) {
	workspace := project(t, map[string]string{
		"shop.py":  shopSource,
		"wrong.py": "\n# <archdescribe:does db.nope=\"x\" via=\"y\" />\ndef f():\n    pass\n",
	})

	output, err := archdescribe(t, workspace, "check")
	if err == nil {
		t.Fatalf("check passed on a wrong comment:\n%s", output)
	}

	if !strings.Contains(output, "shop: wrong.py:2: ") ||
		!strings.Contains(output, "1 problems") {
		t.Errorf("check said %q", output)
	}

	if output, err := archdescribe(t, workspace, "extract"); err != nil {
		t.Errorf("extract failed on a wrong comment: %v\n%s", err, output)
	}
}

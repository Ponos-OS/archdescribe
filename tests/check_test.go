//go:build integration

package tests_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const watchConfig = `version: 1
services:
  - name: orders-api
    root: orders-api
    language: python
extraction:
  dir: extracted
outputs:
  - format: c4
    dir: out
    options:
      project: shop
check:
  watch:
    - sqlalchemy
`

func write(t *testing.T, files map[string]string) string {
	t.Helper()

	workspace := t.TempDir()

	for name, content := range files {
		path := filepath.Join(workspace, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return workspace
}

func twoServiceFiles(consumed string) map[string]string {
	return map[string]string{
		"archdescribe.yaml":    twoServicesConfig,
		"orders-api/orders.py": ordersSource,
		"billing/consumer.py": strings.Replace(
			billingSource, `message="OrderPlaced"`, `message="`+consumed+`"`, 1,
		),
	}
}

func TestACheckFailsOnAQueueTypoWithASuggestionAndPassesOnceItIsFixed(
	t *testing.T,
) {
	typo := write(t, twoServiceFiles("OrderPlcaed"))

	output, err := archdescribe(t, typo, "check")
	if err == nil || !strings.Contains(output, `did you mean "OrderPlaced"`) ||
		!strings.Contains(output, `did you mean "OrderPlcaed"`) ||
		!strings.Contains(output, "2 problems") {
		t.Errorf("check = %v\n%s", err, output)
	}

	fixed := write(t, twoServiceFiles("OrderPlaced"))

	if output, err := archdescribe(t, fixed, "check"); err != nil {
		t.Errorf("check failed on a fixed project: %v\n%s", err, output)
	}
}

const watchedRepository = `from sqlalchemy.ext.asyncio import AsyncSession


class Repo:
    session: AsyncSession

    def load(self):
%s


# <archdescribe:entry http="GET /x" />
def handle(repo: Repo):
    repo.load()
`

func watchedProject(t *testing.T, body string) string {
	t.Helper()

	return write(t, map[string]string{
		"archdescribe.yaml": watchConfig,
		"orders-api/repo.py": strings.Replace(
			watchedRepository,
			"%s",
			body,
			1,
		),
		"orders-api/.keepfile": "",
	})
}

func TestACallIntoAWatchedPackageFailsTheCheckUntilACommentCoversItOrTheCallGoes(
	t *testing.T,
) {
	bare := watchedProject(t, "        self.session.execute()")

	output, err := archdescribe(t, bare, "check")
	if err == nil ||
		!strings.Contains(
			output,
			"self.session.execute calls into sqlalchemy",
		) ||
		!strings.Contains(output, "(flow GET /x)") {
		t.Errorf("check = %v\n%s", err, output)
	}

	covered := watchedProject(
		t,
		"        # <archdescribe:does db.read=\"users\" via=\"PostgreSQL\" />\n"+
			"        self.session.execute()",
	)

	if output, err := archdescribe(t, covered, "check"); err != nil {
		t.Errorf("a covered call failed the check: %v\n%s", err, output)
	}

	removed := watchedProject(t, "        pass")

	if output, err := archdescribe(t, removed, "check"); err != nil {
		t.Errorf("a removed call failed the check: %v\n%s", err, output)
	}
}

func TestTheGeneratedViewsDoNotChangeWithTheWhitespaceOfAComment(t *testing.T) {
	plain := billingSource
	spaced := strings.Replace(
		billingSource,
		`# <archdescribe:entry message="OrderPlaced" title="Invoice an order" />`,
		"# <archdescribe:entry   message=\"OrderPlaced\"\n#    title=\"Invoice   an  order  \" />",
		1,
	)
	spaced = strings.Replace(
		spaced, `via="PostgreSQL"`, `via="  PostgreSQL "`, 1,
	)

	views := make([]string, 0, 2)

	for _, source := range []string{plain, spaced} {
		files := twoServiceFiles("OrderPlaced")
		files["billing/consumer.py"] = source

		workspace := write(t, files)

		for _, command := range []string{"extract", "generate"} {
			if output, err := archdescribe(t, workspace, command); err != nil {
				t.Fatalf("%s failed: %v\n%s", command, err, output)
			}
		}

		got, err := os.ReadFile(filepath.Join(workspace, "out", "views.c4"))
		if err != nil {
			t.Fatal(err)
		}

		views = append(views, string(got))
	}

	if views[0] != views[1] {
		t.Errorf("views differ:\n%s\nversus\n%s", views[0], views[1])
	}
}

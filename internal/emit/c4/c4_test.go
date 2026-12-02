package c4_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/emit/c4"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func writeProject(t *testing.T, extracted model.Extracted) string {
	t.Helper()

	writer, problems := c4.Emitter{}.Prepare(map[string]any{"project": "shop"})
	if problems != nil {
		t.Fatalf("options rejected: %v", problems)
	}

	dir := t.TempDir()
	if err := writer.Write(extracted, dir); err != nil {
		t.Fatal(err)
	}

	return dir
}

func assertSameAsGolden(t *testing.T, dir, name string) {
	t.Helper()

	want, err := os.ReadFile(filepath.Join("testdata", "golden", name))
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != string(want) {
		t.Errorf("%s =\n%s\nwant\n%s", name, got, want)
	}
}

func TestWriteMatchesTheGoldenProject(t *testing.T) {
	extracted, err := model.Read(
		filepath.Join("testdata", "extracted"),
		"0.1.0",
	)
	if err != nil {
		t.Fatal(err)
	}

	dir := writeProject(t, extracted)

	golden, err := os.ReadDir(filepath.Join("testdata", "golden"))
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range golden {
		assertSameAsGolden(t, dir, file.Name())
	}

	written, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(written) != len(golden) {
		t.Errorf(
			"wrote %d files, the golden project has %d",
			len(written),
			len(golden),
		)
	}
}

func TestWriteRefusesTwoNamesThatGetTheSameElementID(t *testing.T) {
	extracted := model.Extracted{Services: []model.Service{{
		Name:        "orders-api",
		EntryPoints: []model.EntryPoint{{ID: "POST /orders"}},
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{
				{Kind: model.DBInsert, System: "order-db"},
				{Kind: model.DBInsert, System: "Order DB"},
			},
		}},
	}}}
	writer, _ := c4.Emitter{}.Prepare(map[string]any{"project": "shop"})

	err := writer.Write(extracted, t.TempDir())

	want := `two different names get the same element id: "order-db" and "Order DB" become "order_db"`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestCheckNamesBothPlacesOfTwoNamesThatGetTheSameElementID(t *testing.T) {
	extracted := model.Extracted{Services: []model.Service{{
		Name: "orders-api",
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{
				{
					Kind:     model.DBInsert,
					System:   "order-db",
					Location: model.Location{File: "src/a.py", Line: 3},
				},
				{
					Kind:     model.DBInsert,
					System:   "Order DB",
					Location: model.Location{File: "src/b.py", Line: 9},
				},
			},
		}},
	}}}
	writer, _ := c4.Emitter{}.Prepare(map[string]any{"project": "shop"})

	got := writer.Check(extracted)

	want := `"order-db" (src/a.py:3) and "Order DB" (src/b.py:9) get the same element id "order_db"`
	if len(got) != 1 || got[0].Message != want || got[0].File != "src/b.py" ||
		got[0].Line != 9 || got[0].Service != "orders-api" {
		t.Errorf("problems = %+v, want one: %s", got, want)
	}
}

func TestTheSpellingThatComesFirstInPathAndLineOrderIsTheOneShown(
	t *testing.T,
) {
	extracted := model.Extracted{Services: []model.Service{{
		Name: "scraper",
		Flows: []model.Flow{
			{
				EntryPoint: "RUN b",
				Operations: []model.Operation{{
					Kind:     model.HTTPCall,
					System:   "IMMOWELT",
					Location: model.Location{File: "src/b.py", Line: 9},
				}},
			},
			{
				EntryPoint: "RUN a",
				Operations: []model.Operation{{
					Kind:     model.HTTPCall,
					System:   "immowelt",
					Location: model.Location{File: "src/a.py", Line: 3},
				}},
			},
		},
	}}}

	dir := writeProject(t, extracted)

	got, err := os.ReadFile(filepath.Join(dir, "model.c4"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), `immowelt = external "immowelt"`) ||
		strings.Contains(string(got), `"IMMOWELT"`) {
		t.Errorf(
			"model should show immowelt once, spelled as in a.py:\n%s",
			got,
		)
	}
}

func TestWriteMergesSystemsThatDifferOnlyInCase(t *testing.T) {
	extracted := model.Extracted{Services: []model.Service{{
		Name:        "orders-api",
		EntryPoints: []model.EntryPoint{{ID: "GET /orders"}},
		Flows: []model.Flow{{
			EntryPoint: "GET /orders",
			Operations: []model.Operation{
				{Kind: model.DBRead, System: "PostgreSQL"},
				{Kind: model.DBRead, System: " postgresql "},
			},
		}},
	}}}

	dir := writeProject(t, extracted)

	got, err := os.ReadFile(filepath.Join(dir, "model.c4"))
	if err != nil {
		t.Fatal(err)
	}

	if count := strings.Count(string(got), " = database "); count != 1 {
		t.Errorf("model has %d database elements, want 1:\n%s", count, got)
	}
}

func TestWriteLeavesOutOperationsOfASystemThatIsNotKnown(t *testing.T) {
	extracted := model.Extracted{Services: []model.Service{{
		Name:        "orders-api",
		EntryPoints: []model.EntryPoint{{ID: "GET /orders"}},
		Flows: []model.Flow{{
			EntryPoint: "GET /orders",
			Operations: []model.Operation{
				{Kind: model.HTTPCall, Target: "GET /runs", System: ""},
				{Kind: model.DBRead, Target: "orders", System: "PostgreSQL"},
			},
		}},
	}}}

	dir := writeProject(t, extracted)

	got, err := os.ReadFile(filepath.Join(dir, "model.c4"))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(got), "= external ") ||
		!strings.Contains(string(got), " = database ") {
		t.Errorf("model has an element for the unknown system:\n%s", got)
	}
}

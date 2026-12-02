package model_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func ordersAPI() model.Service {
	return model.Service{
		Name:     "orders-api",
		Language: "python",
		EntryPoints: []model.EntryPoint{{
			ID:       "POST /orders",
			Kind:     model.HTTP,
			Method:   "POST",
			Path:     "/orders",
			Handler:  "orders_api.routes.create_order",
			Summary:  "Place an order",
			Location: model.Location{File: "src/routes.py", Line: 21},
		}},
		Operations: []model.Operation{{
			EntryPoint: "POST /orders",
			Kind:       model.BrokerPublish,
			Target:     "OrderPlaced",
			System:     "RabbitMQ",
			Payload:    "OrderPlacedMessage",
			Origin:     model.Detected,
			Location:   model.Location{File: "src/routes.py", Line: 31},
		}},
		Unresolved: []model.Unresolved{{
			EntryPoint: "POST /orders",
			Reason:     "the receiver of audit.record is not a known type",
			Location:   model.Location{File: "src/routes.py", Line: 58},
		}},
		Comments: []model.Comment{{
			Tag:        "flow",
			Attributes: map[string]string{"title": "Place an order"},
			Body:       "Creates the order and returns **immediately**.",
			Location:   model.Location{File: "src/routes.py", Line: 19},
		}},
	}
}

const toolVersion = "1.4.2"

func TestWriteThenReadReturnsWhatWasWritten(t *testing.T) {
	dir := t.TempDir()
	want := ordersAPI()

	if err := model.Write(
		dir,
		toolVersion,
		model.Extracted{Services: []model.Service{ordersAPI()}},
	); err != nil {
		t.Fatal(err)
	}

	got, err := model.Read(dir, toolVersion)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Services) != 1 {
		t.Fatalf("read %d services, want 1", len(got.Services))
	}

	if gotComment := got.Services[0].Comments[0]; gotComment.Attributes["title"] != "Place an order" {
		t.Errorf("comment = %+v", gotComment)
	}

	if got.Services[0].Operations[0] != want.Operations[0] {
		t.Errorf(
			"operation = %+v, want %+v",
			got.Services[0].Operations[0],
			want.Operations[0],
		)
	}

	if got.Services[0].ArchdescribeVersion != toolVersion {
		t.Errorf(
			"archdescribeVersion = %q",
			got.Services[0].ArchdescribeVersion,
		)
	}
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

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

func TestReadRejectsAFileWrittenByAnotherMajorVersionEvenWhenItHasNewFields(
	t *testing.T,
) {
	dir := writeFiles(t, map[string]string{
		"index.json": `{"archdescribeVersion": "2.0.0", "services": [], "generatedAt": "2027-01-04"}`,
	})

	_, err := model.Read(dir, toolVersion)

	want := `index.json: written by an incompatible archdescribe: it says "2.0.0" and this is 1.4.2: run extract again`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("error = %v, want one ending with %q", err, want)
	}
}

func TestReadAcceptsAFileWrittenByAnotherMinorOrPatchVersion(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"index.json": `{"archdescribeVersion": "1.9.0", "services": []}`,
	})

	_, err := model.Read(dir, toolVersion)
	if err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestReadRejectsAServiceFileWrittenByAnotherMajorVersion(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"index.json":   `{"archdescribeVersion": "1.4.2", "services": [{"name": "billing", "file": "billing.json"}]}`,
		"billing.json": `{"archdescribeVersion": "0.9.0", "name": "billing"}`,
	})

	_, err := model.Read(dir, toolVersion)

	want := `billing.json: written by an incompatible archdescribe: it says "0.9.0" and this is 1.4.2: run extract again`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("error = %v, want one ending with %q", err, want)
	}
}

func TestReadRejectsAFileWithoutAVersion(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"index.json": `{"services": []}`,
	})

	_, err := model.Read(dir, toolVersion)

	if err == nil || !strings.Contains(err.Error(), `it says ""`) {
		t.Errorf("error = %v", err)
	}
}

func TestReadRejectsAnUnknownField(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"index.json": `{"archdescribeVersion": "1.4.2", "services": [], "colour": "blue"}`,
	})

	_, err := model.Read(dir, toolVersion)

	if err == nil || !strings.Contains(err.Error(), `unknown field "colour"`) {
		t.Errorf("error = %v, want one naming the unknown field", err)
	}
}

func TestReadTellsToRunExtractWhenThereAreNoFiles(t *testing.T) {
	_, err := model.Read(t.TempDir(), toolVersion)

	if err == nil ||
		!strings.Contains(err.Error(), "does not exist: run extract first") {
		t.Errorf("error = %v", err)
	}
}

func writeStreamed(
	t *testing.T,
	name string,
	files ...model.SourceFile,
) string {
	t.Helper()

	dir := t.TempDir()

	writer, err := model.NewWriter(dir, toolVersion)
	if err != nil {
		t.Fatal(err)
	}

	service, err := writer.Service(
		model.Service{Name: name, Language: "python"},
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		if addErr := service.Add(file); addErr != nil {
			t.Fatal(addErr)
		}
	}

	if closeErr := errors.Join(
		service.Close(),
		writer.Close(),
	); closeErr != nil {
		t.Fatal(closeErr)
	}

	return dir
}

func TestWriterAppendsSourceFilesInTheOrderTheyAreAdded(t *testing.T) {
	call := model.Call{Callee: "broker.publish", In: "create_order", Line: 12}
	dir := writeStreamed(
		t,
		"orders-api",
		model.SourceFile{Path: "routes.py", Calls: []model.Call{call}},
		model.SourceFile{Path: "db.py", Calls: []model.Call{call}},
	)

	got, err := model.Read(dir, toolVersion)

	files := got.Services[0].Files
	if err != nil || len(files) != 2 || files[0].Path != "routes.py" ||
		files[1].Path != "db.py" || files[1].Calls[0].Callee != call.Callee {
		t.Errorf("files = %+v, err = %v", files, err)
	}
}

func TestWriterWritesAServiceWithoutFilesAsAnEmptyList(t *testing.T) {
	dir := writeStreamed(t, "billing")

	data, readErr := os.ReadFile(filepath.Join(dir, "billing.json"))
	_, err := model.Read(dir, toolVersion)

	if readErr != nil || err != nil ||
		!strings.HasSuffix(string(data), "\"files\": []\n}\n") {
		t.Errorf("billing.json = %q, read errors %v and %v", data, readErr, err)
	}
}

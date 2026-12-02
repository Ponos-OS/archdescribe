package c4

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kasir-barati/archdescribe/internal/model"
)

const (
	dirMode  = 0o750
	fileMode = 0o600
)

var errIDCollision = errors.New("two different names get the same element id")

func write(options Options, extracted model.Extracted, dir string) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}

	graph, err := buildGraph(extracted)
	if err != nil {
		return err
	}

	config, err := json.MarshalIndent(
		map[string]string{
			"$schema": "https://likec4.dev/schemas/config.json",
			"name":    options.Project,
		},
		"",
		"  ",
	)
	if err != nil {
		return fmt.Errorf("encoding the project configuration: %w", err)
	}

	files := map[string]string{
		"likec4.config.json": string(config) + "\n",
		"specification.c4":   header + specification,
		"model.c4":           header + renderModel(graph.sorted()),
		"views.c4":           header + renderViews(buildViews(extracted)),
	}

	for name, content := range files {
		path := filepath.Join(dir, name)

		if err := os.WriteFile(path, []byte(content), fileMode); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

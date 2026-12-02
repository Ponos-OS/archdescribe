package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	indexFile = "index.json"
	dirMode   = 0o750
	fileMode  = 0o600
)

var errIncompatibleVersion = errors.New(
	"written by an incompatible archdescribe",
)

// Write replaces the extracted files in dir, each stamped with the version of
// the tool that wrote them.
func Write(dir, toolVersion string, extracted Extracted) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}

	index := Index{ArchdescribeVersion: toolVersion, Services: nil}

	for _, service := range extracted.Services {
		service.ArchdescribeVersion = toolVersion
		file := service.Name + ".json"

		if err := writeJSON(filepath.Join(dir, file), service); err != nil {
			return err
		}

		index.Services = append(
			index.Services,
			IndexService{Name: service.Name, File: file},
		)
	}

	return writeJSON(filepath.Join(dir, indexFile), index)
}

// Read loads the index of dir and every service file it lists. A file written
// by another major version of the tool, or with an unknown field, is rejected.
func Read(dir, toolVersion string) (Extracted, error) {
	var index Index

	if err := readJSON(
		filepath.Join(dir, indexFile),
		toolVersion,
		&index,
	); err != nil {
		return Extracted{}, err
	}

	extracted := Extracted{Services: make([]Service, 0, len(index.Services))}

	for _, entry := range index.Services {
		var service Service

		if err := readJSON(
			filepath.Join(dir, entry.File),
			toolVersion,
			&service,
		); err != nil {
			return Extracted{}, err
		}

		extracted.Services = append(extracted.Services, service)
	}

	return extracted, nil
}

func checkVersion(path, toolVersion string, data []byte) error {
	var header struct {
		ArchdescribeVersion string `json:"archdescribeVersion"`
	}

	if err := json.Unmarshal(data, &header); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}

	if major(header.ArchdescribeVersion) == major(toolVersion) &&
		header.ArchdescribeVersion != "" {
		return nil
	}

	return fmt.Errorf(
		"%s: %w: it says %q and this is %s: run extract again",
		path, errIncompatibleVersion, header.ArchdescribeVersion, toolVersion,
	)
}

func major(version string) string {
	major, _, _ := strings.Cut(version, ".")

	return major
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding %s: %w", path, err)
	}

	if err := os.WriteFile(path, append(data, '\n'), fileMode); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	return nil
}

func readJSON(path, toolVersion string, into any) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf(
				"%s does not exist: run extract first: %w",
				path,
				err,
			)
		}

		return fmt.Errorf("reading %s: %w", path, err)
	}

	if err := checkVersion(path, toolVersion, data); err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}

	return nil
}

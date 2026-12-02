package model

import (
	"bufio"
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

// nullFiles is how a service with no files ends when it is encoded whole:
// the array of files is the last field.
const nullFiles = ",\n  \"files\": null\n}"

var errEncoding = errors.New("encoding the extracted files")

var errIncompatibleVersion = errors.New(
	"written by an incompatible archdescribe",
)

// Write replaces the extracted files in dir, each stamped with the version of
// the tool that wrote them.
func Write(dir, toolVersion string, extracted Extracted) error {
	writer, err := NewWriter(dir, toolVersion)
	if err != nil {
		return err
	}

	for _, service := range extracted.Services {
		files := service.Files
		service.Files = nil

		serviceWriter, err := writer.Service(service)
		if err != nil {
			return err
		}

		for _, file := range files {
			if err := serviceWriter.Add(file); err != nil {
				return err
			}
		}

		if err := serviceWriter.Close(); err != nil {
			return err
		}
	}

	return writer.Close()
}

// Writer writes the extracted files one service at a time, and a service one
// source file at a time, so what is written never has to fit in memory.
type Writer struct {
	dir         string
	toolVersion string
	index       Index
}

func NewWriter(dir, toolVersion string) (*Writer, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("creating %s: %w", dir, err)
	}

	return &Writer{
		dir:         dir,
		toolVersion: toolVersion,
		index:       Index{ArchdescribeVersion: toolVersion, Services: nil},
	}, nil
}

// Service starts the file of a service. Its Files are ignored: add them with
// ServiceWriter.Add.
func (w *Writer) Service(head Service) (*ServiceWriter, error) {
	head.ArchdescribeVersion = w.toolVersion
	head.Files = nil
	name := head.Name + ".json"

	prefix, err := json.MarshalIndent(head, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding %s: %w", name, err)
	}

	opening, found := strings.CutSuffix(string(prefix), nullFiles)
	if !found {
		return nil, fmt.Errorf("%w: files is not the last field", errEncoding)
	}

	path := filepath.Join(w.dir, name)

	file, err := os.OpenFile(
		filepath.Clean(path),
		os.O_WRONLY|os.O_CREATE|os.O_TRUNC,
		fileMode,
	)
	if err != nil {
		return nil, fmt.Errorf("creating %s: %w", path, err)
	}

	output := bufio.NewWriter(file)

	if _, err := output.WriteString(opening + `,
  "files": [`); err != nil {
		return nil, errors.Join(
			fmt.Errorf("writing %s: %w", path, err),
			file.Close(),
		)
	}

	w.index.Services = append(
		w.index.Services,
		IndexService{Name: head.Name, File: name},
	)

	return &ServiceWriter{path: path, file: file, output: output}, nil
}

// Close writes the index, which lists the services started so far.
func (w *Writer) Close() error {
	return writeJSON(filepath.Join(w.dir, indexFile), w.index)
}

type ServiceWriter struct {
	path    string
	file    *os.File
	output  *bufio.Writer
	started bool
}

func (s *ServiceWriter) Add(file SourceFile) error {
	data, err := json.MarshalIndent(file, "    ", "  ")
	if err != nil {
		return fmt.Errorf("encoding %s: %w", file.Path, err)
	}

	separator := "\n    "
	if s.started {
		separator = ",\n    "
	}

	s.started = true

	if _, err := s.output.WriteString(separator + string(data)); err != nil {
		return fmt.Errorf("writing %s: %w", s.path, err)
	}

	return nil
}

func (s *ServiceWriter) Close() error {
	closing := "]\n}\n"
	if s.started {
		closing = "\n  " + closing
	}

	_, writeErr := s.output.WriteString(closing)
	flushErr := s.output.Flush()
	closeErr := s.file.Close()

	if err := errors.Join(writeErr, flushErr, closeErr); err != nil {
		return fmt.Errorf("writing %s: %w", s.path, err)
	}

	return nil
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

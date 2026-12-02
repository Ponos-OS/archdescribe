package archdescribe

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var errConfigExists = errors.New("the configuration file already exists")

const starterConfig = `# What archdescribe reads and writes. Paths are relative to this file.
version: 1

# Each deployable whose source is analyzed. Its name becomes an element of the
# diagrams. The root is the directory the imports of the service start from.
services:
  - name: my-service
    root: src
    language: python

# Where extract writes and generate reads.
extraction:
  dir: .archdescribe/extracted

# One entry per output format.
outputs:
  - format: c4
    dir: architecture/generated
    options:
      project: my-project

# Globs left out of extraction, besides what a .gitignore leaves out.
# ignore:
#   - "**/migrations/**"

# What check does with calls it could not resolve: warn or error.
unresolved: warn

# Packages, as the code imports them, that talk to systems outside it. check
# fails on a call into one of them that no archdescribe comment covers.
# check:
#   watch:
#     - sqlalchemy
#     - redis
`

// Init writes a starter configuration at path. It never replaces a file.
func Init(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%w: %s", errConfigExists, path)
	}

	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("creating the directory of %s: %w", path, err)
	}

	if err := os.WriteFile(path, []byte(starterConfig), fileMode); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	return nil
}

const (
	dirMode  = 0o750
	fileMode = 0o600
)

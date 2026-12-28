// Command release prints the Go module archive and go.mod checksums for a Git tree.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
	"golang.org/x/mod/zip"
)

const modulePrefix = "github.com/stellwerk-labs/golib/"

var (
	libraryName = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	objectID    = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

type sums struct {
	Path     string
	Version  string
	Sum      string
	GoModSum string
}

func calculate(root, library, version, revision string) (sums, error) {
	if !libraryName.MatchString(library) || !objectID.MatchString(revision) {
		return sums{}, errors.New("expected one top-level module and a full Git object ID")
	}
	name := modulePrefix + library
	if err := module.Check(name, version); err != nil {
		return sums{}, err
	}
	manifest, err := exec.Command("git", "-C", root, "show", revision+":"+library+"/go.mod").Output()
	if err != nil {
		return sums{}, fmt.Errorf("read go.mod from pinned tree: %w", err)
	}
	work, err := os.MkdirTemp("", "golib-sum-")
	if err != nil {
		return sums{}, err
	}
	defer os.RemoveAll(work)
	archive, err := os.Create(filepath.Join(work, "module.zip"))
	if err != nil {
		return sums{}, err
	}
	zipErr := zip.CreateFromVCS(archive, module.Version{Path: name, Version: version}, root, revision, library)
	if err := errors.Join(zipErr, archive.Close()); err != nil {
		return sums{}, err
	}
	moduleSum, err := dirhash.HashZip(archive.Name(), dirhash.Hash1)
	if err != nil {
		return sums{}, err
	}
	manifestSum, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(manifest)), nil
	})
	if err != nil {
		return sums{}, err
	}
	return sums{Path: name, Version: version, Sum: moduleSum, GoModSum: manifestSum}, nil
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: go run ./utils/release LIBRARY VERSION GIT_OBJECT_ID (from repository root)")
		os.Exit(2)
	}
	root, err := os.Getwd()
	if err == nil {
		var result sums
		result, err = calculate(root, os.Args[1], os.Args[2], os.Args[3])
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(result)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

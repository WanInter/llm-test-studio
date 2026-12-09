package bootstrap

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// authoredCatalogDirectory returns the directory holding user-authored
// catalogs. They normally live next to the executable. Installing a macOS
// update replaces the whole application bundle, so catalogs inside a bundle
// are copied once into the configuration directory and used from there. The
// bundle copy is left untouched as the pre-upgrade backup.
func authoredCatalogDirectory(executableDirectory, configurationDirectory string) (string, error) {
	legacy := filepath.Join(executableDirectory, "data")
	if !insideMacAppBundle(executableDirectory) {
		return legacy, nil
	}
	current := filepath.Join(configurationDirectory, "data")
	if _, err := os.Lstat(current); err == nil {
		return current, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	info, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return current, nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("application bundle catalog path is not a directory")
	}
	// An interrupted copy never reaches the rename, so a leftover staging
	// directory is always incomplete and safe to rebuild.
	staging := current + ".migrating"
	if err := os.RemoveAll(staging); err != nil {
		return "", err
	}
	if err := copyPrivateTree(legacy, staging); err != nil {
		return "", fmt.Errorf("copy application bundle catalogs: %w", err)
	}
	if err := os.Rename(staging, current); err != nil {
		return "", err
	}
	return current, nil
}

func insideMacAppBundle(executableDirectory string) bool {
	contents := filepath.Dir(executableDirectory)
	return filepath.Base(executableDirectory) == "MacOS" && filepath.Base(contents) == "Contents" &&
		strings.HasSuffix(filepath.Dir(contents), ".app")
}

func copyPrivateTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.Mkdir(destination, 0o700)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported catalog entry %q", relative)
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(output, input); err != nil {
			_ = output.Close()
			return err
		}
		if err := output.Sync(); err != nil {
			_ = output.Close()
			return err
		}
		return output.Close()
	})
}

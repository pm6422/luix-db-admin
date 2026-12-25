package service

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

const (
	maxFiles     = 500
	maxFileDepth = 5
)

// files decides which SQLite files may be opened.
type files struct {
	roots []string
	own   string // the application's own database, which holds passwords and sessions
}

// resolve returns the real path of a file below one of the roots, following symbolic links first.
func (f files) resolve(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", engine.Invalid("Please enter the full path of the file")
	}
	outside := engine.Invalid("The file must be in %s (SQLITE_ROOTS)", strings.Join(f.roots, " or "))
	if !f.below(filepath.Clean(path)) { // says nothing about files elsewhere
		return "", outside
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", engine.Invalid("The file does not exist or cannot be read")
	}
	if !f.below(real) {
		return "", outside
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", engine.Invalid("The path is not a file")
	}
	if own, err := os.Stat(f.own); err == nil && os.SameFile(own, info) {
		return "", engine.Invalid("The application's own database cannot be opened")
	}
	return real, nil
}

// create makes an empty file, which SQLite takes for an empty database. An existing one stays as it is.
func (f files) create(path string) error {
	if path = filepath.Clean(path); !filepath.IsAbs(path) || !f.below(path) {
		_, err := f.resolve(path)
		return err
	}
	folder, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return engine.Invalid("The folder does not exist")
	}
	real := filepath.Join(folder, filepath.Base(path))
	if !f.below(real) {
		_, err := f.resolve(filepath.Dir(path)) // the same answer as for a file
		return cmp.Or(err, error(engine.Invalid("The file cannot be created there")))
	}
	file, err := os.OpenFile(real, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil // resolve checks it
	}
	if err != nil {
		return engine.Invalid("The file cannot be created: the server may not write to this folder")
	}
	return file.Close()
}

func (f files) below(path string) bool {
	for _, root := range f.roots {
		candidates := []string{root}
		if real, err := filepath.EvalSymlinks(root); err == nil {
			candidates = append(candidates, real)
		}
		for _, candidate := range candidates {
			if rel, err := filepath.Rel(candidate, path); err == nil && filepath.IsLocal(rel) && rel != "." {
				return true
			}
		}
	}
	return false
}

// list finds the SQLite files below the roots, recognised by their first bytes.
func (f files) list() []string {
	const header = "SQLite format 3\x00"
	out := []string{}
	for _, root := range f.roots {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			switch {
			case len(out) >= maxFiles:
				return filepath.SkipAll
			case err != nil:
				return nil // an unreadable folder does not hide the others
			case entry.IsDir():
				if rel, _ := filepath.Rel(root, path); strings.Count(rel, string(filepath.Separator)) >= maxFileDepth {
					return filepath.SkipDir
				}
				return nil
			case !entry.Type().IsRegular():
				return nil
			}
			file, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer file.Close()
			start := make([]byte, len(header))
			if n, _ := file.Read(start); string(start[:n]) == header {
				if _, err := f.resolve(path); err == nil {
					out = append(out, path)
				}
			}
			return nil
		})
	}
	return out
}

// SQLiteFiles suggests files for a new connection.
func (s *Service) SQLiteFiles() []string { return s.files.list() }

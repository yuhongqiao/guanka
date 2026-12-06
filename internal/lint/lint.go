// Package lint walks a document directory and runs the repository checks.
package lint

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"guanka/internal/domain"
)

// ErrTooLarge means the document tree is over the size or file cap.
var ErrTooLarge = errors.New("repository is too large")

// Limits bounds a walk. Zero uses the defaults: 50 MiB, 1 MiB of text per file,
// and 5000 files.
type Limits struct {
	MaxBytes int64
	MaxFile  int64
	MaxFiles int
}

// DefaultLimits is what a sync uses.
func DefaultLimits() Limits {
	return Limits{MaxBytes: 50 << 20, MaxFile: 1 << 20, MaxFiles: 5000}
}

func (l Limits) fill() Limits {
	def := DefaultLimits()
	if l.MaxBytes <= 0 {
		l.MaxBytes = def.MaxBytes
	}
	if l.MaxFile <= 0 {
		l.MaxFile = def.MaxFile
	}
	if l.MaxFiles <= 0 {
		l.MaxFiles = def.MaxFiles
	}
	return l
}

// Scan reads the document directory. Paths are relative to that directory.
// Symlinks are skipped. node_modules is one entry and its contents are not read.
func Scan(root, docDir string, limits Limits) ([]domain.RepoFile, error) {
	limits = limits.fill()
	docRel := "."
	if strings.TrimSpace(docDir) != "" && strings.TrimSpace(docDir) != "." {
		cleaned, ok := domain.SafeRel(docDir)
		if !ok {
			return nil, errors.New("document directory escapes the repository")
		}
		docRel = cleaned
	}
	abs := root
	if docRel != "." {
		abs = filepath.Join(root, filepath.FromSlash(docRel))
	}
	info, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return []domain.RepoFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("document directory is a symlink")
	}
	var files []domain.RepoFile
	var total int64
	err = filepath.WalkDir(abs, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == "node_modules" {
				size, err := treeBytes(path)
				if err != nil {
					return err
				}
				total += size
				files = append(files, domain.RepoFile{Path: rel})
				if over(limits, total, len(files)) {
					return ErrTooLarge
				}
				return fs.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		file := domain.RepoFile{Path: rel}
		if !domain.SecretPath(rel) && info.Size() <= limits.MaxFile && textExt(rel) {
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			file.Body = string(body)
			file.Text = true
		}
		files = append(files, file)
		if over(limits, total, len(files)) {
			return ErrTooLarge
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []domain.RepoFile{}
	}
	return files, nil
}

// Check runs the seven document rules.
func Check(convention string, files []domain.RepoFile, registered []string) []domain.LintIssue {
	return domain.LintRepo(convention, files, registered)
}

func over(limits Limits, total int64, count int) bool {
	return total > limits.MaxBytes || count > limits.MaxFiles
}

func textExt(rel string) bool {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".md", ".markdown", ".txt", ".html", ".htm":
		return true
	default:
		return false
	}
}

func treeBytes(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// Package templates is the built-in project templates.
// The files live at the repository root because go:embed cannot see a parent directory.
package templates

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
)

//go:embed all:zh-CN
var files embed.FS

// DefaultID is the template used when a new project does not name one.
const DefaultID = "zh-CN"

// ErrUnknown means that template id is not installed.
var ErrUnknown = errors.New("unknown template")

// Phase is one stage's default pass rule and criteria.
type Phase struct {
	Phase    string   `json:"phase"`
	PassRule string   `json:"passRule"`
	Criteria []string `json:"criteria"`
}

// File is one installed template. It is not copied into the zip.
type File struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Directory string  `json:"directory"`
	Phases    []Phase `json:"phases"`
}

// Load reads one template. A missing id is ErrUnknown. Broken JSON is returned as-is.
func Load(id string) (File, error) {
	raw, err := files.ReadFile(id + "/template.json")
	if err != nil {
		return File{}, ErrUnknown
	}
	var file File
	if err := json.Unmarshal(raw, &file); err != nil {
		return File{}, err
	}
	return file, nil
}

// List returns every installed template, ordered by id.
func List() ([]File, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	out := make([]File, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		file, err := Load(entry.Name())
		if err != nil {
			return nil, err
		}
		if err := file.Validate(); err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	slices.SortFunc(out, func(a, b File) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// Validate checks that the six phases are present once, each with a pass rule and criteria.
// The caller passes the phase names it accepts. An empty allowed list accepts the file's own phases.
func (f File) Validate() error {
	if strings.TrimSpace(f.ID) == "" || strings.TrimSpace(f.Name) == "" || strings.TrimSpace(f.Directory) == "" {
		return errors.New("template id, name and directory are required")
	}
	seen := map[string]bool{}
	for _, phase := range f.Phases {
		name := strings.TrimSpace(phase.Phase)
		if name == "" || seen[name] {
			return errors.New("template phases must be the six stages, once each")
		}
		seen[name] = true
		rule := phase.PassRule
		if rule != "all" && rule != "any" {
			return errors.New("template pass rule must be all or any")
		}
		if len(phase.Criteria) == 0 {
			return errors.New("template phase needs criteria")
		}
		for _, text := range phase.Criteria {
			if strings.TrimSpace(text) == "" {
				return errors.New("template criterion cannot be blank")
			}
		}
	}
	for _, name := range []string{"requirement", "prototype", "design", "development", "testing", "release"} {
		if !seen[name] {
			return errors.New("template is missing " + name)
		}
	}
	if len(seen) != 6 {
		return errors.New("template phases must be the six stages, once each")
	}
	return nil
}

// Phase returns one stage. ok is false when the template does not define it.
func (f File) Phase(name string) (Phase, bool) {
	for _, phase := range f.Phases {
		if phase.Phase == name {
			return phase, true
		}
	}
	return Phase{}, false
}

// Zip builds the repository archive for one project.
// template.json stays out. {{PUBLIC_URL}} and {{PROJECT}} are filled in.
// ${GUANKA_TOKEN} is left for each person's environment.
func Zip(id, project, publicURL string) ([]byte, error) {
	if _, err := files.ReadFile(id + "/template.json"); err != nil {
		return nil, ErrUnknown
	}
	root, err := fs.Sub(files, id)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err = fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == "." || entry.IsDir() || path == "template.json" {
			return err
		}
		raw, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(raw), "{{PUBLIC_URL}}", publicURL)
		text = strings.ReplaceAll(text, "{{PROJECT}}", project)
		w, err := zw.Create(path)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(text))
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

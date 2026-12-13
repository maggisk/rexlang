// Package manifest handles rex.toml and rex.local.toml parsing.
package manifest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// Manifest represents a rex.toml file.
type Manifest struct {
	Package PackageInfo           `toml:"package"`
	Deps    map[string]Dependency `toml:"dependencies"`
	Go      GoSection             `toml:"go"`
}

// GoSection is the [go] section for Go-level dependencies.
type GoSection struct {
	Requires map[string]string `toml:"requires"` // Go module path → version
}

// PackageInfo is the [package] section.
type PackageInfo struct {
	Name    string `toml:"name"`
	Version string `toml:"version"`
}

// Dependency is a single entry in [dependencies].
// Either git+ref (remote) or path (local) must be set.
type Dependency struct {
	Git  string `toml:"git,omitempty"`
	Ref  string `toml:"ref,omitempty"`
	Path string `toml:"path,omitempty"`
}

// LocalOverrides represents a rex.local.toml file.
type LocalOverrides struct {
	Overrides map[string]LocalDep `toml:"overrides"`
}

// LocalDep is a local path override for a dependency.
type LocalDep struct {
	Path string `toml:"path"`
}

// ResolvedDep is a dependency with overrides applied.
type ResolvedDep struct {
	Name string // import namespace
	Git  string // git URL (empty if local override)
	Ref  string // git tag or commit (empty if local override)
	Path string // absolute path to the package, or empty for a Git dependency
}

// Read reads the rex.toml in a directory.
func Read(dir string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, "rex.toml"))
	if err != nil {
		return nil, fmt.Errorf("no rex.toml found in %s", dir)
	}
	var m Manifest
	if err := toml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "rex.toml"), err)
	}
	return &m, nil
}

// Overrides reads the rex.local.toml in a directory, if there is one. It returns
// the absolute paths of the packages to use instead of what rex.toml files say.
func Overrides(dir string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "rex.local.toml"))
	if err != nil {
		return nil, nil
	}
	var local LocalOverrides
	if err := toml.Unmarshal(data, &local); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "rex.local.toml"), err)
	}
	paths := map[string]string{}
	for name, dep := range local.Overrides {
		if dep.Path == "" {
			continue
		}
		path, err := absolute(dir, dep.Path)
		if err != nil {
			return nil, fmt.Errorf("rex.local.toml: bad path for '%s': %w", name, err)
		}
		paths[name] = path
	}
	return paths, nil
}

// Resolve returns the dependencies of a package in dir, sorted by name, with
// overrides applied.
func (m *Manifest) Resolve(dir string, overrides map[string]string) ([]ResolvedDep, error) {
	var deps []ResolvedDep
	for _, name := range slices.Sorted(maps.Keys(m.Deps)) {
		dep := m.Deps[name]
		rd := ResolvedDep{Name: name, Git: dep.Git, Ref: dep.Ref}
		switch {
		case overrides[name] != "":
			rd = ResolvedDep{Name: name, Path: overrides[name]}
		case dep.Path != "":
			path, err := absolute(dir, dep.Path)
			if err != nil {
				return nil, fmt.Errorf("rex.toml: bad path for '%s': %w", name, err)
			}
			rd.Path = path
		case dep.Git == "":
			return nil, fmt.Errorf("rex.toml: dependency '%s' must have either 'path' or 'git' + 'ref'", name)
		case dep.Ref == "":
			return nil, fmt.Errorf("rex.toml: dependency '%s' must have a 'ref' field (tag or commit)", name)
		}
		deps = append(deps, rd)
	}
	return deps, nil
}

func absolute(dir, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return filepath.Abs(path)
}

// Load reads rex.toml from the given directory, applies rex.local.toml
// overrides if present, and returns the resolved dependencies.
func Load(dir string) (*Manifest, []ResolvedDep, error) {
	m, err := Read(dir)
	if err != nil {
		return nil, nil, err
	}
	overrides, err := Overrides(dir)
	if err != nil {
		return nil, nil, err
	}
	deps, err := m.Resolve(dir, overrides)
	if err != nil {
		return nil, nil, err
	}
	return m, deps, nil
}

// Dir returns where the package of a dependency is. The packages of Git
// dependencies are in rex_modules of the project that is being compiled.
func (d ResolvedDep) Dir(projectRoot string) string {
	if d.Path != "" {
		return d.Path
	}
	return filepath.Join(projectRoot, "rex_modules", d.Name)
}

// Source describes what a dependency asks for. Two dependencies on one package
// agree if it is the same.
func (d ResolvedDep) Source() string {
	if d.Path != "" {
		return d.Path
	}
	return d.Git + " at " + d.Ref
}

// FindProjectRoot walks up from dir looking for a rex.toml file.
// Returns the directory containing it, or empty string if not found.
func FindProjectRoot(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "rex.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// PackageRoots resolves all dependencies to a map of package name → src/ path.
// For local overrides, it uses the override path directly.
// For git dependencies, it looks in rex_modules/<name>/src/.
func PackageRoots(projectRoot string, deps []ResolvedDep) (map[string]string, error) {
	roots := make(map[string]string)
	for _, dep := range deps {
		if dep.Path != "" {
			// Local override — use path directly
			srcDir := filepath.Join(dep.Path, "src")
			if _, err := os.Stat(srcDir); err != nil {
				return nil, fmt.Errorf("package '%s' local override has no src/ directory: %s", dep.Name, srcDir)
			}
			roots[dep.Name] = srcDir
		} else {
			// Git dependency — use rex_modules/<name>/src/
			srcDir := filepath.Join(projectRoot, "rex_modules", dep.Name, "src")
			if _, err := os.Stat(srcDir); err != nil {
				return nil, fmt.Errorf("package '%s' not installed (run 'rex install'): %s", dep.Name, srcDir)
			}
			roots[dep.Name] = srcDir
		}
	}
	return roots, nil
}

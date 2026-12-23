// Package manifest handles rex.toml and rex.local.toml parsing.
package manifest

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
	"github.com/maggisk/rexlang/internal/diag"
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
	// Targets are those that rex check looks at if nobody says which: all of them if the file does not say.
	// Only the project itself has them, because the setting means nothing in a dependency.
	Targets []string `toml:"-"`
	// WrittenTargets is what the file has there, which can be anything.
	WrittenTargets any `toml:"targets"`
}

// Targets are what a program can be compiled for.
var Targets = []string{"native", "browser"}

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

	boundary string // see Boundary
}

// Read reads the rex.toml of the project in a directory.
func Read(dir string) (*Manifest, error) {
	m, unknown, err := ReadPackage(dir)
	if err != nil {
		return nil, err
	}
	if unknown == nil {
		m.Package.Targets, unknown = targetsIn(m.Package.WrittenTargets)
	}
	if unknown != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "rex.toml"), unknown)
	}
	return m, nil
}

// targetsIn returns the targets that a rex.toml has in [package].
func targetsIn(written any) ([]string, error) {
	const allowed = `can have "native" and "browser", as in: targets = ["native"]`
	if written == nil {
		return Targets, nil
	}
	list, ok := written.([]any)
	switch {
	case !ok:
		return nil, fmt.Errorf("'targets' in [package] is a list. It %s", allowed)
	case len(list) == 0:
		return nil, fmt.Errorf("'targets' in [package] is empty. It %s", allowed)
	}
	var targets []string
	for _, item := range list {
		target, _ := item.(string)
		if !slices.Contains(Targets, target) {
			return nil, fmt.Errorf("there is no target %#v. 'targets' in [package] %s", item, allowed)
		}
		targets = append(targets, target)
	}
	return targets, nil
}

// ReadPackage reads the rex.toml of a package that the project depends on. That can be from somebody else, so
// what it says is checked here, before anything uses it. unknown is about a section that no rex.toml has. The
// user cannot repair that file, so it is only worth a warning.
func ReadPackage(dir string) (m *Manifest, unknown, err error) {
	path := filepath.Join(dir, "rex.toml")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil, fmt.Errorf("no rex.toml found in %s", dir)
	} else if err != nil {
		return nil, nil, err
	}
	m = &Manifest{}
	meta, err := toml.Decode(string(data), m)
	if err == nil {
		err = m.check()
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, checkSections(meta, "package", "dependencies"), nil
}

func (m *Manifest) check() error {
	if m.Package.Name != "" {
		if err := CheckName(m.Package.Name); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Deps)) {
		if err := checkKey("dependencies", name, m.Deps[name]); err != nil {
			return err
		}
		if name == Key(m.Package.Name) {
			return fmt.Errorf("the dependency '%s' has the name of the package itself, which import %s:Module already means. Give one of them another name", name, name)
		}
		if err := CheckGit(m.Deps[name].Git, m.Deps[name].Ref); err != nil {
			return fmt.Errorf("the dependency '%s': %w", name, err)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(m.Go.Requires)) {
		// They become lines of a go.mod file
		for _, text := range []string{path, m.Go.Requires[path]} {
			if text == "" || strings.ContainsFunc(text, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) {
				return fmt.Errorf("[go.requires] has %q, which is no path of a Go module and no version. Write it like this:\n\n    [go.requires]\n    \"example.com/module\" = \"v1.2.3\"", text)
			}
		}
	}
	return nil
}

// checkSections reports a section that a file does not have. It would do nothing, and nobody would notice.
// known has those that can also have keys which are ignored, such as the author of a package.
func checkSections(meta toml.MetaData, known ...string) error {
	isLocal := known[0] == "overrides"
	for _, key := range meta.Undecoded() {
		first := strings.ToLower(key[0])
		if len(key) > 1 && slices.Contains(known, first) {
			continue
		}
		kind := meta.Type(key...)
		isSection := kind == "Hash" || kind == "ArrayHash" // [bin] or [[bin]]
		if first != "go" {                                 // [dependencies.lib]
			isSection = isSection || len(key) > 1
			key = key[:1]
		}
		switch section := key.String(); {
		case !isSection && len(key) > 1:
			return fmt.Errorf("[go] has no '%s'. There is only the section [go.requires]", key[1:])
		case !isSection:
			return fmt.Errorf("'%s' is outside of the sections. Write it below the name of one, such as [%s]", section, known[0])
		case isLocal:
			return fmt.Errorf("there is no section [%s] in a rex.local.toml. It is called [overrides]:\n\n    [overrides]\n    lib = { path = \"../lib\" }", section)
		case first == "overrides":
			return fmt.Errorf("[overrides] belongs in rex.local.toml, a file next to rex.toml that is only for you")
		default:
			guess := cmp.Or(diag.DidYouMean(section, []string{"package", "dependencies", "go.requires"}), ".")
			return fmt.Errorf("there is no section [%s] in a rex.toml%s The sections are [package], [dependencies] and [go.requires]", section, guess)
		}
	}
	return nil
}

var packageName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// stdName is how programs import the standard library.
const stdName = "Std"

// CheckName reports whether a package can have a name. Names become those of
// directories that rex install replaces, so they must not be paths.
func CheckName(name string) error {
	if name == stdName {
		return fmt.Errorf("'%s' cannot be the name of a package: it is the standard library", name)
	}
	if !packageName.MatchString(name) {
		return fmt.Errorf("'%s' cannot be the name of a package. A name has letters (a-z), digits, - and _, and starts with a letter", name)
	}
	return nil
}

// Key returns what programs call a package with a name, and so its key in
// [dependencies]. A name can have a -, but in a program that is a minus.
func Key(name string) string { return strings.ReplaceAll(name, "-", "_") }

// checkKey checks the name of a dependency in a table. For a name with a - it
// shows the line to write.
func checkKey(table, name string, dep Dependency) error {
	if err := CheckName(name); err != nil {
		return err
	}
	if key := Key(name); key != name {
		line := fmt.Sprintf("%s = { path = %q }", key, dep.Path)
		if dep.Git != "" {
			line = fmt.Sprintf("%s = { git = %q, ref = %q }", key, dep.Git, dep.Ref)
		}
		return fmt.Errorf("no program can import '%s', because - is a minus there. Write it with _ instead:\n\n    [%s]\n    %s\n\nThen import %s:Module works", name, table, line, key)
	}
	return nil
}

// NameFor makes up a name for a package from that of its directory. It returns ""
// if there is nothing to make one from.
func NameFor(directory string) string {
	name := regexp.MustCompile(`[^A-Za-z0-9_-]+`).ReplaceAllString(directory, "_")
	name = strings.TrimRight(strings.TrimLeft(name, "0123456789_-"), "_-")
	if CheckName(name) != nil {
		return ""
	}
	return name
}

// CheckGit makes sure that git does not take an address or a version for one of
// its options. Some of those run programs.
func CheckGit(url, ref string) error {
	for _, s := range []string{url, ref} {
		if strings.HasPrefix(s, "-") {
			return fmt.Errorf("'%s' is no Git address or version: those cannot start with -", s)
		}
	}
	return nil
}

// Overrides reads the rex.local.toml in a directory, if there is one. It returns
// the absolute paths of the packages to use instead of what rex.toml files say.
func Overrides(dir string) (map[string]string, error) {
	file := filepath.Join(dir, "rex.local.toml")
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var local LocalOverrides
	meta, err := toml.Decode(string(data), &local)
	if err == nil {
		err = checkSections(meta, "overrides")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	paths := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(local.Overrides)) {
		dep := local.Overrides[name]
		if err := checkKey("overrides", name, Dependency{Path: dep.Path}); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if dep.Path == "" {
			return nil, fmt.Errorf("%s: the override of '%s' needs a path, as in %[2]s = { path = \"../%[2]s\" }", file, name)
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
// overrides applied. If there is a boundary, the package is from Git, and paths
// cannot lead out of that directory.
func (m *Manifest) Resolve(dir string, overrides map[string]string, boundary string) ([]ResolvedDep, error) {
	var deps []ResolvedDep
	fail := func(format string, args ...any) ([]ResolvedDep, error) {
		return nil, fmt.Errorf("%s: %s", filepath.Join(dir, "rex.toml"), fmt.Sprintf(format, args...))
	}
	for _, name := range slices.Sorted(maps.Keys(m.Deps)) {
		dep := m.Deps[name]
		rd := ResolvedDep{Name: name, Git: dep.Git, Ref: dep.Ref}
		switch {
		case overrides[name] != "":
			rd = ResolvedDep{Name: name, Path: overrides[name]}
		case dep.Path != "":
			path, err := absolute(dir, dep.Path)
			if err != nil {
				return fail("bad path for '%s': %v", name, err)
			}
			if boundary != "" && !inside(boundary, path) {
				return fail("the path of '%s' is outside of %s. A package from Git can only have paths to what is in the same repository", name, boundary)
			}
			rd.Path, rd.boundary = path, boundary
		case dep.Git == "":
			return fail("dependency '%s' must have either 'path' or 'git' + 'ref'", name)
		case dep.Ref == "":
			return fail("dependency '%s' must have a 'ref' field (tag or commit)", name)
		}
		deps = append(deps, rd)
	}
	return deps, nil
}

// inside reports whether a path stays in a directory, also if there are links on
// the way.
func inside(dir, path string) bool {
	contains := func(dir, path string) bool {
		rel, err := filepath.Rel(dir, path)
		return err == nil && filepath.IsLocal(rel)
	}
	if !contains(dir, path) {
		return false
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	realPath, err := filepath.EvalSymlinks(path)
	if os.IsNotExist(err) {
		return true // nothing to read there
	}
	return err == nil && contains(realDir, realPath)
}

func absolute(dir, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return filepath.Abs(path)
}

// Dir returns where the package of a dependency is. The packages of Git
// dependencies are in rex_modules of the project that is being compiled.
func (d ResolvedDep) Dir(projectRoot string) string {
	if d.Path != "" {
		return d.Path
	}
	return filepath.Join(projectRoot, "rex_modules", d.Name)
}

// Boundary returns the directory that paths in the rex.toml of a dependency
// cannot leave, or "" if there is none. It is the copy of the Git repository that
// the package is in.
func (d ResolvedDep) Boundary(projectRoot string) string {
	if d.Path != "" {
		return d.boundary
	}
	return d.Dir(projectRoot)
}

// Source describes what a dependency asks for. Two dependencies on one package
// agree if it is the same.
func (d ResolvedDep) Source() string {
	if d.Path != "" {
		return d.Path
	}
	return d.Git + " at " + d.Ref
}

// noteOfSource is the file in which rex install notes what it has put into a directory of rex_modules. It
// is where git status does not see it.
const noteOfSource = ".git/rex-source"

// NoteSource notes which Source the copy of a repository in a directory has.
func NoteSource(dir, source string) error {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || InstalledSource(dir) == source {
		return err // a link leads to a repository of somebody else
	}
	return os.WriteFile(filepath.Join(dir, noteOfSource), []byte(source+"\n"), 0644)
}

// InstalledSource returns which Source the copy of a repository in a directory has, or "" if nobody noted
// it.
func InstalledSource(dir string) string {
	text, _ := os.ReadFile(filepath.Join(dir, noteOfSource))
	return strings.TrimSpace(string(text))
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
